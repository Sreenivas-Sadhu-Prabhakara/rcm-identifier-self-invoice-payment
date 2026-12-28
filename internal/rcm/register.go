package rcm

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// The register is append-only. A self-invoice, a record of a supplier's
// reverse-charge invoice, a payment voucher, a cancellation and an IRN are each
// one entry; nothing is edited and nothing is deleted. A correction is a new
// purchase entry that supersedes the old one, and the old one stays visible
// with its number. Everything a document was worked out from (the rule, the
// rate, the issuer's own details) is copied into the entry, so changing a rate
// or the business profile later cannot rewrite a document already issued.
// Totals are derived by replaying the entries, never stored.

// Entry kinds.
const (
	KindPurchase = "purchase"
	KindVoucher  = "voucher"
	KindCancel   = "cancel"
	KindIRN      = "irn"
)

// RateSetting is the operator's own confirmed rate for one entry.
type RateSetting struct {
	BP          int64  `json:"bp"`
	ConfirmedOn string `json:"confirmedOn"`
}

// Book is everything in the data file.
type Book struct {
	Profile Profile                `json:"profile"`
	Rates   map[string]RateSetting `json:"rates"`
	Entries []Entry                `json:"entries"`
}

// Party is a supplier as printed on a document.
type Party struct {
	Name    string `json:"name"`
	GSTIN   string `json:"gstin"`
	Address string `json:"address"`
	State   string `json:"state"`   // state code, for a supplier in India
	Country string `json:"country"` // for a supplier abroad
}

// Purchase is one reverse-charge purchase: a self-invoice when DocNo is set,
// otherwise the record of a registered supplier's reverse-charge invoice.
type Purchase struct {
	DocNo               string   `json:"docNo"`
	DocDate             string   `json:"docDate"`
	Issuer              Profile  `json:"issuer"`
	Supplier            Party    `json:"supplier"`
	SupplierStatus      string   `json:"supplierStatus"`
	ReceiptDate         string   `json:"receiptDate"`
	RuleID              string   `json:"ruleId"`
	RuleTitle           string   `json:"ruleTitle"`
	Notification        string   `json:"notification"`
	Serial              string   `json:"serial"`
	Section             string   `json:"section"`
	Answers             []string `json:"answers"`
	Reasons             []string `json:"reasons"`
	Document            string   `json:"document"`
	SupplyType          string   `json:"supplyType"`
	Description         string   `json:"description"`
	Code                string   `json:"code"`
	Quantity            string   `json:"quantity"`
	Unit                string   `json:"unit"`
	ValuePaise          int64    `json:"valuePaise"`
	RateBP              int64    `json:"rateBP"`
	RateConfirmedOn     string   `json:"rateConfirmedOn"`
	PlaceOfSupply       string   `json:"placeOfSupply"`
	Tax                 Tax      `json:"tax"`
	SupplierInvoiceNo   string   `json:"supplierInvoiceNo"`
	SupplierInvoiceDate string   `json:"supplierInvoiceDate"`
	DueBy               string   `json:"dueBy"`
	LateDays            int      `json:"lateDays"`
	IRNRequired         bool     `json:"irnRequired"`
	IRNOptional         bool     `json:"irnOptional"`
	Supersedes          string   `json:"supersedes"`
	Reason              string   `json:"reason"`
}

// Voucher is a payment voucher under s.31(3)(g).
type Voucher struct {
	DocNo       string  `json:"docNo"`
	DocDate     string  `json:"docDate"`
	Issuer      Profile `json:"issuer"`
	PurchaseID  string  `json:"purchaseId"`
	PaymentDate string  `json:"paymentDate"`
	AmountPaise int64   `json:"amountPaise"`
	RateBP      int64   `json:"rateBP"`
	Tax         Tax     `json:"tax"`
}

// Cancel withdraws a purchase or a voucher, with a reason.
type Cancel struct {
	TargetID string `json:"targetId"`
	Reason   string `json:"reason"`
}

// IRN records the Invoice Reference Number the IRP returned for a self-invoice.
type IRN struct {
	PurchaseID string `json:"purchaseId"`
	IRN        string `json:"irn"`
	AckNo      string `json:"ackNo"`
	AckDate    string `json:"ackDate"`
}

