package migrations

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("domains")
		if err != nil {
			return err
		}
		collection.Fields.Add(&core.BoolField{Name: "autoLookup"}, &core.JSONField{Name: "registrationInfo", MaxSize: 16384})
		if err := app.Save(collection); err != nil {
			return err
		}
		_, err = app.DB().NewQuery("UPDATE domains SET autoLookup = TRUE").Execute()
		return err
	}, func(core.App) error { return errors.ErrUnsupported })
}
