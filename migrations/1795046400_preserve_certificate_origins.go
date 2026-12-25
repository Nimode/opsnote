package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		if _, err := app.DB().NewQuery(`CREATE TABLE _opsnote_certificate_origins (
			certificate_id TEXT PRIMARY KEY NOT NULL,
			workflow_id TEXT NOT NULL,
			node_id TEXT NOT NULL
		)`).Execute(); err != nil {
			return err
		}
		// 证书清理和手动删除共用同一事务内的签发来源记录。
		_, err := app.DB().NewQuery(`CREATE TRIGGER _opsnote_save_certificate_origin
			AFTER DELETE ON certificate
			WHEN OLD.workflowRef <> '' AND OLD.workflowNodeId <> ''
			BEGIN
				INSERT OR REPLACE INTO _opsnote_certificate_origins (certificate_id, workflow_id, node_id)
				VALUES (OLD.id, OLD.workflowRef, OLD.workflowNodeId);
			END`).Execute()
		return err
	}, func(app core.App) error {
		if _, err := app.DB().NewQuery("DROP TRIGGER IF EXISTS _opsnote_save_certificate_origin").Execute(); err != nil {
			return err
		}
		_, err := app.DB().NewQuery("DROP TABLE IF EXISTS _opsnote_certificate_origins").Execute()
		return err
	})
}
