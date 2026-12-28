package rcm

// rules.go is the ONE data file of this tool. Every reverse-charge entry it
// knows, every default rate and every date it turns on is here, each with the
// source it was read from. Nothing else in the package states a rate.
//
// The list is partial on purpose. An entry not here is reported as "not in this
// tool's list", never as "no reverse charge". Rates other than the GTA's are
// this tool's own reading and are shipped UNCONFIRMED: the register refuses to
// issue a document at a rate the operator has not confirmed.

// ListReadOn is when the sources below were last read for this tool.
const ListReadOn = "2026-12-29"

// Dates that rules turn on, named so a test can pin each one.
const (
	GSTStart             = "2017-07-01"
	GTARateReform        = "2025-09-22" // 12% GTA option ended; 18% option began
	CabRateCorrection    = "2026-11-01" // serial 15 now reads 9% central tax, not 6%
	IntermediaryRemoved  = "2026-03-30" // IGST s.13(8)(b) removed by the Finance Act 2026
	ScrapGoodsAdded      = "2026-11-01" // used cooking oil, plastic, tyre and e-waste on the goods list
	CommercialRentStart  = "2024-10-10" // serial 5AB inserted
	RentCompositionOutBy = "2025-02-01" // conservative: 07/2025-CT(Rate) took composition tenants out in January 2025
	SelfInvoiceDays      = 30           // Rule 47A, from 2024-11-01
	Rule47AStart         = "2024-11-01"
	EInvoiceRCMStart     = "2027-01-01" // Notification 04/2026-CT: IRN for RCM self-invoices
	EInvoiceVoluntary    = "2026-12-15" // portals open; voluntary until 31 Dec 2026
)

// Sources, cited by the rules below and printed in the interface.
const (
	srcRCMServices = "https://taxroutine.com/repository/gst-notifications/rcm-services/"
	srcDhruva57    = "https://www.dhruvaadvisors.com/wp-content/uploads/2026/11/57th-GST-Council-Meeting.pdf"
	srcGSTCouncil  = "https://gstcouncil.gov.in/sites/default/files/2025-09/faq.pdf"
	srcN15of2025   = "https://accounts.iith.ac.in/pdf/GST/15-2025-CTR-eng1758171762.pdf"
	srcGTAOptions  = "https://www.aaptaxlaw.com/gst-online/gst-on-goods-transport-agency-gta-5-or-18-percent-rcm.html"
	srcScrap       = "https://taxgst.in/gst-scrap-rcm-tds-november-2026/"
	srcCab         = "https://calcguru.in/tax-updates/gst-new-exemptions-rent-a-cab-rcm-tot-toll-1-november-2026/"
	srcGT13_8      = "https://www.grantthornton.in/en/insights/articles/gst-on-intermediary-services/"
	srcRule46      = "https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter6/rule46_v1.00.html"
	srcRule47A     = "https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter6/rule47a_v1.00.html"
	srcRule52      = "https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter6/rule52_v1.00.html"
)

// Outcomes of one answer.
const (
	Continue = "continue" // this answer does not decide; go on
	NotRCM   = "not-rcm"  // this answer takes the purchase outside the entry
	Unclear  = "unclear"  // this answer means the tool cannot decide
)

// Option is one answer to a question. From gates its outcome by the date of
// the supply: on or after From the Outcome applies, before it the Else pair.
type Option struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Outcome     string `json:"outcome"`
	Reason      string `json:"reason,omitempty"`
	From        string `json:"from,omitempty"`
	ElseOutcome string `json:"elseOutcome,omitempty"`
	ElseReason  string `json:"elseReason,omitempty"`
}

// Question is asked for one entry, about the supplier or the supply.
type Question struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Hint    string   `json:"hint,omitempty"`
	Options []Option `json:"options"`
}

// Supplier conditions an entry can carry.
const (
	SupplierAny          = "any"          // registered or not, inside India
	SupplierUnregistered = "unregistered" // only an unregistered supplier
	SupplierForeign      = "foreign"      // located outside India
)

