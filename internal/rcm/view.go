package rcm

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// Status of a purchase or voucher, derived from the entries that follow it.
const (
	StatusLive       = "live"
	StatusCancelled  = "cancelled"
	StatusSuperseded = "superseded"
)

// VoucherRow is a voucher as the register now reads it.
type VoucherRow struct {
	ID           string   `json:"id"`
	RecordedAt   string   `json:"recordedAt"`
	Voucher      *Voucher `json:"voucher"`
	Status       string   `json:"status"`
	CancelReason string   `json:"cancelReason,omitempty"`
}

// PurchaseRow is a purchase as the register now reads it.
type PurchaseRow struct {
	Entry            Entry        `json:"entry"`
	Status           string       `json:"status"`
	SupersededBy     string       `json:"supersededBy,omitempty"`
	CancelReason     string       `json:"cancelReason,omitempty"`
	Vouchers         []VoucherRow `json:"vouchers"`
	PaidPaise        int64        `json:"paidPaise"`
	OutstandingPaise int64        `json:"outstandingPaise"`
	IRN              *IRN         `json:"irn,omitempty"`
	IRNState         string       `json:"irnState"` // "missing", "attached", "optional", "not-required"
}

// Totals add up the live entries only.
type Totals struct {
	Live          int   `json:"live"`
	ValuePaise    int64 `json:"valuePaise"`
	IGST          int64 `json:"igst"`
	CGST          int64 `json:"cgst"`
	SGST          int64 `json:"sgst"`
	UTGST         int64 `json:"utgst"`
	TaxPaise      int64 `json:"taxPaise"`
	VoucherTax    int64 `json:"voucherTax"`
	PaidPaise     int64 `json:"paidPaise"`
	IRNMissing    int   `json:"irnMissing"`
	IssuedLate    int   `json:"issuedLate"`
	UnpaidEntries int   `json:"unpaidEntries"`
}

// View is the register replayed.
type View struct {
	Purchases []PurchaseRow `json:"purchases"`
	Totals    Totals        `json:"totals"`
	Warnings  []string      `json:"warnings"`
}

func (v View) purchase(id string) (PurchaseRow, bool) {
	for _, r := range v.Purchases {
		if r.Entry.ID == id {
			return r, true
		}
	}
	return PurchaseRow{}, false
}

func (v View) voucher(id string) (VoucherRow, bool) {
	for _, r := range v.Purchases {
		for _, vr := range r.Vouchers {
			if vr.ID == id {
				return vr, true
			}
		}
	}
	return VoucherRow{}, false
}

// View replays the register. Statuses come from references (a cancel names its
// target, a correction names what it supersedes), so the result does not depend
// on the order the entries were recorded in.
func (b *Book) View() View {
	cancelled := map[string]string{}
	supersededBy := map[string]string{}
	irns := map[string]*IRN{}
	vouchers := map[string][]VoucherRow{}
	for _, e := range b.Entries {
		switch {
		case e.Cancel != nil:
			cancelled[e.Cancel.TargetID] = e.Cancel.Reason
		case e.Purchase != nil && e.Purchase.Supersedes != "":
			supersededBy[e.Purchase.Supersedes] = e.ID
		case e.IRN != nil:
			irns[e.IRN.PurchaseID] = e.IRN
		}
	}
	for _, e := range b.Entries {
		if e.Voucher == nil {
			continue
		}
		row := VoucherRow{ID: e.ID, RecordedAt: e.RecordedAt, Voucher: e.Voucher, Status: StatusLive}
		if reason, ok := cancelled[e.ID]; ok {
			row.Status, row.CancelReason = StatusCancelled, reason
		}
		vouchers[e.Voucher.PurchaseID] = append(vouchers[e.Voucher.PurchaseID], row)
	}

	out := View{Purchases: []PurchaseRow{}, Warnings: []string{}}
	for _, e := range b.Entries {
		if e.Purchase == nil {
			continue
		}
		p := e.Purchase
		row := PurchaseRow{Entry: e, Status: StatusLive, Vouchers: vouchers[e.ID], IRN: irns[e.ID]}
		if row.Vouchers == nil {
			row.Vouchers = []VoucherRow{}
		}
		if by, ok := supersededBy[e.ID]; ok {
			row.Status, row.SupersededBy = StatusSuperseded, by
		}
		if reason, ok := cancelled[e.ID]; ok {
			row.Status, row.CancelReason = StatusCancelled, reason
		}
		for _, v := range row.Vouchers {
			if v.Status == StatusLive {
				row.PaidPaise += v.Voucher.AmountPaise
			}
		}
		row.OutstandingPaise = p.ValuePaise - row.PaidPaise
		switch {
		case row.IRN != nil:
			row.IRNState = "attached"
		case p.IRNRequired:
			row.IRNState = "missing"
		case p.IRNOptional:
			row.IRNState = "optional"
		default:
			row.IRNState = "not-required"
		}
		if row.Status != StatusLive && row.IRN != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s has an IRN but is %s in this register: cancel or amend it on the IRP too, this tool cannot.", p.DocNo, row.Status))
		}
		if row.Status == StatusLive {
			t := &out.Totals
			t.Live++
			t.ValuePaise += p.ValuePaise
			t.IGST += p.Tax.IGST
			t.CGST += p.Tax.CGST
			t.SGST += p.Tax.SGST
			t.UTGST += p.Tax.UTGST
			t.TaxPaise += p.Tax.Total()
			t.PaidPaise += row.PaidPaise
			for _, v := range row.Vouchers {
				if v.Status == StatusLive {
					t.VoucherTax += v.Voucher.Tax.Total()
				}
			}
			if row.IRNState == "missing" {
				t.IRNMissing++
			}
			if p.LateDays > 0 {
				t.IssuedLate++
			}
			if row.OutstandingPaise > 0 {
				t.UnpaidEntries++
			}
		}
		out.Purchases = append(out.Purchases, row)
	}
	return out
}

