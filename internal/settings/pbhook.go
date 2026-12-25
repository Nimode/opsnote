package settings

import (
	"context"
	secretstore "github.com/certimate-go/certimate/internal/security"

	"github.com/pocketbase/pocketbase/core"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/domain"
)

func bindSettingsBackupValidation(pb core.App) {
	pb.OnSettingsUpdateRequest().BindFunc(func(e *core.SettingsUpdateRequestEvent) error {
		if cronExpr := e.NewSettings.Backups.Cron; cronExpr != "" {
			if err := app.ValidateCronExpression(cronExpr); err != nil {
				return e.BadRequestError("自动备份计划"+err.Error(), nil)
			}
		}
		return e.Next()
	})
}

func registerSettingsRecordEvents() {
	pb := app.GetApp()
	bindSettingsBackupValidation(pb)
	pb.OnRecordCreateRequest(domain.CollectionNameSettings).BindFunc(func(e *core.RecordRequestEvent) error {
		if err := e.Next(); err != nil {
			return err
		}

		if err := onSettingsRecordCreateOrUpdate(e.Request.Context(), e.App, e.Record); err != nil {
			app.GetLogger().Error(err.Error())
			return err
		}

		return nil
	})
	pb.OnRecordUpdateRequest(domain.CollectionNameSettings).BindFunc(func(e *core.RecordRequestEvent) error {
		if err := e.Next(); err != nil {
			return err
		}

		if err := onSettingsRecordCreateOrUpdate(e.Request.Context(), e.App, e.Record); err != nil {
			app.GetLogger().Error(err.Error())
			return err
		}

		return nil
	})
	pb.OnRecordDeleteRequest(domain.CollectionNameSettings).BindFunc(func(e *core.RecordRequestEvent) error {
		if err := e.Next(); err != nil {
			return err
		}

		if err := onSettingsRecordDelete(e.Request.Context(), e.App, e.Record); err != nil {
			app.GetLogger().Error(err.Error())
			return err
		}

		return nil
	})
}

func onSettingsRecordCreateOrUpdate(_ context.Context, pb core.App, record *core.Record) error {
	sn := record.GetString("name")
	if sn != "" {
		content := make(domain.SettingsContent)
		if err := secretstore.DecodeJSON(pb, record, "content", &content); err != nil {
			return err
		}

		pb.Store().Set(buildPbStoreKey(sn), content)
	}

	return nil
}

func onSettingsRecordDelete(_ context.Context, pb core.App, record *core.Record) error {
	sn := record.GetString("name")
	if sn != "" {
		pb.Store().Remove(buildPbStoreKey(sn))
	}

	return nil
}
