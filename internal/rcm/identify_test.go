package rcm

import (
	"strings"
	"testing"
)

var company = Profile{Name: "Made-up Tools Pvt Ltd", GSTIN: "27AAPFU0939F1ZV", Address: "Plot 1, MIDC, Pune", Entity: "company"}

func facts(rule, date, supplier string, answers map[string]string) Facts {
	return Facts{RuleID: rule, SupplyDate: date, SupplierStatus: supplier, Answers: answers}
}

func outcome(t *testing.T, f Facts, p Profile, want string) Verdict {
	t.Helper()
	v := Evaluate(f, p)
	if v.Outcome != want {
		t.Fatalf("%s %s: got %s (%s) reasons %v missing %v", f.RuleID, f.SupplyDate, v.Outcome, v.Headline, v.Reasons, v.Missing)
	}
	return v
}

// Hazard 1: a purchase missing from the list must never read as "no reverse
// charge", and an unregistered seller alone must never flag one.
func TestNotInListIsNeverAnAllClear(t *testing.T) {
	v := outcome(t, facts("other", "2026-12-01", Unregistered, nil), company, VerdictNotInList)
	if !strings.Contains(v.Headline, "NOT a finding") {
		t.Fatalf("headline reads as an all-clear: %q", v.Headline)
	}
	if v.Document != "" {
		t.Fatal("a purchase not in the list was given a document")
	}
}

func TestUnregisteredSellerAloneDoesNotFlag(t *testing.T) {
	// Scrap goods from a REGISTERED seller: not reverse charge.
	outcome(t, facts("goods-plastic-scrap", "2026-12-01", Registered, nil), company, VerdictNotRCM)
	// The same goods before the entry existed: the tool cannot say.
	outcome(t, facts("goods-plastic-scrap", "2026-10-31", Unregistered, nil), company, VerdictUnclear)
	// From 1 November 2026, from an unregistered seller: reverse charge with a self-invoice.
	v := outcome(t, facts("goods-plastic-scrap", "2026-11-01", Unregistered, nil), company, VerdictRCM)
	if v.Document != "self-invoice" || v.SupplyType != "RCMDOM" {
		t.Fatalf("document %q supply type %q", v.Document, v.SupplyType)
	}
}

// Hazard 2: the three valid GTA cases and the dead 12% option.
func TestGTAThreeCases(t *testing.T) {
	bill := func(b string) map[string]string { return map[string]string{"cn": "yes", "bill": b} }
	outcome(t, facts("gta", "2026-12-01", Registered, bill("none")), company, VerdictRCM)
	outcome(t, facts("gta", "2026-12-01", Registered, bill("5")), company, VerdictNotRCM)
	outcome(t, facts("gta", "2026-12-01", Registered, bill("18")), company, VerdictNotRCM)
	v := outcome(t, facts("gta", "2025-09-22", Registered, bill("12")), company, VerdictUnclear)
	if !strings.Contains(strings.Join(v.Reasons, " "), "22 September 2025") {
		t.Fatalf("12%% bill not explained: %v", v.Reasons)
	}
	outcome(t, facts("gta", "2025-09-21", Registered, bill("12")), company, VerdictNotRCM)
	outcome(t, facts("gta", "2025-09-21", Registered, bill("18")), company, VerdictUnclear)
	// A registered GTA under reverse charge issues its own invoice: no self-invoice.
	v = outcome(t, facts("gta", "2026-12-01", Registered, bill("none")), company, VerdictRCM)
	if v.Document != "supplier-invoice" || v.SupplyType != "" {
		t.Fatalf("registered GTA: document %q type %q", v.Document, v.SupplyType)
	}
	// An unregistered GTA: self-invoice.
	v = outcome(t, facts("gta", "2026-12-01", Unregistered, bill("none")), company, VerdictRCM)
	if v.Document != "self-invoice" {
		t.Fatalf("unregistered GTA: document %q", v.Document)
	}
}

func TestEveryVerdictNamesItsRule(t *testing.T) {
	for _, r := range Rules() {
		v := Evaluate(facts(r.ID, "2026-12-01", Unregistered, nil), company)
		if v.Rule == nil || v.Rule.Serial == "" || v.Rule.Notification == "" || len(v.Rule.Sources) == 0 {
			t.Fatalf("%s: verdict without its rule and source", r.ID)
		}
		if v.Outcome == "" || v.Headline == "" {
			t.Fatalf("%s: bare verdict", r.ID)
		}
		if !r.RateSourced && r.DefaultRateBP > 0 && !strings.Contains(r.RateBasis, "onfirm") {
			t.Fatalf("%s: an unsourced default rate must say to confirm it", r.ID)
		}
	}
}

func TestIncompleteAnswersDoNotDecide(t *testing.T) {
	v := outcome(t, facts("gta", "2026-12-01", Registered, nil), company, VerdictIncomplete)
	if len(v.Missing) == 0 {
		t.Fatal("no missing question named")
	}
	outcome(t, facts("gta", "", Registered, map[string]string{"cn": "yes", "bill": "none"}), company, VerdictIncomplete)
	outcome(t, facts("gta", "2026-12-01", "", map[string]string{"cn": "yes", "bill": "none"}), company, VerdictIncomplete)
	// An answer that is not one of the options is refused, not read as "no".
	outcome(t, facts("gta", "2026-12-01", Registered, map[string]string{"cn": "yes", "bill": "None"}), company, VerdictIncomplete)
}

