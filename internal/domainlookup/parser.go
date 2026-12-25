package domainlookup

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/certimate-go/certimate/pkg/utils/domainname"
)

type Result struct {
	Domain           string    `json:"domain"`
	Registrar        string    `json:"registrar,omitempty"`
	RegisteredAt     string    `json:"registeredAt,omitempty"`
	ExpiresAt        string    `json:"expiresAt,omitempty"`
	RegisteredSource string    `json:"registeredSource,omitempty"`
	ExpiresSource    string    `json:"expiresSource,omitempty"`
	ExpiryKind       string    `json:"expiryKind,omitempty"`
	Source           string    `json:"source,omitempty"`
	QueriedAt        time.Time `json:"queriedAt"`
	Status           string    `json:"status"`
	Message          string    `json:"message,omitempty"`
}

// RegisteredDomain 忽略私有托管后缀，例如 a.github.io 的注册信息属于 github.io。
func RegisteredDomain(raw string) (string, error) {
	host, err := domainname.Normalize(raw)
	if err != nil {
		return "", err
	}
	parts := strings.Split(host, ".")
	for i := range parts {
		suffix, icann := publicsuffix.PublicSuffix(strings.Join(parts[i:], "."))
		if !icann {
			continue
		}
		count := len(strings.Split(suffix, "."))
		if len(parts) <= count {
			break
		}
		return strings.Join(parts[len(parts)-count-1:], "."), nil
	}
	return "", fmt.Errorf("该域名没有可查询的公共注册后缀")
}

type rdapResponse struct {
	ObjectClass string `json:"objectClassName"`
	Name        string `json:"ldhName"`
	Events      []struct {
		Action string `json:"eventAction"`
		Date   string `json:"eventDate"`
	} `json:"events"`
	Links []struct {
		Href string `json:"href"`
		Rel  string `json:"rel"`
		Type string `json:"type"`
	} `json:"links"`
	Entities []struct {
		Roles []string        `json:"roles"`
		Vcard json.RawMessage `json:"vcardArray"`
	} `json:"entities"`
}

func parseDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if index := strings.Index(raw, " ("); index >= 0 {
		raw = raw[:index]
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700", "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05 MST", "2006-01-02 15:04:05", "2006-01-02", "2006.01.02 15:04:05", "2006.01.02", "2006/01/02", "02-Jan-2006", "02-Jan-2006 15:04:05 MST", time.RFC1123, "Mon Jan 2 15:04:05 MST 2006"} {
		if date, err := time.Parse(layout, raw); err == nil && date.Year() >= 1980 && date.Year() < 2200 {
			return date.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func parseRDAP(body []byte, domain, source string) (Result, rdapResponse, error) {
	var response rdapResponse
	result := Result{Domain: domain, Source: "RDAP"}
	if err := json.Unmarshal(body, &response); err != nil {
		return result, response, err
	}
	name, err := domainname.Normalize(response.Name)
	if err != nil || name != domain || response.ObjectClass != "domain" {
		return result, response, fmt.Errorf("RDAP 返回的域名不匹配")
	}
	for _, event := range response.Events {
		date := parseDate(event.Date)
		if date == "" {
			continue
		}
		switch strings.ToLower(event.Action) {
		case "registration":
			if result.RegisteredAt == "" || date < result.RegisteredAt {
				result.RegisteredAt, result.RegisteredSource = date, source
			}
		case "expiration", "registrar expiration":
			kind := "registry"
			if event.Action == "registrar expiration" {
				kind = "registrar"
			}
			if result.ExpiresAt == "" || (kind == "registrar" && result.ExpiryKind != "registrar") || (kind == result.ExpiryKind && date > result.ExpiresAt) {
				result.ExpiresAt, result.ExpiresSource, result.ExpiryKind = date, source, kind
			}
		}
	}
	for _, entity := range response.Entities {
		registrar := false
		for _, role := range entity.Roles {
			if role == "registrar" {
				registrar = true
			}
		}
		if !registrar {
			continue
		}
		var vcard []json.RawMessage
		if json.Unmarshal(entity.Vcard, &vcard) != nil || len(vcard) < 2 {
			continue
		}
		var fields [][]json.RawMessage
		if json.Unmarshal(vcard[1], &fields) != nil {
			continue
		}
		for _, field := range fields {
			if len(field) < 4 {
				continue
			}
			var key, value string
			if json.Unmarshal(field[0], &key) == nil && key == "fn" && json.Unmarshal(field[3], &value) == nil {
				result.Registrar = strings.TrimSpace(value)
			}
		}
	}
	return result, response, nil
}

func parseWHOIS(body, domain, source string) (Result, string) {
	result := Result{Domain: domain, Source: "WHOIS"}
	referral := ""
	for _, line := range strings.Split(body, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		if (key == "domain name" || key == "domain") && value != "" {
			if name, err := domainname.Normalize(value); err != nil || name != domain {
				return Result{Domain: domain}, ""
			}
		}
		switch key {
		case "registrar", "sponsoring registrar":
			result.Registrar = value
		case "registrar whois server", "whois server":
			referral = value
		case "creation date", "created", "created on", "created date", "registration time", "registration date", "registered on", "registered", "domain registration date", "domain create date":
			if date := parseDate(value); date != "" && (result.RegisteredAt == "" || date < result.RegisteredAt) {
				result.RegisteredAt, result.RegisteredSource = date, source
			}
		case "registry expiry date", "registrar registration expiration date", "expiration date", "expiration time", "expiry date", "expires", "expires on", "paid-till", "renewal date", "domain expiration date":
			kind := "whois"
			if key == "registry expiry date" {
				kind = "registry"
			}
			if key == "registrar registration expiration date" {
				kind = "registrar"
			}
			if date := parseDate(value); date != "" && (result.ExpiresAt == "" || (kind == "registrar" && result.ExpiryKind != "registrar") || kind == result.ExpiryKind && date > result.ExpiresAt) {
				result.ExpiresAt, result.ExpiresSource, result.ExpiryKind = date, source, kind
			}
		}
	}
	return result, referral
}

var whoisHostPattern = regexp.MustCompile(`(?i)WHOIS Server:?\s+([a-z0-9][a-z0-9.-]*\.[a-z][a-z0-9.-]*)`)