// Rule is one entry of a reverse-charge notification.
type Rule struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Kind         string `json:"kind"` // "service" or "goods"
	Notification string `json:"notification"`
	Serial       string `json:"serial"`
	Section      string `json:"section"`
	SupplierText string `json:"supplierText"`
	RecipientTxt string `json:"recipientText"`
	SupplierMust string `json:"supplierMust"`
	// RecipientBodyCorporate: only a company, LLP or other body corporate is the recipient the entry names.
	RecipientBodyCorporate bool `json:"recipientBodyCorporate"`
	// NoComposition: a composition taxpayer is outside the entry, from CompositionOutFrom ("" = always).
	NoComposition      bool   `json:"noComposition"`
	CompositionOutFrom string `json:"compositionOutFrom,omitempty"`
	CompositionNote    string `json:"compositionNote,omitempty"`
	From               string `json:"from"`
	// DefaultRateBP is the rate the tool starts from, in basis points (500 = 5%). 0 = none: the operator must type it.
	DefaultRateBP int64      `json:"defaultRateBP"`
	RateBasis     string     `json:"rateBasis"`
	RateSourced   bool       `json:"rateSourced"`
	CodeHint      string     `json:"codeHint,omitempty"`
	Questions     []Question `json:"questions"`
	Notes         []string   `json:"notes"`
	Sources       []string   `json:"sources"`
}

var yesNo = func(yes, no Option) []Option {
	yes.Value, no.Value = "yes", "no"
	if yes.Label == "" {
		yes.Label = "Yes"
	}
	if no.Label == "" {
		no.Label = "No"
	}
	return []Option{yes, no}
}

