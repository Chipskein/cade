package privacy

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const (
	querySeparator     = "?"
	parameterSeparator = "&"
)

// queryInProse is a query inside running text, up to the next space or
// fragment. The second form is the rest of a query that a space split
// ("cb?x=1 &token=..."); it stops before a "?", so "R&D?token=..." is read
// by the first.
var queryInProse = regexp.MustCompile(`\?[^\s#]*|&[^\s#?=]*=[^\s#]*`)

// MetadataValue masks one metadata value. An address goes through URL; any
// other text loses the secret parameters of the addresses it mentions and is
// otherwise kept as written: read whole as an address, "Bom dia? tudo certo"
// would come back as "Bom%20dia? tudo certo".
//
//	privacy.MetadataValue("Quem viu? example.com/cb?token=abc") // "Quem viu? example.com/cb"
func MetadataValue(value string) string {
	if isAddress(value) {
		return Text(URL(value))
	}
	return Text(queryInProse.ReplaceAllStringFunc(value, withoutSecretParameters))
}

func isAddress(value string) bool {
	if strings.ContainsFunc(value, unicode.IsSpace) {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme != "" && parsed.Host != ""
}

// withoutSecretParameters drops the secret parameters of query, which starts
// with its separator, and returns it untouched when there are none.
func withoutSecretParameters(query string) string {
	separator, parameters := query[:1], strings.Split(query[1:], parameterSeparator)
	var retained []string
	for _, parameter := range parameters {
		if !assignsSecret(parameter) {
			retained = append(retained, parameter)
		}
	}
	if len(retained) == len(parameters) {
		return query
	}
	if len(retained) == 0 {
		return ""
	}
	return separator + strings.Join(retained, parameterSeparator)
}

// assignsSecret wants a "=": in prose, "?code" is a word, not a credential.
func assignsSecret(parameter string) bool {
	key, _, assigned := strings.Cut(strings.TrimLeft(parameter, querySeparator), "=")
	if !assigned {
		return false
	}
	if decoded, err := url.QueryUnescape(key); err == nil {
		key = decoded
	}
	return secretParameter(strings.ToLower(key))
}
