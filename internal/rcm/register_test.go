package rcm

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func at(day string) time.Time {
	t, _ := time.Parse(dayLayout, day)
	return t.Add(11 * time.Hour)
}

func book(t *testing.T) *Book {
	t.Helper()
	b := New()
	if err := b.SetProfile(company); err != nil {
		t.Fatal(err)
	}
	return b
}

func gtaInput(receipt, value, status string) PurchaseInput {
	in := PurchaseInput{
		Facts:       facts("gta", receipt, status, map[string]string{"cn": "yes", "bill": "none"}),
		Supplier:    Party{Name: "Made-up Roadways", Address: "Bhiwandi", State: "27"},
		Description: "Road freight, Pune to Nashik",
		Code:        "996791",
		Value:       value,
	}
	if status == Registered {
		in.Supplier.GSTIN = "29AAGCB7383J1Z4"
		in.Supplier.State = ""
		in.SupplierInvoiceNo = "CN-101"
		in.SupplierInvoiceDate = receipt
	}
	return in
}

func mustIssue(t *testing.T, b *Book, in PurchaseInput, day string) Entry {
	t.Helper()
	e, prep, err := b.IssuePurchase(in, at(day))
	if err != nil {
		t.Fatalf("issue: %v (blockers %v)", err, prep.Blockers)
	}
	return e
}

func confirm(t *testing.T, b *Book, rule, rate, day string) {
	t.Helper()
	if err := b.SetRate(rule, rate, at(day)); err != nil {
		t.Fatal(err)
	}
}

// Hazard 3: an unconfirmed or missing rate blocks issue; the draft still shows.
func TestUnconfirmedRateBlocksIssue(t *testing.T) {
	b := book(t)
	in := gtaInput("2026-12-20", "10,000", Unregistered)
	_, prep, err := b.IssuePurchase(in, at("2026-12-29"))
	if err == nil || !strings.Contains(err.Error(), "confirm the rate 5%") {
		t.Fatalf("issued at an unconfirmed rate: %v", err)
	}
	if prep.Purchase.Tax.Total() != 50000 {
		t.Fatalf("draft tax %d", prep.Purchase.Tax.Total())
	}
	if len(b.Entries) != 0 {
		t.Fatal("a blocked issue wrote an entry")
	}
	// Goods with no shipped rate.
	g := PurchaseInput{Facts: facts("goods-e-waste", "2026-12-20", Unregistered, nil),
		Supplier: Party{Name: "Kabadi", Address: "Pune", State: "27"}, Description: "E-waste", Code: "8549", Quantity: "120.5", Unit: "kg", Value: "6000"}
	prep, _ = b.Prepare(g, at("2026-12-29"))
	if len(prep.Blockers) == 0 || !strings.Contains(prep.Blockers[0], "ships no rate") {
		t.Fatalf("blockers %v", prep.Blockers)
	}
	if err := b.SetRate("gta", "0", at("2026-12-29")); err == nil {
		t.Fatal("a nil rate was confirmed")
	}
}

func TestTaxHeadsAndRounding(t *testing.T) {
	// Intra-state, 5%: 2.5% each way, half up per head.
	tax := ComputeTax(1001, 500, false, false) // Rs 10.01
	if tax.CGST != 25 || tax.SGST != 25 || tax.IGST != 0 {
		t.Fatalf("intra %+v", tax) // 1001*250/10000 = 25.025 -> 25
	}
	tax = ComputeTax(1002, 500, false, false) // 25.05 -> 25 (half up applies at .5 only)
	if tax.CGST != 25 {
		t.Fatalf("intra %+v", tax)
	}
	tax = ComputeTax(1020, 500, false, false) // 25.5 -> 26
	if tax.CGST != 26 || tax.SGST != 26 {
		t.Fatalf("half up %+v", tax)
	}
	if tax := ComputeTax(1020, 500, true, false); tax.IGST != 51 || tax.CGST != 0 {
		t.Fatalf("inter %+v", tax)
	}
	if tax := ComputeTax(100000, 1800, false, true); tax.UTGST != 9000 || tax.SGST != 0 || tax.CGST != 9000 {
		t.Fatalf("UT %+v", tax)
	}
	if inter, _ := TaxHeads(Foreign, "", "27"); !inter {
		t.Fatal("an import must be IGST")
	}
	if inter, ut := TaxHeads(Unregistered, "04", "04"); inter || !ut {
		t.Fatal("Chandigarh intra-state must be CGST + UTGST")
	}
	if inter, ut := TaxHeads(Unregistered, "07", "07"); inter || ut {
		t.Fatal("Delhi has a legislature: CGST + SGST")
	}
	if inter, _ := TaxHeads(Registered, "29", "27"); !inter {
		t.Fatal("different states must be IGST")
	}
}

