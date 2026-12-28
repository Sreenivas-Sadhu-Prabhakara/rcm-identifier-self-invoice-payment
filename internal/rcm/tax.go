package rcm

// Tax is the tax on one document, in paise, by head.
type Tax struct {
	Inter bool  `json:"inter"` // inter-state or import: integrated tax
	UT    bool  `json:"ut"`    // intra-state in a union territory without legislature: UTGST in place of SGST
	IGST  int64 `json:"igst"`
	CGST  int64 `json:"cgst"`
	SGST  int64 `json:"sgst"`
	UTGST int64 `json:"utgst"`
}

// Total is the sum of every head.
func (t Tax) Total() int64 { return t.IGST + t.CGST + t.SGST + t.UTGST }

// ComputeTax works the tax on a value at a rate. Each head is rounded half up
// to the paisa on its own, as each head is a separate liability: CGST and SGST
// at 5% are each 2.5% of the value, and their sum can differ from a 5% IGST
// figure by one paisa.
func ComputeTax(valuePaise, rateBP int64, inter, ut bool) Tax {
	t := Tax{Inter: inter, UT: ut && !inter}
	if inter {
		t.IGST = MulDivHalfUp(valuePaise, rateBP, 10000)
		return t
	}
	half := MulDivHalfUp(valuePaise, rateBP, 20000)
	t.CGST = half
	if t.UT {
		t.UTGST = half
	} else {
		t.SGST = half
	}
	return t
}

// TaxHeads decides integrated or central-plus-state tax. An import is always
// integrated tax. For a supplier in India it is integrated tax when the
// supplier's state and the place of supply differ.
func TaxHeads(supplierStatus, supplierState, placeOfSupply string) (inter, ut bool) {
	if supplierStatus == Foreign {
		return true, false
	}
	if supplierState != placeOfSupply {
		return true, false
	}
	s, _ := LookupState(placeOfSupply)
	return false, s.UT
}
