package assets

import (
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/certimate-go/certimate/pkg/utils/domainname"
)

const CollectionNameDomains = "domains"

func validateDomainHook(e *core.RecordEvent) error {
	host, err := domainname.Normalize(e.Record.GetString("domain"))
	if err != nil {
		return err
	}
	e.Record.Set("domain", host)
	registered, expires := e.Record.GetDateTime("registeredAt"), e.Record.GetDateTime("expiresAt")
	if !registered.IsZero() && !expires.IsZero() && expires.Before(registered) {
		return fmt.Errorf("到期时间不能早于注册时间")
	}
	return e.Next()
}

// DomainCertificate 只包含证书列表元数据，不返回证书内容或私钥。
type DomainCertificate struct {
	ID                string `db:"id" json:"id"`
	SubjectName       string `db:"subjectName" json:"subjectName"`
	SubjectAltNames   string `db:"subjectAltNames" json:"-"`
	IssuerOrg         string `db:"issuerOrg" json:"issuerOrg"`
	ValidityNotBefore string `db:"validityNotBefore" json:"validityNotBefore"`
	ValidityNotAfter  string `db:"validityNotAfter" json:"validityNotAfter"`
	IsRevoked         bool   `db:"isRevoked" json:"isRevoked"`
	Status            string `json:"status"`
}

func certificateNames(cert DomainCertificate) []string {
	if strings.TrimSpace(cert.SubjectAltNames) != "" {
		return strings.Split(cert.SubjectAltNames, ";")
	}
	return []string{cert.SubjectName}
}

func matchesCertificate(host string, cert DomainCertificate) bool {
	for _, name := range certificateNames(cert) {
		name = strings.TrimSpace(name)
		wildcard := strings.HasPrefix(name, "*.")
		if wildcard {
			name = strings.TrimPrefix(name, "*.")
		}
		normalized, err := domainname.Normalize(name)
		if err != nil {
			continue
		}
		if !wildcard && normalized == host {
			return true
		}
		if wildcard && strings.Contains(host, ".") && strings.SplitN(host, ".", 2)[1] == normalized {
			return true
		}
	}
	return false
}

func certificateStatus(cert DomainCertificate, now time.Time) (string, int) {
	if cert.IsRevoked {
		return "revoked", 0
	}
	expires := parseCertificateDate(cert.ValidityNotAfter)
	starts := parseCertificateDate(cert.ValidityNotBefore)
	if expires.IsZero() || starts.IsZero() {
		return "unknown", 0
	}
	if !expires.After(now) {
		return "expired", 1
	}
	if starts.After(now) {
		return "pending", 2
	}
	return "valid", 3
}

func parseCertificateDate(raw string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05.999999999Z07:00", time.RFC3339Nano} {
		if date, err := time.Parse(layout, raw); err == nil {
			return date
		}
	}
	return time.Time{}
}

// DomainCertificates 为当前页域名批量查询候选证书，续签和删除会在下次查询时体现。
func DomainCertificates(app core.App, records []*core.Record, now time.Time) (map[string]*DomainCertificate, error) {
	result := make(map[string]*DomainCertificate, len(records))
	candidates := map[string]bool{}
	for _, record := range records {
		host := record.GetString("domain")
		result[record.Id] = nil
		candidates[host] = true
		if parts := strings.SplitN(host, ".", 2); len(parts) == 2 {
			candidates["*."+parts[1]] = true
		}
	}
	if len(candidates) == 0 {
		return result, nil
	}
	conditions := []dbx.Expression{}
	for name := range candidates {
		sanKey, nameKey := fmt.Sprintf("san%d", len(conditions)), fmt.Sprintf("name%d", len(conditions))
		expression := fmt.Sprintf(`(instr(';' || lower(subjectAltNames) || ';', {:%s}) > 0 OR (subjectAltNames = '' AND lower(subjectName) = {:%s}))`, sanKey, nameKey)
		conditions = append(conditions, dbx.NewExp(expression, dbx.Params{sanKey: ";" + name + ";", nameKey: name}))
	}
	certs := []DomainCertificate{}
	err := app.DB().Select("id", "subjectName", "subjectAltNames", "issuerOrg", "validityNotBefore", "validityNotAfter", "isRevoked").From("certificate").
		Where(dbx.And(dbx.NewExp("(deleted = '' OR deleted IS NULL)"), dbx.Or(conditions...))).OrderBy("validityNotAfter DESC", "id").All(&certs)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		bestRank := -1
		for _, cert := range certs {
			if !matchesCertificate(record.GetString("domain"), cert) {
				continue
			}
			status, rank := certificateStatus(cert, now)
			if rank > bestRank {
				selected := cert
				selected.Status = status
				result[record.Id], bestRank = &selected, rank
			}
		}
	}
	return result, nil
}
