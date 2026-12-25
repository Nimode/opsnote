package assets

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/notify"
	secretstore "github.com/certimate-go/certimate/internal/security"
)

type ReminderSender func(context.Context, *notify.SendNotificationRequest) error

// SendExpiryReminders 汇总资产到期信息；按资产、到期时间和通知渠道记录发送间隔。
func SendExpiryReminders(ctx context.Context, app core.App, config domain.SettingsContentForPersistence, send ReminderSender, now time.Time) error {
	if config.AssetsNotificationAccessId == "" {
		return nil
	}
	channel, err := app.FindRecordById(domain.CollectionNameAccess, config.AssetsNotificationAccessId)
	if err != nil {
		return err
	}
	if channel.GetString("reserve") != "notif" || !channel.GetDateTime("deleted").Time().IsZero() {
		return fmt.Errorf("asset reminder channel is unavailable")
	}
	credentials := map[string]any{}
	if err := secretstore.DecodeJSON(app, channel, "config", &credentials); err != nil {
		return err
	}
	days, repeat := config.AssetsWarningDaysBeforeExpire, config.AssetsReminderRepeatDays
	if days <= 0 {
		days = 30
	}
	if repeat <= 0 {
		repeat = 7
	}
	receipts, err := app.FindCollectionByNameOrId("asset_reminders")
	if err != nil {
		return err
	}
	type pendingReminder struct {
		receipt *core.Record
		line    string
	}
	pending := []pendingReminder{}
	pendingBytes := 0
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		lines := make([]string, 0, len(pending))
		for _, item := range pending {
			lines = append(lines, item.line)
		}
		if err := send(ctx, &notify.SendNotificationRequest{
			Provider:               domain.NotificationProviderType(channel.GetString("provider")),
			ProviderAccessConfig:   credentials,
			ProviderExtendedConfig: map[string]any{},
			Subject:                "[OpsNote] 资产到期提醒",
			Message:                strings.Join(lines, "\n"),
		}); err != nil {
			return err
		}
		if err := app.RunInTransaction(func(tx core.App) error {
			for _, item := range pending {
				if err := tx.Save(item.receipt); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		pending = pending[:0]
		pendingBytes = 0
		return nil
	}
	for _, source := range []struct{ collection, field, label, nameField string }{
		{CollectionNameServers, "expireAt", "服务器", "name"},
		{CollectionNameDomains, "expiresAt", "域名", "domain"},
	} {
		for offset := 0; ; offset += 500 {
			records, err := app.FindRecordsByFilter(source.collection,
				source.field+" != '' && "+source.field+" <= {:until}", source.field+",id", 500, offset,
				dbx.Params{"until": now.AddDate(0, 0, days).UTC().Format("2006-01-02 15:04:05.000Z")})
			if err != nil {
				return err
			}
			for _, record := range records {
				if err := ctx.Err(); err != nil {
					return err
				}
				expires := record.GetDateTime(source.field)
				id := fmt.Sprintf("%x", sha256.Sum256([]byte(source.collection+"/"+record.Id+"/"+channel.Id)))[:15]
				receipt, err := app.FindRecordById(receipts, id)
				if err != nil {
					if !errors.Is(err, sql.ErrNoRows) {
						return err
					}
					receipt = core.NewRecord(receipts)
					receipt.Id = id
				} else if receipt.GetDateTime("expiresAt").Equal(expires) && now.Sub(receipt.GetDateTime("sentAt").Time()) < time.Duration(repeat)*24*time.Hour {
					continue
				}
				receipt.Set("assetCollection", source.collection)
				receipt.Set("assetId", record.Id)
				receipt.Set("channelId", channel.Id)
				receipt.Set("expiresAt", expires)
				receipt.Set("sentAt", now)
				status := "到期"
				if expires.Time().Before(now) {
					status = "已过期"
				}
				line := fmt.Sprintf("[%s] %s：%s %s", source.label, record.GetString(source.nameField), expires.Time().Local().Format("2006-01-02"), status)
				// 限制汇总消息的字节数，避免中文名称较长时超过通知渠道的长度限制。
				if len(pending) > 0 && pendingBytes+len(line)+1 > 1500 {
					if err := flush(); err != nil {
						return err
					}
				}
				pending = append(pending, pendingReminder{receipt, line})
				pendingBytes += len(line) + 1
				if len(pending) >= 100 {
					if err := flush(); err != nil {
						return err
					}
				}
			}
			if len(records) < 500 {
				break
			}
		}
	}
	return flush()
}