// Entry is one line of the register. RecordedAt is the machine's clock when it
// was saved; every other date in it is one the user asserted.
type Entry struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	RecordedAt string    `json:"recordedAt"`
	Purchase   *Purchase `json:"purchase,omitempty"`
	Voucher    *Voucher  `json:"voucher,omitempty"`
	Cancel     *Cancel   `json:"cancel,omitempty"`
	IRN        *IRN      `json:"irn,omitempty"`
}

// New starts an empty book.
func New() *Book {
	b := &Book{}
	b.Normalise()
	return b
}

// Normalise fills in what an older or hand-made file may leave out.
func (b *Book) Normalise() {
	if b.Rates == nil {
		b.Rates = map[string]RateSetting{}
	}
	if b.Entries == nil {
		b.Entries = []Entry{}
	}
	if b.Profile.SIPrefix == "" {
		b.Profile.SIPrefix = "SI"
	}
	if b.Profile.PVPrefix == "" {
		b.Profile.PVPrefix = "PV"
	}
}

// ---------- profile and rates ----------

var prefixShape = regexp.MustCompile(`^[A-Z0-9-]{1,6}$`)

// SetProfile checks and saves the business profile. Documents already issued
// keep the copy they were issued with.
func (b *Book) SetProfile(p Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	p.Address = strings.TrimSpace(p.Address)
	if strings.TrimSpace(p.GSTIN) != "" {
		g, err := CheckGSTIN(p.GSTIN)
		if err != nil {
			return err
		}
		p.GSTIN = g
	}
	if p.Entity != "" {
		if _, _, ok := entity(p.Entity); !ok {
			return fmt.Errorf("%q is not a business type this tool knows", p.Entity)
		}
	}
	for _, pre := range []*string{&p.SIPrefix, &p.PVPrefix} {
		*pre = strings.ToUpper(strings.TrimSpace(*pre))
		if *pre != "" && !prefixShape.MatchString(*pre) {
			return fmt.Errorf("a series prefix is 1 to 6 capital letters, digits or hyphens (Rule 46(b) allows letters, digits, - and /; the / is added by the tool): %q", *pre)
		}
	}
	if p.SIPrefix != "" && p.SIPrefix == p.PVPrefix {
		return errors.New("use different prefixes for self-invoices and payment vouchers, so their numbers can never collide")
	}
	b.Profile = p
	b.Normalise()
	return nil
}

func (b *Book) profileProblems() []string {
	var out []string
	p := b.Profile
	if p.Name == "" {
		out = append(out, "your business name (Business & data)")
	}
	if p.GSTIN == "" {
		out = append(out, "your GSTIN (Business & data)")
	}
	if p.Address == "" {
		out = append(out, "your business address (Business & data)")
	}
	if p.Entity == "" {
		out = append(out, "your business type (Business & data)")
	}
	return out
}

// RateFor is the rate this book will use for an entry and the day the
// operator confirmed it ("" = not confirmed: shipped default or none).
func (b *Book) RateFor(ruleID string) (bp int64, confirmedOn string) {
	if s, ok := b.Rates[ruleID]; ok {
		return s.BP, s.ConfirmedOn
	}
	r, _ := FindRule(ruleID)
	return r.DefaultRateBP, ""
}

// SetRate records the operator's confirmed rate for an entry. Typing a rate
// and saving it is the confirmation; it applies to documents issued from now
// on and never to ones already issued.
func (b *Book) SetRate(ruleID, typed string, now time.Time) error {
	if _, ok := FindRule(ruleID); !ok {
		return fmt.Errorf("%q is not an entry in this tool's list", ruleID)
	}
	bp, err := ParsePercent(typed)
	if err != nil {
		return err
	}
	if bp <= 0 {
		return errors.New("type the rate that applies, as a percentage such as 5 or 18: a nil rate cannot be confirmed here")
	}
	if bp > 4000 {
		return fmt.Errorf("%s is above the highest GST rate: check what was typed", FormatPercent(bp))
	}
	b.Rates[ruleID] = RateSetting{BP: bp, ConfirmedOn: Day(now)}
	return nil
}

// ---------- preparing and issuing a purchase ----------

// PurchaseInput is the form for one reverse-charge purchase.
type PurchaseInput struct {
	Facts               Facts  `json:"facts"`
	Supplier            Party  `json:"supplier"`
	Description         string `json:"description"`
	Code                string `json:"code"`
	Quantity            string `json:"quantity"`
	Unit                string `json:"unit"`
	Value               string `json:"value"`
	PlaceOfSupply       string `json:"placeOfSupply"`
	SupplierInvoiceNo   string `json:"supplierInvoiceNo"`
	SupplierInvoiceDate string `json:"supplierInvoiceDate"`
	Supersedes          string `json:"supersedes"`
	Reason              string `json:"reason"`
}

