package local

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsDeploymentShellChildren(t *testing.T) {
	for _, action := range []string{"cancel", "fail", "succeed"} {
		t.Run(action, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDeploymentJobHelper$", "--", action, dir)
			cmd.WaitDelay = time.Second
			result := make(chan error, 1)
			go func() { result <- runDeploymentCommand(ctx, cmd) }()
			if !waitForFile(filepath.Join(dir, "ready"), 8*time.Second) {
				t.Fatal("deployment child did not start")
			}
			if action == "cancel" {
				cancel()
			}
			err := <-result
			switch action {
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("deployment returned %v, expected cancellation", err)
				}
			case "fail":
				if err == nil || !strings.Contains(err.Error(), "exit status 7") {
					t.Fatalf("deployment returned %v, expected exit 7", err)
				}
			case "succeed":
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			if wrote := waitForFile(filepath.Join(dir, "output"), time.Second); wrote != (action == "succeed") {
				t.Fatalf("child wrote output = %t after deployment %s", wrote, action)
			}
		})
	}
}

func TestDeploymentJobHelper(t *testing.T) {
	if len(os.Args) != 5 || os.Args[2] != "--" {
		return
	}
	action, dir := os.Args[3], os.Args[4]
	if action == "child" {
		if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		if !waitForFile(filepath.Join(dir, "release"), 12*time.Second) {
			t.Fatal("child did not receive write signal")
		}
		if err := os.WriteFile(filepath.Join(dir, "output"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^TestDeploymentJobHelper$", "--", "child", dir)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	switch action {
	case "cancel":
		if err := child.Wait(); err != nil {
			t.Fatal(err)
		}
	case "fail":
		if !waitForFile(filepath.Join(dir, "ready"), 8*time.Second) {
			t.Fatal("child did not start before failure")
		}
		os.Exit(7)
	}
}

func waitForFile(path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}
