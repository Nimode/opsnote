package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		_, err := app.DB().NewQuery(`
			CREATE TABLE _opsnote_workflow_issuance (
				workflow_id TEXT NOT NULL,
				node_id TEXT NOT NULL,
				output_id TEXT NOT NULL,
				run_id TEXT NOT NULL,
				certificate_id TEXT NOT NULL,
				sealed_config TEXT NOT NULL,
				created TEXT NOT NULL,
				PRIMARY KEY (workflow_id, node_id)
			);
			CREATE TRIGGER _opsnote_retain_workflow_issuance AFTER DELETE ON workflow_output
			WHEN OLD.succeeded AND OLD.workflowRef <> '' AND OLD.nodeId <> ''
				AND json_extract(OLD.nodeConfig, '$._sealed') GLOB 'sealed:v1:*'
			BEGIN
				INSERT INTO _opsnote_workflow_issuance
					(workflow_id, node_id, output_id, run_id, certificate_id, sealed_config, created)
				SELECT OLD.workflowRef, OLD.nodeId, OLD.id, OLD.runRef, certificate.id,
					json_extract(OLD.nodeConfig, '$._sealed'), OLD.created
				FROM json_each(OLD.outputs) AS output
				JOIN certificate ON certificate.id = substr(OLD.outputs -> output.fullkey ->> '$.value', 13)
				WHERE OLD.outputs -> output.fullkey ->> '$.name' = 'certificate'
					AND OLD.outputs -> output.fullkey ->> '$.type' = 'ref'
					AND substr(OLD.outputs -> output.fullkey ->> '$.value', 1, 12) = 'certificate#'
					AND certificate.source = 'request'
					AND certificate.workflowRef = OLD.workflowRef AND certificate.workflowNodeId = OLD.nodeId
				ON CONFLICT (workflow_id, node_id) DO UPDATE SET
					output_id = excluded.output_id, run_id = excluded.run_id,
					certificate_id = excluded.certificate_id, sealed_config = excluded.sealed_config,
					created = excluded.created
				WHERE (excluded.created, excluded.output_id) > (_opsnote_workflow_issuance.created, _opsnote_workflow_issuance.output_id);
			END;
			CREATE TRIGGER _opsnote_remove_workflow_issuance AFTER DELETE ON workflow
			BEGIN
				DELETE FROM _opsnote_workflow_issuance WHERE workflow_id = OLD.id;
			END;
		`).Execute()
		return err
	}, func(app core.App) error {
		_, err := app.DB().NewQuery(`
			DROP TRIGGER IF EXISTS _opsnote_remove_workflow_issuance;
			DROP TRIGGER IF EXISTS _opsnote_retain_workflow_issuance;
			DROP TABLE IF EXISTS _opsnote_workflow_issuance;
		`).Execute()
		return err
	})
}
