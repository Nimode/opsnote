package cmd

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pocketbase/pocketbase"
)

func TestVersionDoesNotBootstrapDatabase(t *testing.T) {
	original := os.Args
	os.Args = []string{"opsnote", "version"}
	t.Cleanup(func() { os.Args = original })
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: filepath.Join(blocked, "pb_data")})
	app.RootCmd.AddCommand(NewVersionCommand(app))
	if err := startApp(app); err != nil {
		t.Fatal(err)
	}
	if app.IsBootstrapped() {
		t.Fatal("version initialized database")
	}
}

func TestCommandFailuresAreReturned(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"occupied port", []string{"serve", "--http", listener.Addr().String()}},
		{"invalid flag", []string{"serve", "--invalid-flag"}},
		{"unknown command", []string{"not-a-command"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := os.Args
			os.Args = append([]string{"opsnote"}, tc.args...)
			t.Cleanup(func() { os.Args = original })
			app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
			if err := startApp(app); err == nil {
				t.Fatal("command error was lost")
			}
		})
	}
}
