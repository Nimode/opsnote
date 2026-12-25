package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/domain"
	secretstore "github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

type StatisticsRepository struct{}

func NewStatisticsRepository() *StatisticsRepository { return &StatisticsRepository{} }
func (r *StatisticsRepository) Get(ctx context.Context) (*domain.Statistics, error) {
	return dashboardStatistics(ctx, app.GetApp(), time.Now())
}

func dashboardStatistics(ctx context.Context, pb core.App, now time.Time) (*domain.Statistics, error) {
	s := &domain.Statistics{ExpiryItems: []domain.DashboardExpiry{}, RecentRuns: []domain.DashboardRun{}, FailedRuns: []domain.DashboardRun{}, UpdatedAt: now.UTC().Format(time.RFC3339)}
	content := domain.SettingsContent{}
	record, err := pb.FindFirstRecordByData("settings", "name", domain.SettingsNamePersistence)
	if err == nil {
		if err = secretstore.DecodeJSON(pb, record, "content", &content); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	settings := content.AsPersistence()
	s.AssetsWarningDays = settings.AssetsWarningDaysBeforeExpire
	s.CertificatesWarningDays = settings.CertificatesWarningDaysBeforeExpire
	params := dbx.Params{"now": now.UTC().Format(time.RFC3339), "assetUntil": now.Add(time.Duration(s.AssetsWarningDays) * 24 * time.Hour).UTC().Format(time.RFC3339), "certUntil": now.Add(time.Duration(s.CertificatesWarningDays) * 24 * time.Hour).UTC().Format(time.RFC3339), "since": now.Add(-24 * time.Hour).UTC().Format(time.RFC3339)}
	// COUNT 条件只统计有效日期，空日期独立展示，避免把未登记资产当作已过期。
	for _, asset := range []struct {
		table, field                  string
		total, expired, soon, unknown *int
	}{{"domains", "expiresAt", &s.DomainTotal, &s.DomainExpired, &s.DomainExpiringSoon, &s.DomainUnknown}, {"servers", "expireAt", &s.ServerTotal, &s.ServerExpired, &s.ServerExpiringSoon, &s.ServerUnknown}} {
		var row struct {
			Total   int `db:"total"`
			Expired int `db:"expired"`
			Soon    int `db:"soon"`
			Unknown int `db:"unknown"`
		}
		query := fmt.Sprintf(`SELECT COUNT(*) total, COUNT(CASE WHEN datetime(%[1]s)<=datetime({:now}) THEN 1 END) expired, COUNT(CASE WHEN datetime(%[1]s)>datetime({:now}) AND datetime(%[1]s)<=datetime({:assetUntil}) THEN 1 END) soon, COUNT(CASE WHEN datetime(%[1]s) IS NULL THEN 1 END) unknown FROM %[2]s`, asset.field, asset.table)
		if err := pb.DB().NewQuery(query).Bind(params).WithContext(ctx).One(&row); err != nil {
			return nil, err
		}
		*asset.total = row.Total
		*asset.expired = row.Expired
		*asset.soon = row.Soon
		*asset.unknown = row.Unknown
	}
	var cert struct {
		Total   int `db:"total"`
		Expired int `db:"expired"`
		Soon    int `db:"soon"`
	}
	if err := pb.DB().NewQuery(`SELECT COUNT(*) total, COUNT(CASE WHEN datetime(validityNotAfter)<=datetime({:now}) THEN 1 END) expired, COUNT(CASE WHEN datetime(validityNotAfter)>datetime({:now}) AND datetime(validityNotAfter)<=datetime({:certUntil}) AND isRevoked=0 THEN 1 END) soon FROM certificate WHERE deleted='' OR deleted IS NULL`).Bind(params).WithContext(ctx).One(&cert); err != nil {
		return nil, err
	}
	s.CertificateTotal = cert.Total
	s.CertificateExpired = cert.Expired
	s.CertificateExpiringSoon = cert.Soon
	var workflows struct {
		Total     int `db:"total"`
		Enabled   int `db:"enabled"`
		Scheduled int `db:"scheduled"`
	}
	if err := pb.DB().NewQuery(`SELECT COUNT(*) total, COUNT(CASE WHEN enabled=1 THEN 1 END) enabled, COUNT(CASE WHEN enabled=1 AND hasContent=1 AND trigger='scheduled' THEN 1 END) scheduled FROM workflow`).WithContext(ctx).One(&workflows); err != nil {
		return nil, err
	}
	s.WorkflowTotal = workflows.Total
	s.WorkflowEnabled = workflows.Enabled
	s.WorkflowDisabled = workflows.Total - workflows.Enabled
	s.WorkflowScheduled = workflows.Scheduled
	var runs struct {
		Total     int `db:"total"`
		Succeeded int `db:"succeeded"`
		Failed    int `db:"failed"`
		Canceled  int `db:"canceled"`
		Running   int `db:"running"`
		Pending   int `db:"pending"`
	}
	if err := pb.DB().NewQuery(`SELECT COUNT(CASE WHEN datetime(startedAt)>=datetime({:since}) THEN 1 END) total, COUNT(CASE WHEN datetime(startedAt)>=datetime({:since}) AND status='succeeded' THEN 1 END) succeeded, COUNT(CASE WHEN datetime(startedAt)>=datetime({:since}) AND status='failed' THEN 1 END) failed, COUNT(CASE WHEN datetime(startedAt)>=datetime({:since}) AND status='canceled' THEN 1 END) canceled, COUNT(CASE WHEN status='processing' THEN 1 END) running, COUNT(CASE WHEN status='pending' THEN 1 END) pending FROM workflow_run`).Bind(params).WithContext(ctx).One(&runs); err != nil {
		return nil, err
	}
	s.Runs24h = runs.Total
	s.Succeeded24h = runs.Succeeded
	s.Failed24h = runs.Failed
	s.Canceled24h = runs.Canceled
	s.Running = runs.Running
	s.Pending = runs.Pending
	if err := pb.DB().NewQuery(`SELECT id,kind,name,expiresAt FROM (
 SELECT id,'domain' kind,domain name,expiresAt FROM domains WHERE datetime(expiresAt)<=datetime({:assetUntil})
 UNION ALL SELECT id,'server' kind,name,expireAt expiresAt FROM servers WHERE datetime(expireAt)<=datetime({:assetUntil})
 UNION ALL SELECT id,'certificate' kind,subjectName name,validityNotAfter expiresAt FROM certificate WHERE (deleted='' OR deleted IS NULL) AND (datetime(validityNotAfter)<=datetime({:now}) OR (isRevoked=0 AND datetime(validityNotAfter)<=datetime({:certUntil})))
 ) ORDER BY datetime(expiresAt),kind,id LIMIT 6`).Bind(params).WithContext(ctx).All(&s.ExpiryItems); err != nil {
		return nil, err
	}
	base := `SELECT r.id,r.workflowRef workflowId,COALESCE(w.name,'已删除工作流') name,r.status,r.startedAt,r.endedAt FROM workflow_run r LEFT JOIN workflow w ON w.id=r.workflowRef `
	if err := pb.DB().NewQuery(base + `ORDER BY r.startedAt DESC,r.id DESC LIMIT 8`).WithContext(ctx).All(&s.RecentRuns); err != nil {
		return nil, err
	}
	if err := pb.DB().NewQuery(base + `WHERE r.status='failed' AND datetime(r.startedAt)>=datetime({:since}) ORDER BY r.startedAt DESC,r.id DESC LIMIT 5`).Bind(params).WithContext(ctx).All(&s.FailedRuns); err != nil {
		return nil, err
	}
	return s, nil
}
