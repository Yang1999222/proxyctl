package importx

import (
	"net/url"
	"strings"
)

type uriQuery map[string]string

func parseURIQuery(q string) uriQuery {
	out := uriQuery{}
	q = strings.TrimPrefix(strings.TrimSpace(q), "?")
	if q == "" {
		return out
	}
	for _, part := range strings.Split(q, "&") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if dec, err := url.PathUnescape(v); err == nil {
			v = dec
		}
		out[strings.ToLower(strings.TrimSpace(k))] = v
	}
	return out
}

func (q uriQuery) Get(key string) string {
	if q == nil {
		return ""
	}
	return q[strings.ToLower(key)]
}

func queryStringFromRawURI(raw string) string {
	i := strings.Index(raw, "?")
	if i < 0 {
		return ""
	}
	q := raw[i:]
	if j := strings.IndexAny(q, "#"); j >= 0 {
		q = q[:j]
	}
	return q
}
