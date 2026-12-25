package assets

import (
	"context"
	"fmt"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/certimate-go/certimate/internal/domainlookup"
	"github.com/certimate-go/certimate/pkg/utils/domainname"
)

type RegistrationLookup interface {
	Lookup(context.Context, string) domainlookup.Result
}

func applyRegistration(record *core.Record, result domainlookup.Result) {
	registered, expires := record.GetString("registeredAt"), record.GetString("expiresAt")
	if result.RegisteredAt != "" {
		record.Set("registeredAt", result.RegisteredAt)
	}
	if result.ExpiresAt != "" {
		record.Set("expiresAt", result.ExpiresAt)
	}
	start, end := record.GetDateTime("registeredAt"), record.GetDateTime("expiresAt")
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		record.Set("registeredAt", registered)
		record.Set("expiresAt", expires)
		result.Status, result.Message = "failed", "查询日期与已有日期冲突，已保留原值，可切换手工维护进行核对"
	}
	record.Set("registrationInfo", result)
}

// API 新建及启用自动获取时查询；手工维护的日期由用户控制。
func registrationRequestHook(lookup RegistrationLookup) func(*core.RecordRequestEvent) error {
	return func(e *core.RecordRequestEvent) error {
		info, err := e.RequestInfo()
		if err != nil {
			return err
		}
		creating := e.Record.Original().Id == ""
		if creating {
			if _, supplied := info.Body["autoLookup"]; !supplied {
				e.Record.Set("autoLookup", true)
			}
		}
		host, err := domainname.Normalize(e.Record.GetString("domain"))
		if err != nil {
			return e.BadRequestError(err.Error(), nil)
		}
		e.Record.Set("domain", host)
		original := e.Record.Original()
		changed := !creating && host != original.GetString("domain")
		e.Record.Set("registrationInfo", original.Get("registrationInfo"))
		if changed {
			e.Record.Set("registrationInfo", nil)
			if e.Record.GetBool("autoLookup") {
				e.Record.Set("registeredAt", "")
				e.Record.Set("expiresAt", "")
			}
		}
		if e.Record.GetBool("autoLookup") {
			if creating || changed || !original.GetBool("autoLookup") {
				applyRegistration(e.Record, lookup.Lookup(e.Request.Context(), host))
			} else {
				// 避免编辑备注等字段时携带的旧表单覆盖后台刚同步的日期。
				e.Record.Set("registeredAt", original.Get("registeredAt"))
				e.Record.Set("expiresAt", original.Get("expiresAt"))
			}
		}
		return e.Next()
	}
}

// RefreshDomainRegistration 查询在事务外执行，写回时重新检查域名及手工维护开关。
func RefreshDomainRegistration(ctx context.Context, app core.App, id string, lookup RegistrationLookup) (*core.Record, error) {
	record, err := app.FindRecordById(CollectionNameDomains, id)
	if err != nil {
		return nil, err
	}
	if !record.GetBool("autoLookup") {
		return record, fmt.Errorf("该域名已设为手工维护，请先启用自动获取")
	}
	host := record.GetString("domain")
	result := lookup.Lookup(ctx, host)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	err = app.RunInTransaction(func(tx core.App) error {
		latest, err := tx.FindRecordById(CollectionNameDomains, id)
		if err != nil {
			return err
		}
		record = latest
		if latest.GetString("domain") != host || !latest.GetBool("autoLookup") {
			return nil
		}
		var previous domainlookup.Result
		_ = latest.UnmarshalJSONField("registrationInfo", &previous)
		if previous.QueriedAt.After(result.QueriedAt) {
			return nil
		}
		applyRegistration(latest, result)
		return tx.Save(latest)
	})
	return record, err
}

func SyncDomainRegistrations(ctx context.Context, app core.App, lookup RegistrationLookup, now time.Time) error {
	lastID := ""
	for {
		records, err := app.FindRecordsByFilter(CollectionNameDomains, "autoLookup = true && id > {:after}", "id", 100, 0, dbx.Params{"after": lastID})
		if err != nil {
			return err
		}
		for _, record := range records {
			if err := ctx.Err(); err != nil {
				return err
			}
			lastID = record.Id
			var previous domainlookup.Result
			_ = record.UnmarshalJSONField("registrationInfo", &previous)
			interval := 23 * time.Hour
			if previous.Status == "failed" {
				interval = 6 * time.Hour
			}
			if previous.Status == "partial" {
				interval = 12 * time.Hour
			}
			if now.Sub(previous.QueriedAt) < interval {
				continue
			}
			if _, err := RefreshDomainRegistration(ctx, app, record.Id, lookup); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				app.Logger().Warn("domain registration sync skipped", "id", record.Id, "error", err)
			}
		}
		if len(records) < 100 {
			return nil
		}
	}
}
