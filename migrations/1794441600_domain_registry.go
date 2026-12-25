package migrations

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"

	"github.com/certimate-go/certimate/pkg/utils/domainname"
)

func init() {
	m.Register(migrateDomainRegistry, func(core.App) error { return errors.ErrUnsupported })
}

// 域名与历史网址独立存储；历史记录保留，多个网址的同一域名合并登记。
func migrateDomainRegistry(app core.App) error {
	servers, err := app.FindCollectionByNameOrId("servers")
	if err != nil {
		return err
	}
	collection := core.NewBaseCollection("domains")
	collection.Fields.Add(
		&core.TextField{Name: "domain", Required: true, Max: 253, Presentable: true},
		&core.RelationField{Name: "serverRef", CollectionId: servers.Id, MaxSelect: 1},
		&core.DateField{Name: "registeredAt"},
		&core.DateField{Name: "expiresAt"},
		&core.JSONField{Name: "tags", MaxSize: 2000000},
		&core.TextField{Name: "remark"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	collection.AddIndex("idx_domains_domain", true, "domain", "")
	collection.AddIndex("idx_domains_server", false, "serverRef", "")
	collection.AddIndex("idx_domains_expires", false, "expiresAt", "")
	if err := app.Save(collection); err != nil {
		return err
	}
	byDomain := map[string]*core.Record{}
	for offset := 0; ; offset += 500 {
		records, err := app.FindRecordsByFilter("websites", "", "created,id", 500, offset)
		if err != nil {
			return err
		}
		for _, old := range records {
			host, err := domainname.Normalize(old.GetString("url"))
			if err != nil {
				continue
			}
			record := byDomain[host]
			if record == nil {
				record = core.NewRecord(collection)
				record.Set("domain", host)
				byDomain[host] = record
			}
			for _, field := range []string{"serverRef", "remark"} {
				if record.GetString(field) == "" {
					record.Set(field, old.GetString(field))
				}
			}
			if record.GetDateTime("expiresAt").IsZero() {
				record.Set("expiresAt", old.Get("domainExpireAt"))
			}
			if len(record.GetStringSlice("tags")) == 0 {
				record.Set("tags", old.Get("tags"))
			}
			if err := app.Save(record); err != nil {
				return err
			}
		}
		if len(records) < 500 {
			break
		}
	}
	return nil
}