var rules = []Rule{
	{
		ID:            "gta",
		Title:         "Road transport of goods by a goods transport agency (GTA)",
		Kind:          "service",
		Notification:  "13/2017-CT(Rate)",
		Serial:        "1",
		Section:       "CGST Act s.9(3)",
		SupplierText:  "Goods transport agency (GTA) that has not opted to pay tax itself",
		RecipientTxt:  "A factory, society, co-operative society, registered person, body corporate, partnership firm or casual taxable person",
		SupplierMust:  SupplierAny,
		From:          GSTStart,
		DefaultRateBP: 500,
		RateBasis:     "5% with no input credit for the GTA, paid by you under reverse charge (GST Council FAQ on the 22 September 2025 rates).",
		RateSourced:   true,
		Questions: []Question{{
			ID:   "cn",
			Text: "Did the transporter issue a consignment note (lorry receipt, LR or bilty) for this carriage?",
			Hint: "A goods transport agency is a person who transports goods by road and issues a consignment note.",
			Options: yesNo(
				Option{Outcome: Continue},
				Option{Outcome: NotRCM, Label: "No: a truck owner or hirer paid for the trip, no consignment note",
					Reason: "Without a consignment note the transporter is not a goods transport agency, so serial 1 does not apply. Check the transport service under its own entry."},
			),
		}, {
			ID:   "bill",
			Text: "What GST does the transporter's bill (consignment note) charge?",
			Hint: "Read the tax lines on the bill itself, not what you expected.",
			Options: []Option{
				{Value: "none", Label: "None: no GST charged, or the bill says tax is payable by the recipient", Outcome: Continue},
				{Value: "5", Label: "5% charged by the transporter", Outcome: NotRCM,
					Reason: "The GTA has opted to charge 5% itself (no input credit for it). That is forward charge: pay the bill as invoiced and do not pay the tax again under reverse charge. Keep the GTA's declaration on file."},
				{Value: "12", Label: "12% charged by the transporter", Outcome: Unclear, From: GTARateReform,
					Reason:      "The 12% GTA option ended on 22 September 2025. A bill dated from then that charges 12% is wrong: ask the transporter for a corrected bill at 5% or 18%, or confirm that you are to pay 5% under reverse charge.",
					ElseOutcome: NotRCM, ElseReason: "Before 22 September 2025 a GTA could opt to charge 12% itself with credit: that was forward charge."},
				{Value: "18", Label: "18% charged by the transporter", Outcome: NotRCM, From: GTARateReform,
					Reason:      "The GTA has opted to charge 18% itself with full credit. That is forward charge: no reverse charge on this bill.",
					ElseOutcome: Unclear, ElseReason: "18% was not a GTA option before 22 September 2025: check the bill with the transporter."},
			},
		}},
		Notes: []string{
			"A GTA opts for forward charge (5% or 18%) by a declaration made before the financial year starts. Without that option the business customer pays 5% under reverse charge.",
			"From 1 November 2026, delivery of goods sold through an e-commerce operator (not postal or courier) has its own 5% rule and the operator pays: that is not this entry.",
			"Freight paid to a truck owner who issues no consignment note is not a GTA service: this entry does not apply to it.",
		},
		Sources: []string{srcGSTCouncil, srcGTAOptions, srcRCMServices, srcDhruva57},
	},
	{
		ID:            "advocate",
		Title:         "Legal services by an advocate or a firm of advocates",
		Kind:          "service",
		Notification:  "13/2017-CT(Rate)",
		Serial:        "2",
		Section:       "CGST Act s.9(3)",
		SupplierText:  "An individual advocate including a senior advocate, or a firm of advocates",
		RecipientTxt:  "Any business entity located in the taxable territory",
		SupplierMust:  SupplierAny,
		From:          GSTStart,
		DefaultRateBP: 1800,
		RateBasis:     "18%: this tool's understanding of the rate on legal services. It was not read from the rate notification for this tool: confirm it.",
		Questions: []Question{{
			ID:   "who",
			Text: "Who is supplying the legal service?",
			Options: []Option{
				{Value: "advocate", Label: "An individual advocate (including a senior advocate)", Outcome: Continue},
				{Value: "firm", Label: "A firm of advocates", Outcome: Continue},
				{Value: "other", Label: "Someone else, such as a legal consultancy company or a non-advocate", Outcome: Unclear,
					Reason: "Serial 2 covers advocates and firms of advocates only. Check whether the supplier is to charge GST itself."},
			},
		}},
		Notes: []string{
			"Legal services to a business entity whose turnover in the preceding financial year was within the registration threshold are exempt under Notification 12/2017-CT(Rate). This tool does not test that exemption.",
		},
		Sources: []string{srcRCMServices},
	},
	{
		ID:                     "director",
		Title:                  "Services of a director to the company",
		Kind:                   "service",
		Notification:           "13/2017-CT(Rate)",
		Serial:                 "6",
		Section:                "CGST Act s.9(3)",
		SupplierText:           "A director of a company or a body corporate",
		RecipientTxt:           "The company or body corporate located in the taxable territory",
		SupplierMust:           SupplierAny,
		RecipientBodyCorporate: true,
		From:                   GSTStart,
		DefaultRateBP:          1800,
		RateBasis:              "18%: this tool's understanding of the general rate on these services. Not read from the rate notification for this tool: confirm it.",
		Questions: []Question{{
			ID:   "salary",
			Text: "Is this paid as salary to a director employed under a contract of employment?",
			Options: yesNo(
				Option{Outcome: NotRCM, Reason: "Services by an employee to the employer in the course of employment are not a supply (CGST Act Schedule III, para 1). Sitting fees and commission paid outside employment are."},
				Option{Outcome: Continue, Label: "No: sitting fees, commission or other payment outside employment"},
			),
		}},
		Sources: []string{srcRCMServices},
	},
	{
		ID:            "rent-commercial",
		Title:         "Renting of commercial (non-residential) property from an unregistered landlord",
		Kind:          "service",
		Notification:  "13/2017-CT(Rate)",
		Serial:        "5AB",
		Section:       "CGST Act s.9(3)",
		SupplierText:  "Any unregistered person",
		RecipientTxt:  "Any registered person, other than a composition taxpayer",
		SupplierMust:  SupplierUnregistered,
		NoComposition: true, CompositionOutFrom: RentCompositionOutBy,
		CompositionNote: "Notification 07/2025-CT(Rate) took composition taxpayers out of serial 5AB in January 2025. This tool has not read its exact start date, so it treats a supply from 1 February 2025 as outside the entry and an earlier one as unclear.",
		From:            CommercialRentStart,
		DefaultRateBP:   1800,
		RateBasis:       "18%: this tool's understanding of the rate on renting commercial property. Not read from the rate notification for this tool: confirm it.",
		Questions: []Question{{
			ID:   "property",
			Text: "What kind of property is rented?",
			Options: []Option{
				{Value: "commercial", Label: "Non-residential: shop, office, godown, factory shed, land for business", Outcome: Continue},
				{Value: "residential", Label: "A residential dwelling", Outcome: Unclear,
					Reason: "Renting a residential dwelling to a registered person is serial 5AA, which this tool does not model. Check it yourself."},
			},
		}},
		Notes:   []string{"The place of supply of renting immovable property is where the property is (IGST Act s.12(3)). Set the place of supply to that state."},
		Sources: []string{srcRCMServices, srcDhruva57},
	},
	{
		ID:              "security",
		Title:           "Supply of security personnel",
		Kind:            "service",
		Notification:    "13/2017-CT(Rate)",
		Serial:          "14",
		Section:         "CGST Act s.9(3)",
		SupplierText:    "Any person other than a body corporate",
		RecipientTxt:    "A registered person in the taxable territory (not a composition taxpayer)",
		SupplierMust:    SupplierAny,
		NoComposition:   true,
		CompositionNote: "The proviso to serial 14 excludes a registered person paying tax under section 10 (composition).",
		From:            "2019-01-01",
		DefaultRateBP:   1800,
		RateBasis:       "18%: this tool's understanding of the rate on security services. Not read from the rate notification for this tool: confirm it.",
		Questions: []Question{{
			ID:   "corp",
			Text: "Is the security agency a company or other body corporate?",
			Options: yesNo(
				Option{Outcome: NotRCM, Reason: "A body corporate supplying security personnel charges GST itself (forward charge)."},
				Option{Outcome: Continue, Label: "No: a proprietor, partnership firm or other non-corporate agency"},
			),
		}},
		Sources: []string{srcRCMServices},
	},
	{
		ID:                     "cab",
		Title:                  "Hire of a passenger vehicle with fuel included (rent-a-cab)",
		Kind:                   "service",
		Notification:           "13/2017-CT(Rate)",
		Serial:                 "15",
		Section:                "CGST Act s.9(3)",
		SupplierText:           "Any person other than a body corporate, not charging 9% central tax (from 1 November 2026; 6% before)",
		RecipientTxt:           "Any body corporate located in the taxable territory",
		SupplierMust:           SupplierAny,
		RecipientBodyCorporate: true,
		From:                   "2019-12-31",
		DefaultRateBP:          500,
		RateBasis:              "5% (2.5% central tax + 2.5% State tax): this tool's reading of Notification 11/2017-CT(Rate) serial 10(i) as amended by 15/2025-CT(Rate). Confirm it.",
		Questions: []Question{
			{ID: "corp", Text: "Is the vehicle supplier a company or other body corporate?",
				Options: yesNo(
					Option{Outcome: NotRCM, Reason: "Serial 15 covers suppliers other than a body corporate. A body corporate charges GST itself."},
					Option{Outcome: Continue},
				)},
			{ID: "fuel", Text: "Is the cost of fuel included in the hire charge?",
				Options: yesNo(
					Option{Outcome: Continue},
					Option{Outcome: Unclear, Reason: "Serial 15 covers hire with fuel included in the charge. Hire without fuel falls under a different rate entry: check it yourself."},
				)},
			{ID: "bill", Text: "What GST does the supplier's bill charge?",
				Options: []Option{
					{Value: "none", Label: "None", Outcome: Continue},
					{Value: "18", Label: "18% (9% central tax)", Outcome: NotRCM, From: CabRateCorrection,
						Reason:      "From 1 November 2026 serial 15 excludes a supplier charging 9% central tax (Notification 08/2026-CT(Rate)): this is forward charge.",
						ElseOutcome: Unclear, ElseReason: "From 22 September 2025 to 31 October 2026 serial 15 still read 6%, so read literally an 18% bill stayed within reverse charge. No clarification for that period has been issued: review it with your adviser."},
					{Value: "12", Label: "12% (6% central tax)", Outcome: Unclear, From: GTARateReform,
						Reason:      "The 12% option for this service ended on 22 September 2025. Ask the supplier for a corrected bill.",
						ElseOutcome: NotRCM, ElseReason: "Before 22 September 2025 a supplier charging 6% central tax was outside serial 15: forward charge."},
					{Value: "5", Label: "5% charged by the supplier", Outcome: Unclear,
						Reason: "Under serial 15 the 5% is paid by you under reverse charge. A supplier charging 5% itself does not fit the entry: ask the supplier which basis it is using."},
				}},
		},
		Sources: []string{srcRCMServices, srcDhruva57, srcN15of2025, srcCab},
	},
	{
		ID:           "import-services",
		Title:        "Import of services from a supplier outside India",
		Kind:         "service",
		Notification: "10/2017-IT(Rate)",
		Serial:       "1",
		Section:      "IGST Act s.5(3)",
		SupplierText: "Any person located in a non-taxable territory (outside India)",
		RecipientTxt: "Any person located in the taxable territory, other than a non-taxable online recipient",
		SupplierMust: SupplierForeign,
		From:         GSTStart,
		RateBasis:    "The rate is the rate for the particular service imported. This tool has no default: type it and confirm it.",
		Questions: []Question{
			{ID: "pos", Text: "Is the place of supply in India?",
				Hint: "For most services it is your location as the recipient (IGST Act s.13(2)). Sections 13(3) to 13(13) set the exceptions.",
				Options: []Option{
					{Value: "yes", Label: "Yes: the general rule, our location", Outcome: Continue},
					{Value: "no", Label: "No: an exception puts it outside India", Outcome: NotRCM,
						Reason: "With the place of supply outside India this is not an import of services: no IGST under reverse charge."},
					{Value: "unsure", Label: "Not sure", Outcome: Unclear,
						Reason: "Whether this is an import turns on the place of supply. Settle it under IGST Act s.13 before paying or not paying."},
				}},
			{ID: "intermediary", Text: "Is the foreign supplier an intermediary: an agent or broker arranging supplies between other parties?",
				Options: []Option{
					{Value: "no", Label: "No", Outcome: Continue},
					{Value: "yes", Label: "Yes", Outcome: Continue, From: IntermediaryRemoved,
						Reason:      "Section 13(8)(b) was removed from 30 March 2026, so the general rule (your location) applies and a foreign agent's service is an import.",
						ElseOutcome: NotRCM, ElseReason: "Before 30 March 2026 IGST s.13(8)(b) placed intermediary services at the supplier's location, outside India: not an import."},
				}},
		},
		Notes: []string{
			"Watch: the GST Council has proposed removing IGST s.13(3)(a) (services on goods made available by the recipient). It is not law yet; this tool keeps today's rule.",
			"An import from a related person abroad without consideration, and services to a non-taxable online recipient, are not modelled here.",
			"Tax is integrated tax (IGST) whatever the states.",
		},
		Sources: []string{srcGT13_8, srcDhruva57},
	},
}

