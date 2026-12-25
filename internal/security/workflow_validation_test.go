package security

import (
	"github.com/certimate-go/certimate/internal/domain"
	"github.com/pocketbase/pocketbase/core"
	"path/filepath"
	"testing"
)

func TestPublishedWorkflowValidation(t *testing.T) {
	pb, _ := attemptTestApp(t)
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(t.TempDir(), "master.key"))
	Bind(pb)
	c, _ := pb.FindCollectionByNameOrId("workflow")
	graph := func(duplicate bool) *domain.WorkflowGraph {
		end := "end"
		if duplicate {
			end = "start"
		}
		return &domain.WorkflowGraph{Nodes: []*domain.WorkflowNode{{Id: "start", Type: domain.WorkflowNodeTypeStart}, {Id: end, Type: domain.WorkflowNodeTypeEnd}}}
	}
	r := core.NewRecord(c)
	r.Set("name", "Publish guard")
	r.Set("graphDraft", graph(true))
	r.Set("hasDraft", true)
	if err := pb.Save(r); err != nil {
		t.Fatal("incomplete draft cannot be saved", err)
	}
	r.Set("graphContent", graph(true))
	r.Set("hasContent", true)
	if err := pb.Save(r); err == nil {
		t.Fatal("published duplicate accepted")
	}
	r.Set("graphContent", graph(false))
	if err := pb.Save(r); err != nil {
		t.Fatal("valid publish rejected", err)
	}
	loaded, _ := pb.FindRecordById(c, r.Id)
	loaded.Set("graphContent", graph(true))
	if err := pb.Save(loaded); err == nil {
		t.Fatal("invalid published update accepted")
	}
	current, _ := pb.FindRecordById(c, r.Id)
	var saved *domain.WorkflowGraph
	if err := DecodeJSON(pb, current, "graphContent", &saved); err != nil || saved.Verify() != nil {
		t.Fatal("failed publish replaced valid content", err)
	}
	current.Set("name", "Rename without changing published graph")
	if err := pb.Save(current); err != nil {
		t.Fatal("metadata edit rejected", err)
	}
	blank := core.NewRecord(c)
	blank.Set("name", "Missing published graph")
	blank.Set("hasContent", true)
	if err := pb.Save(blank); err == nil {
		t.Fatal("empty published graph accepted")
	}
}
