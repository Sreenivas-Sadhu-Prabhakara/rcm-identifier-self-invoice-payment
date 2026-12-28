package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/rcm-identifier-self-invoice-payment/internal/rcm"
)

const maxBodyBytes = 1 << 20 // 1 MiB: the interface never sends anything near this

// Server wires the local interface and the JSON API over one Store. Every rule
// is decided in package rcm; the server re-decides from the facts on every
// write and never trusts a verdict sent by the page.
type Server struct {
	store *Store
	ui    fs.FS
	now   func() time.Time
	mux   *http.ServeMux
}

// NewServer builds the router. now is the clock: "today" is taken from it at
// the moment of each request, never cached.
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, now: now, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/register", s.handleRegister)
	s.mux.HandleFunc("GET /api/document", s.handleDocument)
	s.mux.HandleFunc("GET /api/register.csv", s.handleCSV)
	s.mux.HandleFunc("POST /api/check", s.handleCheck)
	s.mux.HandleFunc("POST /api/preview", s.handlePreview)
	s.mux.HandleFunc("POST /api/purchase", s.handlePurchase)
	s.mux.HandleFunc("POST /api/voucher", s.handleVoucher)
	s.mux.HandleFunc("POST /api/cancel", s.handleCancel)
	s.mux.HandleFunc("POST /api/irn", s.handleIRN)
	s.mux.HandleFunc("PUT /api/profile", s.handleProfile)
	s.mux.HandleFunc("PUT /api/rate", s.handleRate)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type ruleInfo struct {
	rcm.Rule
	RateBP      int64  `json:"rateBP"`
	ConfirmedOn string `json:"confirmedOn"`
}

type entityInfo struct {
	Value         string `json:"value"`
	Label         string `json:"label"`
	BodyCorporate bool   `json:"bodyCorporate"`
}

type stateResponse struct {
	Today       string       `json:"today"`
	DataFile    string       `json:"dataFile"`
	ListReadOn  string       `json:"listReadOn"`
	Profile     rcm.Profile  `json:"profile"`
	Rules       []ruleInfo   `json:"rules"`
	NotModelled []string     `json:"notModelled"`
	States      []rcm.State  `json:"states"`
	Entities    []entityInfo `json:"entities"`
	Layout      string       `json:"layoutNotice"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: rcm.Day(s.now()), DataFile: s.store.Path(), ListReadOn: rcm.ListReadOn,
		NotModelled: rcm.NotModelled, States: rcm.States(), Layout: rcm.LayoutNotice}
	for _, e := range rcm.Entities {
		out.Entities = append(out.Entities, entityInfo{e.Value, e.Label, e.BodyCorporate})
	}
	s.store.Read(func(b *rcm.Book) {
		out.Profile = b.Profile
		for _, rule := range rcm.Rules() {
			bp, on := b.RateFor(rule.ID)
			out.Rules = append(out.Rules, ruleInfo{rule, bp, on})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var v rcm.View
	s.store.Read(func(b *rcm.Book) { v = b.View() })
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleDocument(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var doc *rcm.Document
	s.store.Read(func(b *rcm.Book) {
		view := b.View()
		for i := range view.Purchases {
			row := view.Purchases[i]
			if row.Entry.ID == id {
				d := rcm.SelfInvoiceDocument(*row.Entry.Purchase, &row, false)
				doc = &d
				return
			}
			for _, vr := range row.Vouchers {
				if vr.ID == id {
					d := rcm.VoucherDocument(*vr.Voucher, *row.Entry.Purchase, vr.Status, vr.CancelReason)
					doc = &d
					return
				}
			}
		}
	})
	if doc == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no document %q in the register", id))
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rcm-register.csv"`)
	s.store.Read(func(b *rcm.Book) { _ = rcm.WriteCSV(w, b.View()) })
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	var f rcm.Facts
	if err := decodeBody(r, &f); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var v rcm.Verdict
	s.store.Read(func(b *rcm.Book) { v = rcm.Evaluate(f, b.Profile) })
	writeJSON(w, http.StatusOK, v)
}

type previewResponse struct {
	rcm.Prepared
	Document *rcm.Document `json:"document,omitempty"`
	Error    string        `json:"error,omitempty"`
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var in rcm.PurchaseInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out previewResponse
	s.store.Read(func(b *rcm.Book) {
		prep, err := b.Prepare(in, s.now())
		out.Prepared = prep
		if err != nil {
			out.Error = err.Error()
			return
		}
		d := rcm.SelfInvoiceDocument(prep.Purchase, nil, true)
		out.Document = &d
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handlePurchase(w http.ResponseWriter, r *http.Request) {
	var in rcm.PurchaseInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rcm.Entry
	err := s.store.Write(func(b *rcm.Book) error {
		e, _, err := b.IssuePurchase(in, s.now())
		saved = e
		return err
	})
	respond(w, saved, err)
}

func (s *Server) handleVoucher(w http.ResponseWriter, r *http.Request) {
	var in rcm.VoucherInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rcm.Entry
	err := s.store.Write(func(b *rcm.Book) error {
		e, err := b.IssueVoucher(in, s.now())
		saved = e
		return err
	})
	respond(w, saved, err)
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	var in rcm.Cancel
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rcm.Entry
	err := s.store.Write(func(b *rcm.Book) error {
		e, err := b.CancelEntry(in, s.now())
		saved = e
		return err
	})
	respond(w, saved, err)
}

func (s *Server) handleIRN(w http.ResponseWriter, r *http.Request) {
	var in rcm.IRN
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved rcm.Entry
	err := s.store.Write(func(b *rcm.Book) error {
		e, err := b.AttachIRN(in, s.now())
		saved = e
		return err
	})
	respond(w, saved, err)
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	var in rcm.Profile
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(b *rcm.Book) error { return b.SetProfile(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type rateRequest struct {
	RuleID string `json:"ruleId"`
	Rate   string `json:"rate"`
}

func (s *Server) handleRate(w http.ResponseWriter, r *http.Request) {
	var in rateRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(b *rcm.Book) error { return b.SetRate(in.RuleID, in.Rate, s.now()) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func respond(w http.ResponseWriter, saved rcm.Entry, err error) {
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": strings.TrimSpace(err.Error())})
}
