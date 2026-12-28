package rcm

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// State is a GST state or union territory code, the first two digits of every
// GSTIN. UT marks a union territory without its own legislature, where the
// second half of intra-state tax is Union territory tax (UTGST) and not State
// tax (SGST).
type State struct {
	Code string `json:"code"`
	Name string `json:"name"`
	UT   bool   `json:"ut"`
}

var states = map[string]State{
	"01": {"01", "Jammu and Kashmir", false},
	"02": {"02", "Himachal Pradesh", false},
	"03": {"03", "Punjab", false},
	"04": {"04", "Chandigarh", true},
	"05": {"05", "Uttarakhand", false},
	"06": {"06", "Haryana", false},
	"07": {"07", "Delhi", false},
	"08": {"08", "Rajasthan", false},
	"09": {"09", "Uttar Pradesh", false},
	"10": {"10", "Bihar", false},
	"11": {"11", "Sikkim", false},
	"12": {"12", "Arunachal Pradesh", false},
	"13": {"13", "Nagaland", false},
	"14": {"14", "Manipur", false},
	"15": {"15", "Mizoram", false},
	"16": {"16", "Tripura", false},
	"17": {"17", "Meghalaya", false},
	"18": {"18", "Assam", false},
	"19": {"19", "West Bengal", false},
	"20": {"20", "Jharkhand", false},
	"21": {"21", "Odisha", false},
	"22": {"22", "Chhattisgarh", false},
	"23": {"23", "Madhya Pradesh", false},
	"24": {"24", "Gujarat", false},
	"26": {"26", "Dadra and Nagar Haveli and Daman and Diu", true},
	"27": {"27", "Maharashtra", false},
	"29": {"29", "Karnataka", false},
	"30": {"30", "Goa", false},
	"31": {"31", "Lakshadweep", true},
	"32": {"32", "Kerala", false},
	"33": {"33", "Tamil Nadu", false},
	"34": {"34", "Puducherry", false},
	"35": {"35", "Andaman and Nicobar Islands", true},
	"36": {"36", "Telangana", false},
	"37": {"37", "Andhra Pradesh", false},
	"38": {"38", "Ladakh", true},
	"97": {"97", "Other Territory", true},
}

// States lists every code in order, for the interface.
func States() []State {
	out := make([]State, 0, len(states))
	for _, s := range states {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// LookupState finds a state by its two-digit code.
func LookupState(code string) (State, bool) {
	s, ok := states[strings.TrimSpace(code)]
	return s, ok
}

// StateLabel prints "Karnataka (29)", the form Rule 46(n) asks for.
func StateLabel(code string) string {
	if s, ok := states[code]; ok {
		return fmt.Sprintf("%s (%s)", s.Name, s.Code)
	}
	return code
}

var gstinShape = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)

const gstinChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// CheckGSTIN normalises a typed GSTIN and refuses one whose shape, state code
// or check character is wrong, so a mistyped digit is caught here and not by
// the portal a month later.
func CheckGSTIN(typed string) (string, error) {
	g := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(typed), " ", ""))
	if g == "" {
		return "", fmt.Errorf("give the GSTIN")
	}
	if !gstinShape.MatchString(g) {
		return "", fmt.Errorf("%q is not the shape of a GSTIN (2 digits, 10-character PAN, entity code, Z, check character)", typed)
	}
	if _, ok := states[g[:2]]; !ok {
		return "", fmt.Errorf("%q starts with %s, which is not a state code", typed, g[:2])
	}
	if want := gstinCheckChar(g[:14]); g[14] != want {
		return "", fmt.Errorf("%q fails the GSTIN check character (expected %c at the end): look for a mistyped character", typed, want)
	}
	return g, nil
}

func gstinCheckChar(first14 string) byte {
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(gstinChars, first14[i])
		factor := 1
		if i%2 == 1 {
			factor = 2
		}
		p := v * factor
		sum += p/36 + p%36
	}
	return gstinChars[(36-sum%36)%36]
}
