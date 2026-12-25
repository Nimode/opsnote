package migrations

import (
	"errors"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// 移除 websites.domain 字段。
//
// 域名可以从 url 实时解析得到，单独存一份会产生不一致
// （改了 url 忘了改 domain）。保留 url 作为唯一事实来源。
func init() {
	m.Register(func(app core.App) error {
		collection, err := app.FindCollectionByNameOrId("websites")
		if err != nil {
			return err
		}

		collection.Fields.RemoveByName("domain")

		indexes := make([]string, 0, len(collection.Indexes))
		for _, idx := range collection.Indexes {
			if strings.Contains(idx, "idx_websites_domain") {
				continue
			}
			indexes = append(indexes, idx)
		}
		collection.Indexes = indexes

		return app.Save(collection)
	}, func(app core.App) error {
		return errors.ErrUnsupported
	})
}
