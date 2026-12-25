package redact

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

const Mask = "[REDACTED]"

var pem = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
var bearer = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]+`)
var urls = regexp.MustCompile(`https?://[^\s"<>]+`)

func Text(s string) string {
	s = pem.ReplaceAllString(s, Mask)
	s = bearer.ReplaceAllString(s, "Bearer "+Mask)
	return urls.ReplaceAllStringFunc(s, func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil {
			return raw
		}
		if u.User != nil {
			u.User = url.User(Mask)
		}
		if u.RawQuery != "" {
			u.RawQuery = "redacted=true"
		}
		u.Fragment = ""
		return u.String()
	})
}
func Sensitive(key string) bool {
	k := strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "").Replace(key))
	for _, part := range []string{"password", "passphrase", "privatekey", "keycontent", "secret", "token", "authorization", "credential", "apikey", "hmac", "config"} {
		if strings.Contains(k, part) {
			return true
		}
	}
	return k == "key"
}
func Value(value any) any {
	if e, ok := value.(error); ok {
		return Text(e.Error())
	}
	b, err := json.Marshal(value)
	if err != nil {
		return Mask
	}
	var decoded any
	if json.Unmarshal(b, &decoded) != nil {
		return Mask
	}
	return clean(decoded)
}
func clean(v any) any {
	switch x := v.(type) {
	case string:
		return Text(x)
	case map[string]any:
		for k, v := range x {
			if Sensitive(k) {
				x[k] = Mask
			} else {
				x[k] = clean(v)
			}
		}
		return x
	case []any:
		for i := range x {
			x[i] = clean(x[i])
		}
		return x
	default:
		return x
	}
}
