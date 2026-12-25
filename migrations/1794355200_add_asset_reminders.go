package migrations

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		collection := core.NewBaseCollection("asset_reminders")
		collection.Fields.Add(
			&core.TextField{Name: "assetCollection", Required: true},
			&core.TextField{Name: "assetId", Required: true},
			&core.TextField{Name: "channelId", Required: true},
			&core.DateField{Name: "expiresAt", Required: true},
			&core.DateField{Name: "sentAt", Required: true},
		)
		return app.Save(collection)
	}, func(app core.App) error { return errors.ErrUnsupported })
}