func TestRegisteredSupplierGetsNoSelfInvoice(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-12-29")
	e := mustIssue(t, b, gtaInput("2026-12-20", "25000", Registered), "2026-12-29")
	p := e.Purchase
	if p.DocNo != "" || p.Document != "supplier-invoice" || p.DueBy != "" || p.SupplyType != "" {
		t.Fatalf("registered supplier: %+v", p)
	}
	if !p.Tax.Inter || p.Tax.IGST != 125000 {
		t.Fatalf("Karnataka GTA to Maharashtra: %+v", p.Tax)
	}
	// Payment voucher still follows.
	v, err := b.IssueVoucher(VoucherInput{PurchaseID: e.ID, PaymentDate: "2026-12-28", Amount: "25,000"}, at("2026-12-29"))
	if err != nil {
		t.Fatal(err)
	}
	if v.Voucher.DocNo != "PV/2627/0001" || v.Voucher.Tax.IGST != 125000 {
		t.Fatalf("voucher %+v", v.Voucher)
	}
}

// Hazard 4: the Rule 47A clock and the IRN requirement.
func TestRule47AAndIRN(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-12-01")
	e := mustIssue(t, b, gtaInput("2026-11-29", "10000", Unregistered), "2026-12-29")
	p := e.Purchase
	if p.DocNo != "SI/2627/0001" || p.DueBy != "2026-12-29" || p.LateDays != 0 {
		t.Fatalf("day 30 is in time: %+v", p)
	}
	e = mustIssue(t, b, gtaInput("2026-11-28", "10000", Unregistered), "2026-12-29")
	if e.Purchase.LateDays != 1 || e.Purchase.DocNo != "SI/2627/0002" {
		t.Fatalf("day 31 is one day late: %+v", e.Purchase)
	}
	if e.Purchase.IRNRequired || e.Purchase.IRNOptional {
		t.Fatal("no e-invoicing set, no IRN")
	}

	p2 := company
	p2.EInvoice = true
	if err := b.SetProfile(p2); err != nil {
		t.Fatal(err)
	}
	dec := mustIssue(t, b, gtaInput("2026-12-20", "10000", Unregistered), "2026-12-29")
	if dec.Purchase.IRNRequired || !dec.Purchase.IRNOptional {
		t.Fatal("29 Dec 2026 is the voluntary period")
	}
	jan := mustIssue(t, b, gtaInput("2026-12-20", "10000", Unregistered), "2027-01-01")
	if !jan.Purchase.IRNRequired {
		t.Fatal("from 1 Jan 2027 an IRN is required")
	}
	view := b.View()
	if view.Totals.IRNMissing != 1 {
		t.Fatalf("IRN missing count %d", view.Totals.IRNMissing)
	}
	doc := SelfInvoiceDocument(*jan.Purchase, &view.Purchases[3], false)
	if !strings.Contains(strings.Join(doc.Stamps, " "), "IRN REQUIRED") {
		t.Fatalf("stamps %v", doc.Stamps)
	}
	if _, err := b.AttachIRN(IRN{PurchaseID: jan.ID, IRN: "abc", AckDate: "2027-01-01"}, at("2027-01-01")); err == nil {
		t.Fatal("a short IRN was accepted")
	}
	irn := strings.Repeat("ab12", 16)
	if _, err := b.AttachIRN(IRN{PurchaseID: jan.ID, IRN: strings.ToUpper(irn), AckNo: "1127", AckDate: "2027-01-01"}, at("2027-01-01")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AttachIRN(IRN{PurchaseID: jan.ID, IRN: irn, AckDate: "2027-01-01"}, at("2027-01-01")); err == nil {
		t.Fatal("a second IRN was accepted")
	}
	if b.View().Totals.IRNMissing != 0 {
		t.Fatal("IRN attached but still missing")
	}
	if _, err := b.AttachIRN(IRN{PurchaseID: e.ID, IRN: irn, AckDate: "2027-01-01"}, at("2027-01-01")); err == nil {
		t.Fatal("an IRN was attached to a self-invoice outside e-invoicing")
	}
}

// Hazard 5: a rate changed after issue must not rewrite an issued document.
func TestRateChangeDoesNotRewriteHistory(t *testing.T) {
	b := book(t)
	confirm(t, b, "advocate", "18", "2026-12-01")
	in := PurchaseInput{Facts: facts("advocate", "2026-12-10", Unregistered, map[string]string{"who": "advocate"}),
		Supplier: Party{Name: "A. Advocate", Address: "Pune", State: "27"}, Description: "Legal opinion", Code: "998212", Value: "50000"}
	e := mustIssue(t, b, in, "2026-12-12")
	confirm(t, b, "advocate", "12", "2026-12-20")
	if got := b.View().Purchases[0].Entry.Purchase; got.RateBP != 1800 || got.Tax.Total() != 900000 {
		t.Fatalf("history rewritten: %+v", got)
	}
	v, err := b.IssueVoucher(VoucherInput{PurchaseID: e.ID, PaymentDate: "2026-12-20", Amount: "20000"}, at("2026-12-20"))
	if err != nil || v.Voucher.RateBP != 1800 || v.Voucher.Tax.CGST != 180000 {
		t.Fatalf("voucher must use the purchase's rate: %+v %v", v.Voucher, err)
	}
	// Editing the profile does not change the issuer on the issued document.
	p := company
	p.Name = "Renamed Ltd"
	_ = b.SetProfile(p)
	if b.Entries[0].Purchase.Issuer.Name != company.Name {
		t.Fatal("issuer rewritten by a profile edit")
	}
}

// Hazard 6: a correction leaves no silent leftovers and nothing is edited.
func TestCorrectionNamesVouchersAndKeepsNumbers(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-12-01")
	e1 := mustIssue(t, b, gtaInput("2026-12-10", "10000", Unregistered), "2026-12-12")
	v1, err := b.IssueVoucher(VoucherInput{PurchaseID: e1.ID, PaymentDate: "2026-12-12", Amount: "4000"}, at("2026-12-12"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.IssueVoucher(VoucherInput{PurchaseID: e1.ID, PaymentDate: "2026-12-12", Amount: "6000.01"}, at("2026-12-12")); err == nil {
		t.Fatal("a payment above the unpaid value was accepted")
	}
	fix := gtaInput("2026-12-10", "12000", Unregistered)
	fix.Supersedes, fix.Reason = e1.ID, "freight was Rs 12,000"
	_, _, err = b.IssuePurchase(fix, at("2026-12-13"))
	if err == nil || !strings.Contains(err.Error(), v1.Voucher.DocNo) {
		t.Fatalf("correction did not name the voucher still standing: %v", err)
	}
	if _, err := b.CancelEntry(Cancel{TargetID: v1.ID, Reason: "purchase being corrected"}, at("2026-12-13")); err != nil {
		t.Fatal(err)
	}
	e2 := mustIssue(t, b, fix, "2026-12-13")
	if e2.Purchase.DocNo != "SI/2627/0002" {
		t.Fatalf("a corrected self-invoice takes the next number, never the old one: %s", e2.Purchase.DocNo)
	}
	view := b.View()
	if view.Purchases[0].Status != StatusSuperseded || view.Purchases[0].SupersededBy != e2.ID {
		t.Fatalf("original not marked: %+v", view.Purchases[0])
	}
	if view.Totals.Live != 1 || view.Totals.ValuePaise != 1200000 || view.Totals.TaxPaise != 60000 || view.Totals.PaidPaise != 0 {
		t.Fatalf("totals %+v", view.Totals)
	}
	if _, err := b.IssueVoucher(VoucherInput{PurchaseID: e1.ID, PaymentDate: "2026-12-13", Amount: "1"}, at("2026-12-13")); err == nil {
		t.Fatal("a voucher against a superseded purchase was accepted")
	}
	v2, _ := b.IssueVoucher(VoucherInput{PurchaseID: e2.ID, PaymentDate: "2026-12-13", Amount: "12000"}, at("2026-12-13"))
	if v2.Voucher.DocNo != "PV/2627/0002" {
		t.Fatalf("cancelled voucher numbers are not reused: %s", v2.Voucher.DocNo)
	}
	if _, err := b.CancelEntry(Cancel{TargetID: e2.ID, Reason: "x"}, at("2026-12-13")); err == nil {
		t.Fatal("cancelled a purchase with a live voucher")
	}
	if _, err := b.CancelEntry(Cancel{TargetID: v2.ID}, at("2026-12-13")); err == nil {
		t.Fatal("cancelled without a reason")
	}
}

// Trap 16: totals do not depend on the order the entries were recorded in.
func TestReplayOrderDoesNotChangeTotals(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-12-01")
	e1 := mustIssue(t, b, gtaInput("2026-12-01", "10000", Unregistered), "2026-12-05")
	e2 := mustIssue(t, b, gtaInput("2026-12-02", "777.77", Unregistered), "2026-12-05")
	v1, _ := b.IssueVoucher(VoucherInput{PurchaseID: e1.ID, PaymentDate: "2026-12-05", Amount: "3000"}, at("2026-12-05"))
	_, _ = b.IssueVoucher(VoucherInput{PurchaseID: e2.ID, PaymentDate: "2026-12-05", Amount: "777.77"}, at("2026-12-05"))
	_, _ = b.CancelEntry(Cancel{TargetID: v1.ID, Reason: "wrong amount"}, at("2026-12-06"))
	_, _ = b.IssueVoucher(VoucherInput{PurchaseID: e1.ID, PaymentDate: "2026-12-06", Amount: "10000"}, at("2026-12-06"))
	fix := gtaInput("2026-12-03", "5000", Unregistered)
	e3 := mustIssue(t, b, fix, "2026-12-07")
	fix.Supersedes, fix.Reason = e3.ID, "typo"
	fix.Value = "5500"
	mustIssue(t, b, fix, "2026-12-08")

	want := b.View().Totals
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 50; i++ {
		shuffled := &Book{Profile: b.Profile, Rates: b.Rates, Entries: append([]Entry(nil), b.Entries...)}
		rng.Shuffle(len(shuffled.Entries), func(i, j int) { shuffled.Entries[i], shuffled.Entries[j] = shuffled.Entries[j], shuffled.Entries[i] })
		if got := shuffled.View().Totals; got != want {
			t.Fatalf("order changed the totals: %+v vs %+v", got, want)
		}
	}
	// 10000 + 777.77 + 5500 at 5% intra-state.
	if want.ValuePaise != 1627777 || want.TaxPaise != 25000*2+1944*2+13750*2 || want.PaidPaise != 1077777 {
		t.Fatalf("totals %+v", want)
	}
}

func TestNumberingByFinancialYear(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-01-01")
	a := mustIssue(t, b, gtaInput("2027-03-30", "100", Unregistered), "2027-03-31")
	c := mustIssue(t, b, gtaInput("2027-03-30", "100", Unregistered), "2027-04-01")
	if a.Purchase.DocNo != "SI/2627/0001" || c.Purchase.DocNo != "SI/2728/0001" {
		t.Fatalf("%s %s", a.Purchase.DocNo, c.Purchase.DocNo)
	}
	if err := b.SetProfile(Profile{Name: "x", SIPrefix: "TOOLONG"}); err == nil {
		t.Fatal("a 7-character prefix was accepted")
	}
	if err := b.SetProfile(Profile{Name: "x", SIPrefix: "A", PVPrefix: "A"}); err == nil {
		t.Fatal("the same prefix for both series was accepted")
	}
}

func TestPrepareRefusesBadInput(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-01-01")
	cases := map[string]func(*PurchaseInput){
		"future receipt":        func(in *PurchaseInput) { in.Facts.SupplyDate = "2026-12-30" },
		"comma as decimal":      func(in *PurchaseInput) { in.Value = "1,5" },
		"misplaced group":       func(in *PurchaseInput) { in.Value = "1,00,00" },
		"no value":              func(in *PurchaseInput) { in.Value = "" },
		"no code":               func(in *PurchaseInput) { in.Code = "99" },
		"GSTIN on unregistered": func(in *PurchaseInput) { in.Supplier.GSTIN = "29AAGCB7383J1Z4" },
		"no supplier state":     func(in *PurchaseInput) { in.Supplier.State = "" },
		"not reverse charge":    func(in *PurchaseInput) { in.Facts.Answers = map[string]string{"cn": "yes", "bill": "18"} },
		"bad place of supply":   func(in *PurchaseInput) { in.PlaceOfSupply = "99" },
		"correction of nothing": func(in *PurchaseInput) { in.Supersedes = "E9"; in.Reason = "x" },
		"no supplier name":      func(in *PurchaseInput) { in.Supplier.Name = " " },
		"goods code mismatch": func(in *PurchaseInput) {
			in.Facts.RuleID = "goods-e-waste"
			in.Facts.Answers = nil
			in.Quantity = "1"
			in.Unit = "kg"
		},
		"quantity with a comma":  func(in *PurchaseInput) { in.Quantity = "1,5" },
		"description left blank": func(in *PurchaseInput) { in.Description = "" },
	}
	for name, change := range cases {
		in := gtaInput("2026-12-20", "10,000", Unregistered)
		change(&in)
		if _, err := b.Prepare(in, at("2026-12-29")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Both groupings are accepted.
	for _, v := range []string{"1,00,000", "100,000", "100000.00"} {
		prep, err := b.Prepare(gtaInput("2026-12-20", v, Unregistered), at("2026-12-29"))
		if err != nil || prep.Purchase.ValuePaise != 10000000 {
			t.Errorf("%s: %v %d", v, err, prep.Purchase.ValuePaise)
		}
	}
	empty := New()
	prep, _ := empty.Prepare(gtaInput("2026-12-20", "100", Unregistered), at("2026-12-29"))
	if len(prep.Blockers) < 4 {
		t.Fatalf("an empty profile must block issue: %v", prep.Blockers)
	}
}

func TestCheckRefusesBrokenFile(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-01-01")
	e := mustIssue(t, b, gtaInput("2026-12-20", "100", Unregistered), "2026-12-29")
	_, _ = b.IssueVoucher(VoucherInput{PurchaseID: e.ID, PaymentDate: "2026-12-29", Amount: "100"}, at("2026-12-29"))
	if err := b.Check(); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	broken := New()
	_ = json.Unmarshal(bytes.Replace(raw, []byte(`"purchaseId":"E1"`), []byte(`"purchaseId":"E7"`), 1), broken)
	if err := broken.Check(); err == nil {
		t.Fatal("a voucher pointing at nothing was accepted")
	}
	dup := New()
	_ = json.Unmarshal(bytes.Replace(raw, []byte(`"id":"E2"`), []byte(`"id":"E1"`), 1), dup)
	if err := dup.Check(); err == nil {
		t.Fatal("a duplicate id was accepted")
	}
}

func TestDocumentsCarryEveryParticular(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-01-01")
	e := mustIssue(t, b, gtaInput("2026-12-20", "10000", Unregistered), "2026-12-29")
	view := b.View()
	doc := SelfInvoiceDocument(*e.Purchase, &view.Purchases[0], false)
	clauses := map[string]bool{}
	for _, f := range doc.Fields {
		clauses[f.Clause] = true
	}
	for _, c := range []string{"46(a)", "46(b)", "46(c)", "46(d)", "46(g)", "46(h)", "46(j), 46(k)", "46(n)", "46(p)"} {
		if !clauses[c] {
			t.Errorf("self-invoice missing %s", c)
		}
	}
	if len(doc.TaxRows) != 2 || doc.TaxRows[0].Rate != "2.5%" || doc.Total != "Rs 500.00" {
		t.Fatalf("tax rows %+v total %s", doc.TaxRows, doc.Total)
	}
	if !strings.Contains(strings.Join(doc.Notes, " "), "own working layout") {
		t.Fatal("the layout notice is missing")
	}
	draft := SelfInvoiceDocument(*e.Purchase, nil, true)
	if !strings.Contains(strings.Join(draft.Stamps, " "), "DRAFT") {
		t.Fatal("draft not stamped")
	}
	v, _ := b.IssueVoucher(VoucherInput{PurchaseID: e.ID, PaymentDate: "2026-12-29", Amount: "10000"}, at("2026-12-29"))
	vd := VoucherDocument(*v.Voucher, *e.Purchase, StatusLive, "")
	vc := map[string]bool{}
	for _, f := range vd.Fields {
		vc[f.Clause] = true
	}
	for _, c := range []string{"52(a)", "52(b)", "52(c)", "52(d)", "52(e)", "52(f)", "52(i)"} {
		if !vc[c] {
			t.Errorf("voucher missing %s", c)
		}
	}
	var csv bytes.Buffer
	if err := WriteCSV(&csv, b.View()); err != nil || !strings.Contains(csv.String(), "SI/2627/0001") || !strings.Contains(csv.String(), "PV/2627/0001") {
		t.Fatalf("csv: %v\n%s", err, csv.String())
	}
}

func TestGSTINCheck(t *testing.T) {
	if g, err := CheckGSTIN(" 27aapfu0939f1zv "); err != nil || g != "27AAPFU0939F1ZV" {
		t.Fatalf("%q %v", g, err)
	}
	for _, bad := range []string{"27AAPFU0939F1ZX", "99AAPFU0939F1ZV", "27AAPFU0939F1Z", "27AAPF00939F1ZV"} {
		if _, err := CheckGSTIN(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestMoneyParsing(t *testing.T) {
	good := map[string]int64{"1,00,000": 10000000, "100,000": 10000000, "Rs 12.5": 1250, "₹ 0.01": 1, "1,234,567.89": 123456789}
	for in, want := range good {
		if got, err := ParseRupees(in); err != nil || got != want {
			t.Errorf("%q: %d %v", in, got, err)
		}
	}
	for _, bad := range []string{"1,5", "1,00,00", "80,50", "10.005", "-5", "12a"} {
		if _, err := ParseRupees(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if FormatRupees(123456789) != "Rs 12,34,567.89" {
		t.Fatal(FormatRupees(123456789))
	}
	if FinancialYear("2027-03-31") != "2627" || FinancialYear("2027-04-01") != "2728" {
		t.Fatal("financial year")
	}
}

// Review MSME-468: swapping the two series prefixes made a payment voucher
// take a number a self-invoice already had. Rules 46(b) and 52(b) need each
// number unique for the financial year.
func TestNumberAlreadyUsedIsRefused(t *testing.T) {
	b := book(t)
	confirm(t, b, "gta", "5", "2026-12-20")
	e := mustIssue(t, b, gtaInput("2026-12-20", "10000", Unregistered), "2026-12-21")
	if e.Purchase.DocNo != "SI/2627/0001" {
		t.Fatalf("first number %s", e.Purchase.DocNo)
	}
	p := company
	p.SIPrefix, p.PVPrefix = "RC", "SI"
	if err := b.SetProfile(p); err != nil {
		t.Fatal(err)
	}
	if v, err := b.IssueVoucher(VoucherInput{PurchaseID: e.ID, PaymentDate: "2026-12-21", Amount: "100"}, at("2026-12-21")); err == nil {
		t.Fatalf("voucher took a used number: %s", v.Voucher.DocNo)
	}
}

// Review MSME-468: "today" was the computer's own date. On a machine set
// to UTC, 00:30 IST on 1 January 2027 was still 31 December: the self-invoice
// was dated a day early and its IRN was not marked required.
func TestTodayIsIndiaTime(t *testing.T) {
	utc := time.Date(2026, 12, 31, 19, 0, 0, 0, time.UTC) // 00:30 IST, 1 Jan 2027
	if d := Day(utc); d != "2027-01-01" {
		t.Fatalf("Day = %s", d)
	}
	b := book(t)
	p := company
	p.EInvoice = true
	if err := b.SetProfile(p); err != nil {
		t.Fatal(err)
	}
	if err := b.SetRate("gta", "5", utc); err != nil {
		t.Fatal(err)
	}
	prep, err := b.Prepare(gtaInput("2026-12-20", "10000", Unregistered), utc)
	if err != nil {
		t.Fatal(err)
	}
	if prep.Purchase.DocDate != "2027-01-01" || !prep.Purchase.IRNRequired {
		t.Fatalf("dated %s, IRN required %v", prep.Purchase.DocDate, prep.Purchase.IRNRequired)
	}
}
