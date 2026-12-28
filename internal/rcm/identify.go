package rcm

import (
	"fmt"
	"strings"
)

// Entity types a recipient can be. Only the body-corporate ones satisfy an
// entry that names a body corporate as the recipient.
var Entities = []struct {
	Value, Label  string
	BodyCorporate bool
}{
	{"company", "Company (private or public limited)", true},
	{"llp", "Limited liability partnership (LLP)", true},
	{"other-body-corporate", "Other body corporate", true},
	{"partnership", "Partnership firm", false},
	{"proprietor", "Sole proprietor", false},
	{"other", "Other: society, trust, HUF, association", false},
}

func entity(value string) (label string, bodyCorporate, ok bool) {
	for _, e := range Entities {
		if e.Value == value {
			return e.Label, e.BodyCorporate, true
		}
	}
	return "", false, false
}

// Profile is the registered business using the tool: the recipient of every
// purchase and the issuer of every self-invoice and payment voucher.
type Profile struct {
	Name        string `json:"name"`
	GSTIN       string `json:"gstin"`
	Address     string `json:"address"`
	Entity      string `json:"entity"`
	Composition bool   `json:"composition"`
	// EInvoice: aggregate turnover has exceeded Rs 5 crore in a financial year from 2017-18, so e-invoicing applies.
	EInvoice bool   `json:"eInvoice"`
	SIPrefix string `json:"siPrefix"`
	PVPrefix string `json:"pvPrefix"`
}

// StateCode is the business's own state, the first two digits of its GSTIN.
func (p Profile) StateCode() string {
	if len(p.GSTIN) >= 2 {
		return p.GSTIN[:2]
	}
	return ""
}

// Supplier status, asked for every purchase.
const (
	Registered   = "registered"
	Unregistered = "unregistered"
	Foreign      = "foreign"
)

// Facts are what the user says about one purchase.
type Facts struct {
	RuleID         string            `json:"ruleId"`
	SupplyDate     string            `json:"supplyDate"` // date the goods or services were received
	SupplierStatus string            `json:"supplierStatus"`
	Answers        map[string]string `json:"answers"`
}

// Verdict outcomes.
const (
	VerdictRCM        = "rcm"
	VerdictNotRCM     = "not-rcm"
	VerdictUnclear    = "unclear"
	VerdictIncomplete = "incomplete"
	VerdictNotInList  = "not-in-list"
)

// Verdict is the answer, always with the rule it came from.
type Verdict struct {
	Outcome  string   `json:"outcome"`
	Headline string   `json:"headline"`
	Rule     *Rule    `json:"rule,omitempty"`
	Reasons  []string `json:"reasons"`
	Missing  []string `json:"missing"`
	// Document says which documents follow: "self-invoice" when the supplier is
	// unregistered or abroad (s.31(3)(f)), "supplier-invoice" when a registered
	// supplier issues its own invoice. Payment vouchers (s.31(3)(g)) follow either way.
	Document   string `json:"document,omitempty"`
	SupplyType string `json:"supplyType,omitempty"` // e-invoice code: RCMDOM or RCMIMP
}

