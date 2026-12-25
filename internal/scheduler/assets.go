package scheduler

import (
	"context"
	"sync"
	"time"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/assets"
	"github.com/certimate-go/certimate/internal/domainlookup"
	"github.com/certimate-go/certimate/internal/notify"
	"github.com/certimate-go/certimate/internal/settings"
)

func initAssetScheduler() {
	var lookupRunning sync.Mutex
	app.GetScheduler().MustAdd("domainRegistrationSync", "15 * * * *", func() {
		if !lookupRunning.TryLock() {
			return
		}
		defer lookupRunning.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := assets.SyncDomainRegistrations(ctx, app.GetApp(), domainlookup.DefaultClient, time.Now()); err != nil {
			app.GetLogger().Error("domain registration sync failed", "error", err)
		}
	})
	var running sync.Mutex
	app.GetScheduler().MustAdd("assetExpiryReminders", "0 9 * * *", func() {
		if !running.TryLock() {
			return
		}
		defer running.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		client := notify.NewClient(notify.WithLogger(app.GetLogger()))
		err := assets.SendExpiryReminders(ctx, app.GetApp(), settings.GetGlobalSettingsForPersistence(), func(ctx context.Context, request *notify.SendNotificationRequest) error {
			_, err := client.SendNotification(ctx, request)
			return err
		}, time.Now())
		if err != nil {
			app.GetLogger().Error("asset expiry reminders failed", "error", err)
		}
	})
}
