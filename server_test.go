package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/rcm-identifier-self-invoice-payment/internal/rcm"
)

type harness struct {
	t    *testing.T
	srv  *Server
	path string
	now  time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	h := &harness{t: t, path: path, now: time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local)}
	h.srv = NewServer(store, ui, func() time.Time { return h.now })
	return h
}

func (h *harness) call(method, path string, body any) (int, map[string]any, string) {
	h.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, httptest.NewRequest(method, path, &buf))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Body.String()
}

func (h *harness) ok(method, path string, body any) map[string]any {
	h.t.Helper()
	code, out, raw := h.call(method, path, body)
	if code != http.StatusOK {
		h.t.Fatalf("%s %s: %d %s", method, path, code, raw)
	}
	return out
}

var profile = map[string]any{"name": "Made-up Tools Pvt Ltd", "gstin": "27AAPFU0939F1ZV", "address": "Plot 1, MIDC, Pune", "entity": "company"}

func gta(value string) map[string]any {
	return map[string]any{
		"facts":       map[string]any{"ruleId": "gta", "supplyDate": "2026-12-20", "supplierStatus": "unregistered", "answers": map[string]string{"cn": "yes", "bill": "none"}},
		"supplier":    map[string]any{"name": "Made-up Roadways", "address": "Bhiwandi", "state": "27"},
		"description": "Road freight", "code": "996791", "value": value,
	}
}

func TestEndToEndSelfInvoiceAndVoucher(t *testing.T) {
	h := newHarness(t)
	h.ok("PUT", "/api/profile", profile)

	// The draft is shown with the rate unconfirmed, and issue is refused.
	prev := h.ok("POST", "/api/preview", gta("1,00,000"))
	if blockers := prev["blockers"].([]any); len(blockers) != 1 {
		t.Fatalf("blockers %v", blockers)
	}
	if code, _, raw := h.call("POST", "/api/purchase", gta("1,00,000")); code != http.StatusBadRequest || !strings.Contains(raw, "confirm the rate") {
		t.Fatalf("issued unconfirmed: %d %s", code, raw)
	}

	h.ok("PUT", "/api/rate", map[string]string{"ruleId": "gta", "rate": "5"})
	e := h.ok("POST", "/api/purchase", gta("1,00,000"))
	p := e["purchase"].(map[string]any)
	if p["docNo"] != "SI/2627/0001" || p["dueBy"] != "2027-01-19" {
		t.Fatalf("purchase %v", p)
	}
	tax := p["tax"].(map[string]any)
	if tax["cgst"].(float64) != 250000 || tax["sgst"].(float64) != 250000 {
		t.Fatalf("tax %v", tax)
	}
	v := h.ok("POST", "/api/voucher", map[string]string{"purchaseId": "E1", "paymentDate": "2026-12-29", "amount": "100000"})
	if v["voucher"].(map[string]any)["docNo"] != "PV/2627/0001" {
		t.Fatalf("voucher %v", v)
	}
	doc := h.ok("GET", "/api/document?id=E2", nil)
	if doc["kind"] != "payment-voucher" || doc["total"] != "Rs 5,000.00" {
		t.Fatalf("voucher document %v", doc)
	}
	reg := h.ok("GET", "/api/register", nil)
	if reg["totals"].(map[string]any)["taxPaise"].(float64) != 500000 {
		t.Fatalf("register %v", reg["totals"])
	}
	_, _, csv := h.call("GET", "/api/register.csv", nil)
	if !strings.Contains(csv, "SI/2627/0001") {
		t.Fatalf("csv %s", csv)
	}

	// The register survives a restart, and the file is the owner's alone.
	info, err := os.Stat(h.path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file %v %v", info, err)
	}
	store, err := OpenStore(h.path)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	store.Read(func(b *rcm.Book) { n = len(b.Entries) })
	if n != 2 {
		t.Fatalf("after restart %d entries", n)
	}
}

func TestServerRefusesWhatItShould(t *testing.T) {
	h := newHarness(t)
	h.ok("PUT", "/api/profile", profile)
	// A verdict field sent by the page is not accepted: the server decides.
	body := gta("100")
	body["verdict"] = "rcm"
	if code, _, _ := h.call("POST", "/api/purchase", body); code != http.StatusBadRequest {
		t.Fatal("unknown field accepted")
	}
	if code, _, _ := h.call("PUT", "/api/rate", map[string]string{"ruleId": "nope", "rate": "5"}); code != http.StatusBadRequest {
		t.Fatal("rate for an unknown entry accepted")
	}
	if code, _, _ := h.call("PUT", "/api/profile", map[string]any{"gstin": "27AAPFU0939F1ZX"}); code != http.StatusBadRequest {
		t.Fatal("bad GSTIN accepted")
	}
	chk := h.ok("POST", "/api/check", map[string]any{"ruleId": "", "supplyDate": "2026-12-01", "supplierStatus": "unregistered"})
	if chk["outcome"] != "not-in-list" {
		t.Fatalf("check %v", chk)
	}
	if code, _, _ := h.call("GET", "/api/document?id=E9", nil); code != http.StatusNotFound {
		t.Fatal("missing document not 404")
	}
}

func TestTodayIsTakenPerRequest(t *testing.T) {
	h := newHarness(t)
	h.ok("PUT", "/api/profile", profile)
	h.ok("PUT", "/api/rate", map[string]string{"ruleId": "gta", "rate": "5"})
	h.now = time.Date(2027, 1, 25, 9, 0, 0, 0, time.Local)
	e := h.ok("POST", "/api/purchase", gta("100"))
	p := e["purchase"].(map[string]any)
	if p["docDate"] != "2027-01-25" || p["lateDays"].(float64) != 6 {
		t.Fatalf("a page left open must not issue on yesterday's date: %v", p)
	}
}

func TestPagesServe(t *testing.T) {
	h := newHarness(t)
	for _, path := range []string{"/", "/assets/app.js", "/assets/style.css"} {
		if code, _, _ := h.call("GET", path, nil); code != http.StatusOK {
			t.Fatalf("%s: %d", path, code)
		}
	}
}