// Prepared is a purchase worked out but not saved. Blockers stop it being
// issued; Warnings are printed with it.
type Prepared struct {
	Purchase Purchase `json:"purchase"`
	Verdict  Verdict  `json:"verdict"`
	Blockers []string `json:"blockers"`
	Warnings []string `json:"warnings"`
}

var (
	codeShape     = regexp.MustCompile(`^[0-9]{4,8}$`)
	quantityShape = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,3})?$`)
)

// Prepare works out a purchase without saving it. An error means the input
// itself is wrong; blockers mean it is right but cannot be issued yet.
func (b *Book) Prepare(in PurchaseInput, now time.Time) (Prepared, error) {
	today := Day(now)
	out := Prepared{Blockers: []string{}, Warnings: []string{}}
	for _, problem := range b.profileProblems() {
		out.Blockers = append(out.Blockers, "set "+problem)
	}

	v := Evaluate(in.Facts, b.Profile)
	out.Verdict = v
	if v.Outcome != VerdictRCM {
		return out, fmt.Errorf("%s. Only a purchase this tool finds to be reverse charge gets these documents", v.Headline)
	}
	rule := *v.Rule
	receipt, _ := ParseDay(in.Facts.SupplyDate, "date the supply was received")
	if receipt > today {
		return out, fmt.Errorf("the supply is dated %s, which is after today (%s)", FormatDay(receipt), FormatDay(today))
	}

	value, err := ParseRupees(in.Value)
	if err != nil {
		return out, err
	}
	if value <= 0 {
		return out, errors.New("give the taxable value of the supply, in rupees")
	}
	p := Purchase{
		DocDate:        today,
		Issuer:         b.Profile,
		SupplierStatus: in.Facts.SupplierStatus,
		ReceiptDate:    receipt,
		RuleID:         rule.ID,
		RuleTitle:      rule.Title,
		Notification:   rule.Notification,
		Serial:         rule.Serial,
		Section:        rule.Section,
		Answers:        answerLines(rule, in.Facts.Answers),
		Reasons:        v.Reasons,
		Document:       v.Document,
		SupplyType:     v.SupplyType,
		Description:    strings.TrimSpace(in.Description),
		Code:           strings.TrimSpace(in.Code),
		Quantity:       strings.TrimSpace(in.Quantity),
		Unit:           strings.ToUpper(strings.TrimSpace(in.Unit)),
		ValuePaise:     value,
		Supersedes:     strings.TrimSpace(in.Supersedes),
		Reason:         strings.TrimSpace(in.Reason),
	}
	if p.Description == "" {
		return out, errors.New("describe the goods or services (Rule 46(h))")
	}
	if !codeShape.MatchString(p.Code) {
		return out, fmt.Errorf("give the HSN or SAC code as 4 to 8 digits (Rule 46(g)); %q was typed", in.Code)
	}
	if rule.CodeHint != "" && !strings.HasPrefix(p.Code, rule.CodeHint) {
		return out, fmt.Errorf("this entry is for heading %s, but the code typed is %s", rule.CodeHint, p.Code)
	}
	if p.Quantity != "" && !quantityShape.MatchString(p.Quantity) {
		return out, fmt.Errorf("the quantity %q is not a plain number (use a full stop for a decimal, no commas)", in.Quantity)
	}
	if rule.Kind == "goods" && (p.Quantity == "" || p.Unit == "") {
		return out, errors.New("for goods give the quantity and its unit (Rule 46(i))")
	}

	// The supplier.
	s := Party{
		Name:    strings.TrimSpace(in.Supplier.Name),
		Address: strings.TrimSpace(in.Supplier.Address),
		Country: strings.TrimSpace(in.Supplier.Country),
	}
	if s.Name == "" {
		return out, errors.New("give the supplier's name")
	}
	switch p.SupplierStatus {
	case Registered:
		g, err := CheckGSTIN(in.Supplier.GSTIN)
		if err != nil {
			return out, fmt.Errorf("supplier GSTIN: %w", err)
		}
		if g == b.Profile.GSTIN {
			return out, errors.New("the supplier's GSTIN is your own")
		}
		s.GSTIN, s.State = g, g[:2]
		p.SupplierInvoiceNo = strings.TrimSpace(in.SupplierInvoiceNo)
		if p.SupplierInvoiceNo == "" {
			return out, errors.New("give the number of the supplier's invoice: a registered supplier issues the invoice")
		}
		d, err := ParseDay(in.SupplierInvoiceDate, "date of the supplier's invoice")
		if err != nil {
			return out, err
		}
		if d > today {
			return out, errors.New("the supplier's invoice is dated after today")
		}
		p.SupplierInvoiceDate = d
	case Unregistered:
		if strings.TrimSpace(in.Supplier.GSTIN) != "" {
			return out, errors.New("an unregistered supplier has no GSTIN: if it has one, it is registered, so say so")
		}
		if _, ok := LookupState(in.Supplier.State); !ok {
			return out, errors.New("give the state the supplier is in")
		}
		s.State = in.Supplier.State
		if s.Address == "" {
			return out, errors.New("give the supplier's address (Rule 46(a))")
		}
	case Foreign:
		if strings.TrimSpace(in.Supplier.GSTIN) != "" {
			return out, errors.New("a supplier outside India has no Indian GSTIN")
		}
		if s.Country == "" {
			return out, errors.New("give the supplier's country")
		}
		if s.Address == "" {
			return out, errors.New("give the supplier's address (Rule 46(a))")
		}
	}
	p.Supplier = s

	// Place of supply and the tax heads.
	pos := strings.TrimSpace(in.PlaceOfSupply)
	if pos == "" || p.SupplierStatus == Foreign {
		pos = b.Profile.StateCode()
	}
	if _, ok := LookupState(pos); !ok {
		if pos == "" {
			out.Blockers = append(out.Blockers, "set your GSTIN, so the place of supply is known")
		} else {
			return out, fmt.Errorf("%q is not a state code for the place of supply", pos)
		}
	}
	p.PlaceOfSupply = pos

	// The rate, as the operator confirmed it.
	p.RateBP, p.RateConfirmedOn = b.RateFor(rule.ID)
	switch {
	case p.RateBP == 0:
		out.Blockers = append(out.Blockers, fmt.Sprintf("type and confirm the rate for %q under Rates & rules: this tool ships no rate for it", rule.Title))
	case p.RateConfirmedOn == "":
		out.Blockers = append(out.Blockers, fmt.Sprintf("confirm the rate %s for %q under Rates & rules: it is this tool's default, not yet checked by you", FormatPercent(p.RateBP), rule.Title))
	}
	inter, ut := TaxHeads(p.SupplierStatus, s.State, pos)
	p.Tax = ComputeTax(value, p.RateBP, inter, ut)
	if p.RateBP > 0 && p.Tax.Total() == 0 {
		out.Warnings = append(out.Warnings, "The tax rounds to nil paise on a value this small. The liability is still there; check the value typed.")
	}

	// The self-invoice clock and the IRN.
	if p.Document == "self-invoice" {
		if receipt >= Rule47AStart {
			p.DueBy = AddDays(receipt, SelfInvoiceDays)
			if today > p.DueBy {
				p.LateDays = DaysBetween(p.DueBy, today)
				out.Warnings = append(out.Warnings, fmt.Sprintf("Issued %d days after the Rule 47A limit of %s (30 days from receipt on %s). It is still to be issued; the delay itself is a default.", p.LateDays, FormatDay(p.DueBy), FormatDay(receipt)))
			}
		} else {
			out.Warnings = append(out.Warnings, "The supply was received before 1 November 2024, when Rule 47A's 30-day limit started: no limit is computed.")
		}
		if b.Profile.EInvoice {
			p.IRNRequired = today >= EInvoiceRCMStart
			p.IRNOptional = !p.IRNRequired && today >= EInvoiceVoluntary
		}
	}

	// A correction.
	if p.Supersedes != "" {
		if err := b.checkCorrectable(p.Supersedes); err != nil {
			return out, err
		}
		if p.Reason == "" {
			return out, errors.New("say why the earlier entry is being corrected")
		}
	}
	out.Purchase = p
	return out, nil
}

func answerLines(r Rule, answers map[string]string) []string {
	out := []string{}
	for _, q := range r.Questions {
		if o, ok := findOption(q, answers[q.ID]); ok {
			out = append(out, q.Text+" "+o.Label)
		}
	}
	return out
}

// IssuePurchase saves a prepared purchase and gives a self-invoice its number.
func (b *Book) IssuePurchase(in PurchaseInput, now time.Time) (Entry, Prepared, error) {
	prep, err := b.Prepare(in, now)
	if err != nil {
		return Entry{}, prep, err
	}
	if len(prep.Blockers) > 0 {
		return Entry{}, prep, errors.New("not issued: first " + strings.Join(prep.Blockers, "; "))
	}
	p := prep.Purchase
	if p.Document == "self-invoice" {
		no, err := b.nextNumber(KindPurchase, b.Profile.SIPrefix, p.DocDate)
		if err != nil {
			return Entry{}, prep, err
		}
		p.DocNo = no
	}
	e := b.append(KindPurchase, now)
	e.Purchase = &p
	b.Entries[len(b.Entries)-1] = e
	return e, prep, nil
}

// ---------- vouchers, cancellations, IRNs ----------

// VoucherInput is the form for a payment voucher.
type VoucherInput struct {
	PurchaseID  string `json:"purchaseId"`
	PaymentDate string `json:"paymentDate"`
	Amount      string `json:"amount"`
}

// IssueVoucher records a payment to the supplier of a live purchase and lays
// out its voucher. A payment cannot exceed what is still unpaid.
func (b *Book) IssueVoucher(in VoucherInput, now time.Time) (Entry, error) {
	if probs := b.profileProblems(); len(probs) > 0 {
		return Entry{}, errors.New("not issued: first set " + strings.Join(probs, "; "))
	}
	view := b.View()
	row, ok := view.purchase(in.PurchaseID)
	if !ok {
		return Entry{}, fmt.Errorf("no purchase %q in the register", in.PurchaseID)
	}
	if row.Status != StatusLive {
		return Entry{}, fmt.Errorf("purchase %s is %s: a voucher goes against the live entry", in.PurchaseID, row.Status)
	}
	paid, err := ParseDay(in.PaymentDate, "date of payment")
	if err != nil {
		return Entry{}, err
	}
	if paid > Day(now) {
		return Entry{}, errors.New("a payment voucher is issued when you pay: the payment date cannot be after today")
	}
	amount, err := ParseRupees(in.Amount)
	if err != nil {
		return Entry{}, err
	}
	if amount <= 0 {
		return Entry{}, errors.New("give the amount paid to the supplier")
	}
	if amount > row.OutstandingPaise {
		return Entry{}, fmt.Errorf("%s is more than the %s still unpaid on this purchase", FormatRupees(amount), FormatRupees(row.OutstandingPaise))
	}
	p := row.Entry.Purchase
	no, err := b.nextNumber(KindVoucher, b.Profile.PVPrefix, Day(now))
	if err != nil {
		return Entry{}, err
	}
	e := b.append(KindVoucher, now)
	e.Voucher = &Voucher{
		DocNo: no, DocDate: Day(now), Issuer: b.Profile,
		PurchaseID: in.PurchaseID, PaymentDate: paid, AmountPaise: amount,
		RateBP: p.RateBP, Tax: ComputeTax(amount, p.RateBP, p.Tax.Inter, p.Tax.UT),
	}
	b.Entries[len(b.Entries)-1] = e
	return e, nil
}

// CancelEntry withdraws a live purchase (with no live vouchers) or a live voucher.
func (b *Book) CancelEntry(in Cancel, now time.Time) (Entry, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return Entry{}, errors.New("say why it is being cancelled")
	}
	view := b.View()
	if row, ok := view.purchase(in.TargetID); ok {
		if err := b.checkCorrectable(in.TargetID); err != nil {
			return Entry{}, err
		}
		_ = row
	} else if vr, ok := view.voucher(in.TargetID); ok {
		if vr.Status != StatusLive {
			return Entry{}, fmt.Errorf("voucher %s is already %s", vr.Voucher.DocNo, vr.Status)
		}
	} else {
		return Entry{}, fmt.Errorf("no purchase or voucher %q in the register", in.TargetID)
	}
	e := b.append(KindCancel, now)
	e.Cancel = &in
	b.Entries[len(b.Entries)-1] = e
	return e, nil
}

// checkCorrectable refuses to supersede or cancel a purchase that is not live,
// or that still has live payment vouchers: those were printed at the old
// figures, and they are named so the operator cancels them first.
func (b *Book) checkCorrectable(id string) error {
	view := b.View()
	row, ok := view.purchase(id)
	if !ok {
		return fmt.Errorf("no purchase %q in the register", id)
	}
	if row.Status != StatusLive {
		return fmt.Errorf("purchase %s is already %s", id, row.Status)
	}
	var live []string
	for _, v := range row.Vouchers {
		if v.Status == StatusLive {
			live = append(live, fmt.Sprintf("%s (%s paid, tax %s at %s)", v.Voucher.DocNo, FormatRupees(v.Voucher.AmountPaise), FormatRupees(v.Voucher.Tax.Total()), FormatPercent(v.Voucher.RateBP)))
		}
	}
	if len(live) > 0 {
		return fmt.Errorf("payment vouchers still stand against this purchase at its old figures: %s. Cancel them first, then correct it, then issue new vouchers against the corrected entry", strings.Join(live, ", "))
	}
	return nil
}

var irnShape = regexp.MustCompile(`^[0-9a-f]{64}$`)

// AttachIRN records the IRN the Invoice Registration Portal returned.
func (b *Book) AttachIRN(in IRN, now time.Time) (Entry, error) {
	view := b.View()
	row, ok := view.purchase(in.PurchaseID)
	if !ok {
		return Entry{}, fmt.Errorf("no purchase %q in the register", in.PurchaseID)
	}
	p := row.Entry.Purchase
	if row.Status != StatusLive {
		return Entry{}, fmt.Errorf("purchase %s is %s", in.PurchaseID, row.Status)
	}
	if p.DocNo == "" {
		return Entry{}, errors.New("only a self-invoice gets an IRN from this tool")
	}
	if !p.IRNRequired && !p.IRNOptional {
		return Entry{}, errors.New("this self-invoice was not within e-invoicing when it was issued")
	}
	if row.IRN != nil {
		return Entry{}, errors.New("an IRN is already recorded for this self-invoice")
	}
	in.IRN = strings.ToLower(strings.TrimSpace(in.IRN))
	if !irnShape.MatchString(in.IRN) {
		return Entry{}, errors.New("an IRN is 64 characters, digits 0-9 and letters a-f: copy it whole from the IRP")
	}
	in.AckNo = strings.TrimSpace(in.AckNo)
	ack, err := ParseDay(in.AckDate, "acknowledgement date")
	if err != nil {
		return Entry{}, err
	}
	if ack > Day(now) || ack < p.DocDate {
		return Entry{}, fmt.Errorf("the acknowledgement date must fall between the self-invoice date %s and today", FormatDay(p.DocDate))
	}
	in.AckDate = ack
	e := b.append(KindIRN, now)
	e.IRN = &in
	b.Entries[len(b.Entries)-1] = e
	return e, nil
}

// ---------- numbering ----------

func (b *Book) append(kind string, now time.Time) Entry {
	e := Entry{ID: fmt.Sprintf("E%d", len(b.Entries)+1), Kind: kind, RecordedAt: now.Format(time.RFC3339)}
	b.Entries = append(b.Entries, e)
	return e
}

// nextNumber gives the next number in a financial year's series: consecutive,
// never reused (a cancelled number stays taken), at most 16 characters (Rule
// 46(b) and Rule 52(b)).
func (b *Book) nextNumber(kind, prefix, day string) (string, error) {
	fy := FinancialYear(day)
	n := 1
	for _, e := range b.Entries {
		switch {
		case kind == KindPurchase && e.Purchase != nil && e.Purchase.DocNo != "" && FinancialYear(e.Purchase.DocDate) == fy:
			n++
		case kind == KindVoucher && e.Voucher != nil && FinancialYear(e.Voucher.DocDate) == fy:
			n++
		}
	}
	no := fmt.Sprintf("%s/%s/%04d", prefix, fy, n)
	if len(no) > 16 {
		return "", fmt.Errorf("the next number %s is longer than the 16 characters Rule 46(b) allows: shorten the prefix", no)
	}
	for _, e := range b.Entries { // a prefix changed back or swapped can land on a number already printed
		if (e.Purchase != nil && e.Purchase.DocNo == no) || (e.Voucher != nil && e.Voucher.DocNo == no) {
			return "", fmt.Errorf("the next number %s is already on a document in this register: choose a series prefix under Business & data that has not been used this financial year", no)
		}
	}
	return no, nil
}
