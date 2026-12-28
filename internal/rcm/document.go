package rcm

import "fmt"

// document.go is the ONE place the layout of a self-invoice and a payment
// voucher is decided. No form is prescribed for either: Rule 46 and Rule 52 of
// the CGST Rules 2017 list the particulars each must contain, and this layout is
// this tool's own arrangement of those particulars, each labelled with the
// clause it answers. The interface draws whatever this file returns and adds
// nothing of its own.

// LayoutNotice is printed on every document.
const LayoutNotice = "This is this tool's own working layout of the particulars listed in Rule 46 (tax invoice) and Rule 52 (payment voucher) of the CGST Rules 2017, as read on CBIC's site on " + ListReadOn + ". No layout is prescribed. Check it against the current rules before you rely on it."

// Field is one labelled particular.
type Field struct {
	Clause string `json:"clause"`
	Label  string `json:"label"`
	Value  string `json:"value"`
}

// TaxRow is one tax head.
type TaxRow struct {
	Head   string `json:"head"`
	Rate   string `json:"rate"`
	Amount string `json:"amount"`
}

// Document is a laid-out self-invoice or payment voucher.
type Document struct {
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	Number  string   `json:"number"`
	Stamps  []string `json:"stamps"`
	Fields  []Field  `json:"fields"`
	Value   string   `json:"value"`
	TaxRows []TaxRow `json:"taxRows"`
	Total   string   `json:"total"`
	Notes   []string `json:"notes"`
	Sources []string `json:"sources"`
}

func partyLine(name, address, gstin string) string {
	s := name
	if address != "" {
		s += ", " + address
	}
	if gstin != "" {
		s += " · GSTIN " + gstin
	}
	return s
}

func taxRows(t Tax, rateBP int64) []TaxRow {
	half := FormatPercent(rateBP / 2)
	if rateBP%2 == 1 {
		half = fmt.Sprintf("%d.%03d%%", rateBP/200, (rateBP%200)*5)
	}
	switch {
	case t.Inter:
		return []TaxRow{{"Integrated tax (IGST)", FormatPercent(rateBP), FormatRupees(t.IGST)}}
	case t.UT:
		return []TaxRow{{"Central tax (CGST)", half, FormatRupees(t.CGST)}, {"Union territory tax (UTGST)", half, FormatRupees(t.UTGST)}}
	default:
		return []TaxRow{{"Central tax (CGST)", half, FormatRupees(t.CGST)}, {"State tax (SGST)", half, FormatRupees(t.SGST)}}
	}
}

func placeOfSupply(code string, inter bool) string {
	s := StateLabel(code)
	if inter {
		s += " (inter-State)"
	} else {
		s += " (intra-State)"
	}
	return s
}

