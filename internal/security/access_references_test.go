package security

import (
	"github.com/pocketbase/pocketbase/core"
	"path/filepath"
	"testing"
	"time"
)

func TestReferencedAccessCannotBeDeleted(t *testing.T) {
	pb, _ := attemptTestApp(t)
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(t.TempDir(), "master.key"))
	Bind(pb)
	ac, _ := pb.FindCollectionByNameOrId("access")
	access := core.NewRecord(ac)
	access.Set("name", "Referenced fixture")
	access.Set("provider", "cloudflare")
	access.Set("config", map[string]any{"apiToken": "fixture"})
	if err := pb.Save(access); err != nil {
		t.Fatal(err)
	}
	wc, _ := pb.FindCollectionByNameOrId("workflow")
	workflow := core.NewRecord(wc)
	workflow.Set("name", "Reference fixture")
	workflow.Set("trigger", "manual")
	workflow.Set("graphDraft", map[string]any{"nodes": []any{map[string]any{"data": map[string]any{"config": map[string]any{"caProviderAccessId": access.Id}}}}})
	if err := pb.Save(workflow); err != nil {
		t.Fatal(err)
	}
	refs, err := FindAccessReferences(pb, access.Id)
	if err != nil || len(refs) != 1 || refs[0].Name != "Reference fixture" {
		t.Fatalf("references: %+v %v", refs, err)
	}
	access.Set("deleted", time.Now())
	if err := pb.Save(access); err == nil {
		t.Fatal("soft deleted used access")
	}
	access, _ = pb.FindRecordById(ac, access.Id)
	if err := pb.Delete(access); err == nil {
		t.Fatal("hard deleted used access")
	}
	workflow.Set("graphDraft", nil)
	if err := pb.Save(workflow); err != nil {
		t.Fatal(err)
	}
	access.Set("deleted", time.Now())
	if err := pb.Save(access); err != nil {
		t.Fatal(err)
	}
	workflow.Set("graphDraft", map[string]any{"providerAccessId": access.Id})
	if err := pb.Save(workflow); err == nil {
		t.Fatal("new workflow reference to deleted access accepted")
	}
}