// Check refuses a data file whose entries do not hang together, so a damaged
// or hand-edited register is reported instead of being read as something else.
func (b *Book) Check() error {
	kinds := map[string]string{}
	for i, e := range b.Entries {
		if e.ID == "" {
			return fmt.Errorf("entry %d has no id", i+1)
		}
		if _, dup := kinds[e.ID]; dup {
			return fmt.Errorf("entry id %s appears twice", e.ID)
		}
		set := 0
		for _, present := range []bool{e.Purchase != nil, e.Voucher != nil, e.Cancel != nil, e.IRN != nil} {
			if present {
				set++
			}
		}
		if set != 1 {
			return fmt.Errorf("entry %s does not hold exactly one record", e.ID)
		}
		kinds[e.ID] = e.Kind
	}
	need := func(from, id, kind string) error {
		if k, ok := kinds[id]; !ok || (kind != "" && k != kind) {
			return fmt.Errorf("entry %s refers to %q, which is not a %s in this file", from, id, kind)
		}
		return nil
	}
	for _, e := range b.Entries {
		var err error
		switch {
		case e.Voucher != nil:
			err = need(e.ID, e.Voucher.PurchaseID, KindPurchase)
		case e.IRN != nil:
			err = need(e.ID, e.IRN.PurchaseID, KindPurchase)
		case e.Cancel != nil:
			err = need(e.ID, e.Cancel.TargetID, "")
		case e.Purchase != nil && e.Purchase.Supersedes != "":
			err = need(e.ID, e.Purchase.Supersedes, KindPurchase)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// WriteCSV exports the register, one row per purchase and per voucher, with
// amounts in rupees to the paisa.
func WriteCSV(w io.Writer, v View) error {
	c := csv.NewWriter(w)
	rupees := func(p int64) string { return fmt.Sprintf("%d.%02d", p/100, p%100) }
	_ = c.Write([]string{"entry", "kind", "status", "document no", "document date", "supply type", "supplier", "supplier GSTIN", "receipt or payment date", "entry", "serial", "HSN/SAC", "value or amount paid (Rs)", "rate %", "IGST", "CGST", "SGST", "UTGST", "tax total", "Rule 47A due by", "days late", "IRN", "refers to"})
	for _, r := range v.Purchases {
		p := r.Entry.Purchase
		doc := p.DocNo
		if doc == "" {
			doc = "supplier invoice " + p.SupplierInvoiceNo
		}
		irn := r.IRNState
		if r.IRN != nil {
			irn = r.IRN.IRN
		}
		_ = c.Write([]string{r.Entry.ID, p.Document, r.Status, doc, p.DocDate, p.SupplyType, p.Supplier.Name, p.Supplier.GSTIN, p.ReceiptDate, p.Notification, p.Serial, p.Code,
			rupees(p.ValuePaise), FormatPercent(p.RateBP), rupees(p.Tax.IGST), rupees(p.Tax.CGST), rupees(p.Tax.SGST), rupees(p.Tax.UTGST), rupees(p.Tax.Total()),
			p.DueBy, strconv.Itoa(p.LateDays), irn, p.Supersedes})
		for _, vr := range r.Vouchers {
			x := vr.Voucher
			_ = c.Write([]string{vr.ID, "payment-voucher", vr.Status, x.DocNo, x.DocDate, "", p.Supplier.Name, p.Supplier.GSTIN, x.PaymentDate, p.Notification, p.Serial, p.Code,
				rupees(x.AmountPaise), FormatPercent(x.RateBP), rupees(x.Tax.IGST), rupees(x.Tax.CGST), rupees(x.Tax.SGST), rupees(x.Tax.UTGST), rupees(x.Tax.Total()),
				"", "", "", r.Entry.ID})
		}
	}
	c.Flush()
	return c.Error()
}