// The four goods added on 1 November 2026, each the same shape.
func init() {
	for _, g := range []struct{ id, title, heading string }{
		{"goods-cooking-oil", "Used cooking oil", "1518"},
		{"goods-plastic-scrap", "Waste and scrap of plastics", "3915"},
		{"goods-tyre-scrap", "Waste and scrap of tyres", "4004"},
		{"goods-e-waste", "Electrical and electronic waste and scrap", "8549"},
	} {
		rules = append(rules, Rule{
			ID:           g.id,
			Title:        g.title + " (heading " + g.heading + ") from an unregistered seller",
			Kind:         "goods",
			Notification: "4/2017-CT(Rate), as amended by 04/2026-CT(Rate)",
			Serial:       "one of 2A, 3B, 3C, 9 (which is which was not read)",
			Section:      "CGST Act s.9(3)",
			SupplierText: "An unregistered person",
			RecipientTxt: "A registered person",
			SupplierMust: SupplierUnregistered,
			From:         ScrapGoodsAdded,
			RateBasis:    "This tool has no rate for these goods. Type the rate for heading " + g.heading + " from the current goods rate schedule and confirm it.",
			CodeHint:     g.heading,
			Questions:    []Question{},
			Notes: []string{
				"From 1 November 2026, buying these goods from a REGISTERED seller can require GST TDS under section 51. That is not reverse charge and this tool does not compute it.",
			},
			Sources: []string{srcDhruva57, srcScrap},
		})
	}
}