// SelfInvoiceDocument lays out a self-invoice under s.31(3)(f). For a
// registered supplier there is no self-invoice; the same call lays out the
// register's own record of the supplier's invoice, titled as such.
func SelfInvoiceDocument(p Purchase, row *PurchaseRow, draft bool) Document {
	d := Document{Kind: "self-invoice", Stamps: []string{}, Notes: []string{}, Sources: DocumentSources}
	if p.DocNo != "" || draft && p.Document == "self-invoice" {
		d.Title = "Self-invoice (tax invoice issued by the recipient, CGST Act s.31(3)(f))"
		d.Number = p.DocNo
		if d.Number == "" {
			d.Number = "(number given on issue)"
		}
	} else {
		d.Kind = "supplier-invoice-record"
		d.Title = "Record of a registered supplier's reverse-charge invoice (no self-invoice is issued)"
		d.Number = p.SupplierInvoiceNo
	}
	if draft {
		d.Stamps = append(d.Stamps, "DRAFT: not issued, not numbered")
	}
	if row != nil {
		switch row.Status {
		case StatusCancelled:
			d.Stamps = append(d.Stamps, "CANCELLED: "+row.CancelReason)
		case StatusSuperseded:
			d.Stamps = append(d.Stamps, "SUPERSEDED by entry "+row.SupersededBy)
		}
		if row.IRNState == "missing" {
			d.Stamps = append(d.Stamps, "IRN REQUIRED: report this self-invoice to the IRP; it is not complete without its IRN")
		}
	} else if p.IRNRequired {
		d.Stamps = append(d.Stamps, "IRN REQUIRED once issued: report it to the IRP")
	}

	f := []Field{}
	add := func(clause, label, value string) { f = append(f, Field{clause, label, value}) }
	supplier := p.Supplier
	supplierAddr := supplier.Address
	if supplier.Country != "" {
		supplierAddr += ", " + supplier.Country
	} else if supplier.State != "" {
		supplierAddr += ", " + StateLabel(supplier.State)
	}
	if d.Kind == "self-invoice" {
		reg := "not registered"
		if p.SupplierStatus == Foreign {
			reg = "located outside India"
		}
		add("46(a)", "Supplier ("+reg+": no GSTIN)", partyLine(supplier.Name, supplierAddr, ""))
		add("46(b)", "Self-invoice number", d.Number)
		add("46(c)", "Date of issue", FormatDay(p.DocDate))
		add("46(d)", "Recipient, issuing this self-invoice", partyLine(p.Issuer.Name, p.Issuer.Address, p.Issuer.GSTIN))
	} else {
		add("46(a)", "Supplier (registered)", partyLine(supplier.Name, supplierAddr, supplier.GSTIN))
		add("", "Supplier's invoice number and date", p.SupplierInvoiceNo+" of "+FormatDay(p.SupplierInvoiceDate))
		add("46(d)", "Recipient", partyLine(p.Issuer.Name, p.Issuer.Address, p.Issuer.GSTIN))
		add("", "Recorded in this register on", FormatDay(p.DocDate))
	}
	add("", "Date the supply was received", FormatDay(p.ReceiptDate))
	add("46(g)", "HSN / SAC", p.Code)
	add("46(h)", "Description", p.Description)
	if p.Quantity != "" {
		add("46(i)", "Quantity", p.Quantity+" "+p.Unit)
	}
	add("46(j), 46(k)", "Value of supply (taxable value)", FormatRupees(p.ValuePaise))
	add("46(n)", "Place of supply", placeOfSupply(p.PlaceOfSupply, p.Tax.Inter))
	add("46(p)", "Tax payable on reverse charge", "Yes: "+p.Notification+" serial "+p.Serial+" ("+p.Section+")")
	if p.SupplyType != "" && d.Kind == "self-invoice" {
		add("", "E-invoice supply type (schema 1.2)", p.SupplyType)
	}
	if row != nil && row.IRN != nil {
		add("46(r)", "IRN", row.IRN.IRN)
		add("", "Acknowledgement", row.IRN.AckNo+" of "+FormatDay(row.IRN.AckDate))
	}
	d.Fields = f
	d.Value = FormatRupees(p.ValuePaise)
	d.TaxRows = taxRows(p.Tax, p.RateBP)
	d.Total = FormatRupees(p.Tax.Total())

	if d.Kind == "self-invoice" {
		if p.DueBy != "" {
			n := fmt.Sprintf("Rule 47A: due within 30 days of receipt, by %s.", FormatDay(p.DueBy))
			if p.LateDays > 0 {
				n += fmt.Sprintf(" Issued %d days late.", p.LateDays)
			}
			d.Notes = append(d.Notes, n)
		}
		if p.IRNRequired || p.IRNOptional {
			d.Notes = append(d.Notes, "46(r): the e-invoice printed from the IRP carries the QR code with the IRN. This tool does not produce the IRP upload file or the QR code.")
		} else if p.Issuer.EInvoice {
			d.Notes = append(d.Notes, "46(s): I/We hereby declare that though our aggregate turnover in any preceding financial year from 2017-18 onwards is more than the aggregate turnover notified under sub-rule (4) of rule 48, we are not required to prepare an invoice in terms of the provisions of the said sub-rule.")
		}
	}
	d.Notes = append(d.Notes, "The tax is payable by the recipient in cash, not from input tax credit.", "46(q): Signature of the recipient or authorised representative: ______________________", LayoutNotice)
	return d
}

// VoucherDocument lays out a payment voucher under s.31(3)(g) and Rule 52.
func VoucherDocument(v Voucher, p Purchase, status, cancelReason string) Document {
	d := Document{Kind: "payment-voucher", Title: "Payment voucher (CGST Act s.31(3)(g))", Number: v.DocNo, Stamps: []string{}, Sources: DocumentSources}
	if status == StatusCancelled {
		d.Stamps = append(d.Stamps, "CANCELLED: "+cancelReason)
	}
	supplierAddr := p.Supplier.Address
	if p.Supplier.Country != "" {
		supplierAddr += ", " + p.Supplier.Country
	}
	ref := p.DocNo
	if ref == "" {
		ref = "supplier invoice " + p.SupplierInvoiceNo
	}
	d.Fields = []Field{
		{"52(a)", "Supplier", partyLine(p.Supplier.Name, supplierAddr, p.Supplier.GSTIN)},
		{"52(b)", "Voucher number", v.DocNo},
		{"52(c)", "Date of issue", FormatDay(v.DocDate)},
		{"", "Date of payment", FormatDay(v.PaymentDate)},
		{"52(d)", "Recipient, issuing this voucher", partyLine(v.Issuer.Name, v.Issuer.Address, v.Issuer.GSTIN)},
		{"52(e)", "Description", p.Description + " (HSN/SAC " + p.Code + ")"},
		{"", "Against", ref + " · " + p.Notification + " serial " + p.Serial},
		{"52(f)", "Amount paid", FormatRupees(v.AmountPaise)},
		{"52(i)", "Place of supply", placeOfSupply(p.PlaceOfSupply, v.Tax.Inter)},
	}
	d.Value = FormatRupees(v.AmountPaise)
	d.TaxRows = taxRows(v.Tax, v.RateBP)
	d.Total = FormatRupees(v.Tax.Total())
	d.Notes = []string{
		"52(g), 52(h): tax payable by the recipient under reverse charge on the amount paid, at the rate of the purchase it is against.",
		"52(j): Signature: ______________________",
		LayoutNotice,
	}
	return d
}
