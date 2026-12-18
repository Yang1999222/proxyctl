package exitgate

// ClaudeSupportedRegions is the built-in static ISO-3166-1 alpha-2 table consulted
// only when ExitPolicy.RequireSupportedArea is true. It is a self-maintained constant
// list (no third-party geo database); update via a reviewed PR.
var ClaudeSupportedRegions = map[string]struct{}{
	"AD": {}, "AE": {}, "AG": {}, "AL": {}, "AM": {}, "AO": {}, "AR": {}, "AT": {}, "AU": {}, "AZ": {},
	"BA": {}, "BB": {}, "BD": {}, "BE": {}, "BF": {}, "BG": {}, "BH": {}, "BI": {}, "BJ": {}, "BN": {},
	"BO": {}, "BR": {}, "BS": {}, "BT": {}, "BW": {}, "BZ": {},
	"CA": {}, "CG": {}, "CH": {}, "CI": {}, "CL": {}, "CM": {}, "CO": {}, "CR": {}, "CV": {}, "CY": {}, "CZ": {},
	"DE": {}, "DJ": {}, "DK": {}, "DM": {}, "DO": {}, "DZ": {},
	"EC": {}, "EE": {}, "EG": {}, "ES": {},
	"FI": {}, "FJ": {}, "FM": {}, "FR": {},
	"GA": {}, "GB": {}, "GD": {}, "GE": {}, "GH": {}, "GM": {}, "GN": {}, "GQ": {}, "GR": {}, "GT": {}, "GW": {}, "GY": {},
	"HN": {}, "HR": {}, "HT": {}, "HU": {},
	"ID": {}, "IE": {}, "IL": {}, "IN": {}, "IQ": {}, "IS": {}, "IT": {},
	"JM": {}, "JO": {}, "JP": {},
	"KE": {}, "KG": {}, "KH": {}, "KI": {}, "KM": {}, "KN": {}, "KR": {}, "KW": {}, "KZ": {},
	"LA": {}, "LB": {}, "LC": {}, "LI": {}, "LK": {}, "LR": {}, "LS": {}, "LT": {}, "LU": {}, "LV": {},
	"MA": {}, "MC": {}, "MD": {}, "ME": {}, "MG": {}, "MH": {}, "MK": {}, "MN": {}, "MR": {}, "MT": {},
	"MU": {}, "MV": {}, "MW": {}, "MX": {}, "MY": {}, "MZ": {},
	"NA": {}, "NE": {}, "NG": {}, "NL": {}, "NO": {}, "NP": {}, "NR": {}, "NZ": {},
	"OM": {},
	"PA": {}, "PE": {}, "PG": {}, "PH": {}, "PK": {}, "PL": {}, "PS": {}, "PT": {}, "PW": {}, "PY": {},
	"QA": {},
	"RO": {}, "RS": {}, "RW": {},
	"SA": {}, "SB": {}, "SC": {}, "SE": {}, "SG": {}, "SI": {}, "SK": {}, "SL": {}, "SM": {}, "SN": {},
	"SR": {}, "ST": {}, "SV": {}, "SZ": {},
	"TD": {}, "TG": {}, "TH": {}, "TJ": {}, "TL": {}, "TM": {}, "TN": {}, "TO": {}, "TR": {}, "TT": {},
	"TV": {}, "TW": {}, "TZ": {},
	"UA": {}, "UG": {}, "US": {}, "UY": {}, "UZ": {},
	"VA": {}, "VC": {}, "VN": {}, "VU": {},
	"WS": {},
	"ZA": {}, "ZM": {}, "ZW": {},
}

// IsSupportedRegion reports whether cc (normalized: trimmed, upper-cased ISO-3166-1
// alpha-2) is in ClaudeSupportedRegions. Invalid or empty codes are never supported.
func IsSupportedRegion(cc string) bool {
	n := normalizeCC(cc)
	if n == "" {
		return false
	}
	_, ok := ClaudeSupportedRegions[n]
	return ok
}