func TestIntermediaryDateGate(t *testing.T) {
	a := map[string]string{"pos": "yes", "intermediary": "yes"}
	outcome(t, facts("import-services", "2026-03-29", Foreign, a), company, VerdictNotRCM)
	v := outcome(t, facts("import-services", "2026-03-30", Foreign, a), company, VerdictRCM)
	if v.SupplyType != "RCMIMP" || v.Document != "self-invoice" {
		t.Fatalf("import: %q %q", v.SupplyType, v.Document)
	}
	outcome(t, facts("import-services", "2026-12-01", Foreign, map[string]string{"pos": "unsure", "intermediary": "no"}), company, VerdictUnclear)
	outcome(t, facts("import-services", "2026-12-01", Unregistered, map[string]string{"pos": "yes", "intermediary": "no"}), company, VerdictUnclear)
	// A domestic entry with a supplier abroad is not decided either.
	outcome(t, facts("advocate", "2026-12-01", Foreign, map[string]string{"who": "advocate"}), company, VerdictUnclear)
}

func TestCabEntry(t *testing.T) {
	a := func(bill string) map[string]string {
		return map[string]string{"corp": "no", "fuel": "yes", "bill": bill}
	}
	outcome(t, facts("cab", "2026-11-01", Unregistered, a("none")), company, VerdictRCM)
	outcome(t, facts("cab", "2026-11-01", Registered, a("18")), company, VerdictNotRCM)
	outcome(t, facts("cab", "2026-10-31", Registered, a("18")), company, VerdictUnclear)
	// A partnership firm is not a body corporate: the entry does not apply.
	firm := company
	firm.Entity = "partnership"
	outcome(t, facts("cab", "2026-11-01", Unregistered, a("none")), firm, VerdictNotRCM)
	// No business type set: the tool asks rather than guessing.
	blank := company
	blank.Entity = ""
	outcome(t, facts("cab", "2026-11-01", Unregistered, a("none")), blank, VerdictIncomplete)
}

func TestCommercialRentAndComposition(t *testing.T) {
	a := map[string]string{"property": "commercial"}
	outcome(t, facts("rent-commercial", "2026-12-01", Unregistered, a), company, VerdictRCM)
	outcome(t, facts("rent-commercial", "2026-12-01", Registered, a), company, VerdictNotRCM)
	outcome(t, facts("rent-commercial", "2024-10-09", Unregistered, a), company, VerdictUnclear)
	comp := company
	comp.Composition = true
	outcome(t, facts("rent-commercial", "2025-02-01", Unregistered, a), comp, VerdictNotRCM)
	outcome(t, facts("rent-commercial", "2025-01-10", Unregistered, a), comp, VerdictUnclear)
	outcome(t, facts("security", "2026-12-01", Unregistered, map[string]string{"corp": "no"}), comp, VerdictNotRCM)
}

func TestDirectorSalaryIsNotASupply(t *testing.T) {
	outcome(t, facts("director", "2026-12-01", Unregistered, map[string]string{"salary": "yes"}), company, VerdictNotRCM)
	outcome(t, facts("director", "2026-12-01", Unregistered, map[string]string{"salary": "no"}), company, VerdictRCM)
}

func TestRuleData(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Rules() {
		if seen[r.ID] {
			t.Fatalf("duplicate rule %s", r.ID)
		}
		seen[r.ID] = true
		if _, err := ParseDay(r.From, "from"); err != nil {
			t.Fatalf("%s: %v", r.ID, err)
		}
		for _, q := range r.Questions {
			for _, o := range q.Options {
				if o.Value == "" || o.Label == "" {
					t.Fatalf("%s/%s: option without value or label", r.ID, q.ID)
				}
				if o.From != "" && o.ElseOutcome == "" {
					t.Fatalf("%s/%s/%s: dated option without an outcome for earlier dates", r.ID, q.ID, o.Value)
				}
			}
		}
	}
	if r, _ := FindRule("gta"); r.DefaultRateBP != 500 || !r.RateSourced {
		t.Fatal("GTA default must be the sourced 5%")
	}
	for _, id := range []string{"import-services", "goods-cooking-oil", "goods-plastic-scrap", "goods-tyre-scrap", "goods-e-waste"} {
		if r, _ := FindRule(id); r.DefaultRateBP != 0 {
			t.Fatalf("%s must ship with no rate", id)
		}
	}
}

// Review MSME-468: a truck owner who issues no consignment note is not a
// GTA, so serial 1 must not say "reverse charge" and open a self-invoice.
func TestGTAWithoutConsignmentNoteIsNotThisEntry(t *testing.T) {
	v := outcome(t, facts("gta", "2026-12-10", Unregistered, map[string]string{"cn": "no", "bill": "none"}), company, VerdictNotRCM)
	if v.Document != "" || !strings.Contains(strings.Join(v.Reasons, " "), "consignment note") {
		t.Fatalf("no consignment note: document %q reasons %v", v.Document, v.Reasons)
	}
	outcome(t, facts("gta", "2026-12-10", Unregistered, map[string]string{"bill": "none"}), company, VerdictIncomplete)
}
