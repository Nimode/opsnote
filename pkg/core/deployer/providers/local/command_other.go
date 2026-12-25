//go:build !windows

package local

import (
	"context"
	"os/exec"
)

func runDeploymentCommand(_ context.Context, cmd *exec.Cmd) error {
	return cmd.Run()
}