// NotModelled names entries that are on the notified lists but that this tool
// does not evaluate. The interface shows them so that "not in this tool's list"
// is never read as "no reverse charge". Serials from Notification 13/2017-CT(Rate)
// as listed at srcRCMServices.
var NotModelled = []string{
	"3: services of an arbitral tribunal to a business entity",
	"4: sponsorship (moved to forward charge for body corporates in January 2025)",
	"5 and 5A: services, and renting of property, by government or a local authority",
	"5AA: renting of a residential dwelling to a registered person",
	"5B and 5C: development rights and long-term leases to a promoter",
	"7: insurance agents; 8: recovery agents; 11: direct selling agents; 12 and 13: business facilitators and correspondents",
	"9 and 9A: transfer of copyright by authors, artists, composers and photographers",
	"10: members of the RBI overseeing committee; 16: securities lending",
	"Goods under 4/2017-CT(Rate) other than the four added on 1 November 2026, including metal scrap of chapters 72 to 81, cashew nuts, tobacco leaves, silk yarn and raw cotton",
	"Section 9(4): purchases by the notified classes of buyers (such as real estate promoters) from unregistered suppliers",
}

// Rules returns the list, in order.
func Rules() []Rule { return rules }

// FindRule looks an entry up by its id.
func FindRule(id string) (Rule, bool) {
	for _, r := range rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// Document sources, printed on every document this tool lays out.
var DocumentSources = []string{srcRule46, srcRule52, srcRule47A}
