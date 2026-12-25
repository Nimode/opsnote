package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestHookSanitizesBothOutputsAndPreservesGroups(t *testing.T) {
	var output bytes.Buffer
	var data map[string]any
	h := NewHookHandler(slog.NewJSONHandler(&output, nil), &HookHandlerOptions{WriteFunc: func(_ context.Context, r Record) error { data = r.Data(); return nil }})
	slog.New(h).WithGroup("deployment").With("provider", "ssh").Info("deploy", slog.Group("server", slog.String("password", "credential-fixture"), slog.Int("port", 22)), slog.Any("config", map[string]any{"keyContent": "key-fixture"}))
	raw, _ := json.Marshal(data)
	for _, s := range []string{output.String(), string(raw)} {
		if strings.Contains(s, "credential-fixture") || strings.Contains(s, "key-fixture") {
			t.Fatal("secret leaked")
		}
	}
	var event map[string]any
	if err := json.Unmarshal(output.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	group := event["deployment"].(map[string]any)
	if group["provider"] != "ssh" || group["server"].(map[string]any)["port"] != float64(22) {
		t.Fatal("safe context lost")
	}
}

func TestRecordDataRejectsUnsupportedValues(t *testing.T) {
	r := slog.Record{}
	r.AddAttrs(slog.Any("unsupported", make(chan int)))
	data := (Record{Record: r}).Data()
	if data["redacted"] != "[REDACTED]" {
		t.Fatal("unsupported data was not safely discarded")
	}
}