// Evaluate decides whether reverse charge applies to one purchase. It never
// says "no reverse charge" for a purchase it has no entry for, and never
// flags one merely because the seller is unregistered.
func Evaluate(f Facts, p Profile) Verdict {
	v := Verdict{Reasons: []string{}, Missing: []string{}}
	rule, ok := FindRule(f.RuleID)
	if !ok {
		v.Outcome = VerdictNotInList
		v.Headline = "Not in this tool's list: that is NOT a finding that no reverse charge applies"
		v.Reasons = append(v.Reasons,
			"This tool knows only the entries on its list (read "+ListReadOn+"). Check the purchase against Notification 13/2017-CT(Rate) for services, 4/2017-CT(Rate) for goods and 10/2017-IT(Rate) for imports.",
			"Buying from an unregistered person does not by itself attract reverse charge: the purchase must be on a notified list.")
		return v
	}
	v.Rule = &rule

	day, err := ParseDay(f.SupplyDate, "date the supply was received")
	if err != nil {
		v.Missing = append(v.Missing, err.Error())
	}
	switch f.SupplierStatus {
	case Registered, Unregistered, Foreign:
	case "":
		v.Missing = append(v.Missing, "say whether the supplier is GST-registered, unregistered or outside India")
	default:
		v.Missing = append(v.Missing, fmt.Sprintf("%q is not a supplier status", f.SupplierStatus))
	}
	entityLabel, bodyCorporate, entityKnown := entity(p.Entity)
	if (rule.RecipientBodyCorporate) && !entityKnown {
		v.Missing = append(v.Missing, "set your business type under Business & data: this entry depends on it")
	}

	worst := Continue
	note := func(outcome, reason string) {
		if reason != "" {
			v.Reasons = append(v.Reasons, reason)
		}
		if outcome == NotRCM || (outcome == Unclear && worst != NotRCM) {
			worst = outcome
		}
	}

	if day != "" && day < rule.From {
		note(Unclear, fmt.Sprintf("This entry in this tool starts on %s and the supply was received on %s. The rule that applied then is outside this tool's dated data.", FormatDay(rule.From), FormatDay(day)))
	}

	switch rule.SupplierMust {
	case SupplierUnregistered:
		if f.SupplierStatus == Registered {
			note(NotRCM, "This entry applies only when the supplier is unregistered. A registered supplier charges GST on its own invoice.")
		} else if f.SupplierStatus == Foreign {
			note(Unclear, "This entry is for a supplier in India. For a service from abroad use import of services.")
		}
	case SupplierForeign:
		if f.SupplierStatus == Registered || f.SupplierStatus == Unregistered {
			note(Unclear, "Import of services is from a supplier located outside India. A supplier in India is a different entry.")
		}
	case SupplierAny:
		if f.SupplierStatus == Foreign {
			note(Unclear, "This entry is for a supplier in India. For a service from abroad use import of services.")
		}
	}

	if rule.RecipientBodyCorporate && entityKnown && !bodyCorporate {
		note(NotRCM, fmt.Sprintf("This entry applies only when the recipient is a body corporate. Your business is set as: %s.", entityLabel))
	}
	if rule.NoComposition && p.Composition {
		if rule.CompositionOutFrom == "" || (day != "" && day >= rule.CompositionOutFrom) {
			note(NotRCM, "A composition taxpayer is outside this entry. "+rule.CompositionNote)
		} else {
			note(Unclear, "Your business is set as a composition taxpayer. "+rule.CompositionNote)
		}
	}

	for _, q := range rule.Questions {
		answer := strings.TrimSpace(f.Answers[q.ID])
		if answer == "" {
			v.Missing = append(v.Missing, q.Text)
			continue
		}
		opt, found := findOption(q, answer)
		if !found {
			v.Missing = append(v.Missing, fmt.Sprintf("%q is not an answer to: %s", answer, q.Text))
			continue
		}
		outcome, reason := opt.Outcome, opt.Reason
		if opt.From != "" {
			if day == "" {
				v.Missing = append(v.Missing, "the date of the supply decides the answer to: "+q.Text)
				continue
			}
			if day < opt.From {
				outcome, reason = opt.ElseOutcome, opt.ElseReason
			}
		}
		note(outcome, reason)
	}

	switch {
	case worst == NotRCM:
		v.Outcome = VerdictNotRCM
		v.Headline = "Not reverse charge under " + ruleRef(rule)
	case len(v.Missing) > 0:
		v.Outcome = VerdictIncomplete
		v.Headline = "Answer every question before this tool decides"
	case worst == Unclear:
		v.Outcome = VerdictUnclear
		v.Headline = "This tool cannot decide: read the reasons below"
	default:
		v.Outcome = VerdictRCM
		v.Headline = "Reverse charge applies under " + ruleRef(rule) + ": you pay the tax"
		if f.SupplierStatus == Registered {
			v.Document = "supplier-invoice"
			v.Reasons = append(v.Reasons, "The supplier is registered, so it issues the invoice (marked reverse charge) and you do not self-invoice. You still issue a payment voucher when you pay it (CGST Act s.31(3)(g)).")
		} else {
			v.Document = "self-invoice"
			v.SupplyType = "RCMDOM"
			if f.SupplierStatus == Foreign {
				v.SupplyType = "RCMIMP"
			}
			v.Reasons = append(v.Reasons, fmt.Sprintf("The supplier is not registered in India, so you issue a self-invoice (CGST Act s.31(3)(f)) within %d days of receiving the supply (Rule 47A), and a payment voucher when you pay (s.31(3)(g)).", SelfInvoiceDays))
		}
		v.Reasons = append(v.Reasons, "Tax paid under reverse charge is paid in cash: it is not output tax (CGST Act s.2(82)), so input tax credit cannot be used to pay it.")
	}
	return v
}

func findOption(q Question, value string) (Option, bool) {
	for _, o := range q.Options {
		if o.Value == value {
			return o, true
		}
	}
	return Option{}, false
}

func ruleRef(r Rule) string {
	return fmt.Sprintf("Notification %s serial %s (%s)", r.Notification, r.Serial, r.Section)
}
