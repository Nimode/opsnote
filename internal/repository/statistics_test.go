package repository

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/certimate-go/certimate/internal/domain"
	secretstore "github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/pocketbase/core"
)

func TestDashboardStatisticsScopeAndEncryptedThreshold(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	save := func(table string, fields map[string]any) *core.Record {
		t.Helper()
		c, err := pb.FindCollectionByNameOrId(table)
		if err != nil {
			t.Fatal(err)
		}
		r := core.NewRecord(c)
		for k, v := range fields {
			r.Set(k, v)
		}
		if err := pb.Save(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	// 空库应显示空列表，提醒天数使用业务默认值。
	empty, err := dashboardStatistics(context.Background(), pb, now)
	if err != nil {
		t.Fatal(err)
	}
	if empty.DomainTotal != 0 || empty.ExpiryItems == nil || empty.RecentRuns == nil || empty.CertificatesWarningDays != 21 {
		t.Fatalf("unexpected empty dashboard: %+v", empty)
	}
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(t.TempDir(), "master.key"))
	secretstore.Bind(pb)
	save("settings", map[string]any{"name": "persistence", "content": map[string]any{"assetsWarningDaysBeforeExpire": 10, "certificatesWarningDaysBeforeExpire": 7}})
	save("domains", map[string]any{"domain": "expired.example.test", "expiresAt": now.Add(-time.Hour)})
	save("domains", map[string]any{"domain": "soon.example.test", "expiresAt": now.Add(9 * 24 * time.Hour)})
	save("domains", map[string]any{"domain": "later.example.test", "expiresAt": now.Add(11 * 24 * time.Hour)})
	save("domains", map[string]any{"domain": "unknown.example.test"})
	save("servers", map[string]any{"name": "Server", "host": "192.0.2.1", "expireAt": now.Add(2 * 24 * time.Hour)})
	var importedID string
	for _, fixture := range []struct {
		source           string
		days             int
		deleted, revoked bool
	}{{"request", 3, false, false}, {"request", 8, false, false}, {"request", -1, false, false}, {"upload", 1, false, false}, {"upload", 2, true, false}, {"request", 2, false, true}} {
		fields := map[string]any{"source": fixture.source, "certificate": "fixture-public-certificate", "privateKey": "fixture-private-key", "subjectName": "test.example.test", "validityNotAfter": now.Add(time.Duration(fixture.days) * 24 * time.Hour), "isRevoked": fixture.revoked}
		if fixture.deleted {
			fields["deleted"] = now
		}
		cert := save("certificate", fields)
		if fixture.source == "upload" && !fixture.deleted {
			importedID = cert.Id
		}
	}
	w := save("workflow", map[string]any{"name": "Runs fixture"})
	for _, run := range []struct {
		status string
		hours  int
	}{{"succeeded", -1}, {"failed", -2}, {"canceled", -3}, {"failed", -25}, {"processing", -30}, {"pending", -31}} {
		save("workflow_run", map[string]any{"workflowRef": w.Id, "status": run.status, "startedAt": now.Add(time.Duration(run.hours) * time.Hour)})
	}
	s, err := dashboardStatistics(context.Background(), pb, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.DomainTotal != 4 || s.DomainExpired != 1 || s.DomainExpiringSoon != 1 || s.DomainUnknown != 1 || s.ServerTotal != 1 || s.ServerExpiringSoon != 1 {
		t.Fatalf("asset statistics: %+v", s)
	}
	if s.CertificateTotal != 5 || s.CertificateExpired != 1 || s.CertificateExpiringSoon != 2 || s.CertificatesWarningDays != 7 || s.AssetsWarningDays != 10 {
		t.Fatalf("certificate statistics: %+v", s)
	}
	if s.Runs24h != 3 || s.Succeeded24h != 1 || s.Failed24h != 1 || s.Canceled24h != 1 || s.Running != 1 || s.Pending != 1 || len(s.FailedRuns) != 1 || len(s.RecentRuns) != 6 {
		t.Fatalf("run statistics: %+v", s)
	}
	hasImportedCertificate := slices.ContainsFunc(s.ExpiryItems, func(item domain.DashboardExpiry) bool {
		return item.Kind == "certificate" && item.ID == importedID
	})
	if len(s.ExpiryItems) != 6 || !hasImportedCertificate {
		t.Fatalf("expected six expiry records including the imported certificate, got %+v", s.ExpiryItems)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := dashboardStatistics(ctx, pb, now); err == nil {
		t.Fatal("canceled query accepted")
	}
}
