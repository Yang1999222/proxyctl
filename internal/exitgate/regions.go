package exitgate

import "strings"

// ClaudeSupportedRegions mirrors, one entry per listed name, Anthropic's "Supported
// Regions Policy" (https://www.anthropic.com/supported-countries), policy effective
// 2026-11-12, fetched 2026-12-19. Do not add codes that are not on that page; update
// only via a reviewed PR against a fresh copy of the page.
var ClaudeSupportedRegions = map[string]struct{}{
	"AD": {}, "AE": {}, "AG": {}, "AL": {}, "AM": {}, "AO": {}, "AR": {}, "AT": {}, "AU": {}, "AZ": {},
	"BA": {}, "BB": {}, "BD": {}, "BE": {}, "BF": {}, "BG": {}, "BH": {}, "BI": {}, "BJ": {}, "BN": {},
	"BO": {}, "BR": {}, "BS": {}, "BT": {}, "BW": {}, "BZ": {},
	"CA": {}, "CD": {}, "CF": {}, "CG": {}, "CH": {}, "CI": {}, "CL": {}, "CM": {}, "CO": {}, "CR": {},
	"CV": {}, "CY": {}, "CZ": {},
	"DE": {}, "DJ": {}, "DK": {}, "DM": {}, "DO": {}, "DZ": {},
	"EC": {}, "EE": {}, "EG": {}, "ER": {}, "ES": {}, "ET": {},
	"FI": {}, "FJ": {}, "FM": {}, "FR": {},
	"GA": {}, "GB": {}, "GD": {}, "GE": {}, "GH": {}, "GM": {}, "GN": {}, "GQ": {}, "GR": {}, "GT": {},
	"GW": {}, "GY": {},
	"HN": {}, "HR": {}, "HT": {}, "HU": {},
	"ID": {}, "IE": {}, "IL": {}, "IN": {}, "IQ": {}, "IS": {}, "IT": {},
	"JM": {}, "JO": {}, "JP": {},
	"KE": {}, "KG": {}, "KH": {}, "KI": {}, "KM": {}, "KN": {}, "KR": {}, "KW": {}, "KZ": {},
	"LA": {}, "LB": {}, "LC": {}, "LI": {}, "LK": {}, "LR": {}, "LS": {}, "LT": {}, "LU": {}, "LV": {},
	"LY": {},
	"MA": {}, "MC": {}, "MD": {}, "ME": {}, "MG": {}, "MH": {}, "MK": {}, "ML": {}, "MN": {}, "MR": {},
	"MT": {}, "MU": {}, "MV": {}, "MW": {}, "MX": {}, "MY": {}, "MZ": {},
	"NA": {}, "NE": {}, "NG": {}, "NI": {}, "NL": {}, "NO": {}, "NP": {}, "NR": {}, "NZ": {},
	"OM": {},
	"PA": {}, "PE": {}, "PG": {}, "PH": {}, "PK": {}, "PL": {}, "PS": {}, "PT": {}, "PW": {}, "PY": {},
	"QA": {},
	"RO": {}, "RS": {}, "RW": {},
	"SA": {}, "SB": {}, "SC": {}, "SD": {}, "SE": {}, "SG": {}, "SI": {}, "SK": {}, "SL": {}, "SM": {},
	"SN": {}, "SO": {}, "SR": {}, "SS": {}, "ST": {}, "SV": {}, "SZ": {},
	"TD": {}, "TG": {}, "TH": {}, "TJ": {}, "TL": {}, "TM": {}, "TN": {}, "TO": {}, "TR": {}, "TT": {},
	"TV": {}, "TW": {}, "TZ": {},
	"UA": {}, "UG": {}, "US": {}, "UY": {}, "UZ": {},
	"VA": {}, "VC": {}, "VN": {}, "VU": {},
	"WS": {},
	"ZA": {}, "ZM": {}, "ZW": {},
}

// ClaudeSupportedTerritories covers the policy clause "territories and dependencies of
// a listed country are also supported", restricted to codes whose parent is
// unambiguous. Associated states (e.g. CK, NU), HK and MO are deliberately absent.
var ClaudeSupportedTerritories = map[string]struct{}{
	"AS": {}, "GU": {}, "MP": {}, "PR": {}, "UM": {}, "VI": {},
	"BL": {}, "GF": {}, "GP": {}, "MF": {}, "MQ": {}, "NC": {}, "PF": {}, "PM": {}, "RE": {}, "TF": {},
	"WF": {}, "YT": {},
	"AI": {}, "BM": {}, "FK": {}, "GG": {}, "GI": {}, "GS": {}, "IM": {}, "IO": {}, "JE": {}, "KY": {},
	"MS": {}, "PN": {}, "SH": {}, "TC": {}, "VG": {},
	"AW": {}, "BQ": {}, "CW": {}, "SX": {},
	"FO": {}, "GL": {},
	"BV": {}, "SJ": {},
	"CC": {}, "CX": {}, "HM": {}, "NF": {},
	"TK": {},
	"AX": {},
}

// unsupportedSubdivisions lists regions excluded by the policy inside an otherwise
// supported country, keyed by country code, matched on normalizeSubdivision output.
var unsupportedSubdivisions = map[string]map[string]struct{}{
	"UA": {
		"crimea": {}, "krym": {}, "sevastopol": {}, "sebastopol": {},
		"donetsk": {}, "donetska": {},
		"kherson": {}, "khersonska": {},
		"luhansk": {}, "lugansk": {}, "luhanska": {},
		"zaporizhzhia": {}, "zaporizhia": {}, "zaporizhzhya": {}, "zaporozhye": {}, "zaporizka": {},
	},
}

// IsSupportedRegion reports whether cc (normalized: trimmed, upper-cased ISO-3166-1
// alpha-2) is a listed country or a territory of one. Invalid codes are never supported.
func IsSupportedRegion(cc string) bool {
	n := normalizeCC(cc)
	if n == "" {
		return false
	}
	if _, ok := ClaudeSupportedRegions[n]; ok {
		return true
	}
	_, ok := ClaudeSupportedTerritories[n]
	return ok
}

// countryHasUnsupportedSubdivisions reports whether cc needs a region to decide support,
// which is also when the probe must fetch region via ipinfo (P8-DESIGN §1.1).
func countryHasUnsupportedSubdivisions(cc string) bool {
	_, ok := unsupportedSubdivisions[normalizeCC(cc)]
	return ok
}

// IsUnsupportedSubdivision reports whether region is an excluded part of country cc
// (e.g. Crimea in UA). Empty or unrecognized regions return false.
func IsUnsupportedSubdivision(cc, region string) bool {
	excluded, ok := unsupportedSubdivisions[normalizeCC(cc)]
	if !ok {
		return false
	}
	_, hit := excluded[normalizeSubdivision(region)]
	return hit
}

func normalizeSubdivision(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte(' ')
		}
	}
	words := strings.Fields(b.String())
	kept := words[:0]
	for _, w := range words {
		switch w {
		case "autonomous", "republic", "of", "the", "oblast", "region", "city", "province", "people", "peoples":
			continue
		}
		kept = append(kept, w)
	}
	return strings.Join(kept, "")
}
