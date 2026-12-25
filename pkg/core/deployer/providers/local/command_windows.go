package local

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func runDeploymentCommand(ctx context.Context, cmd *exec.Cmd) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create deployment process job: %w", err)
	}
	defer windows.CloseHandle(job)

	// Attach the shell before it can launch descendants.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
	cmd.Cancel = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	var assignErr error
	err = cmd.Process.WithHandle(func(handle uintptr) {
		assignErr = windows.AssignProcessToJobObject(job, windows.Handle(handle))
	})
	if err := errors.Join(err, assignErr); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("attach deployment shell to job: %w", err)
	}

	canceled := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() {
		canceled <- stopDeploymentJob(job)
	})
	err = ctx.Err()
	if err == nil {
		err = resumeDeploymentShell(uint32(cmd.Process.Pid))
	}
	if err != nil && ctx.Err() == nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if !stop() {
		return errors.Join(ctx.Err(), <-canceled)
	}
	if err := errors.Join(err, waitErr, ctx.Err()); err != nil {
		return errors.Join(err, stopDeploymentJob(job))
	}
	return nil
}

func resumeDeploymentShell(pid uint32) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err := windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(thread)
		_, err = windows.ResumeThread(thread)
		return err
	}
	return fmt.Errorf("could not find suspended deployment shell thread")
}

// Wait for the job to drain before the caller restores the deployment files.
func stopDeploymentJob(job windows.Handle) error {
	if err := windows.TerminateJobObject(job, 1); err != nil {
		return fmt.Errorf("%w: terminate process job: %w", errDeploymentProcessesRunning, err)
	}
	var accounting struct {
		totalUserTime, totalKernelTime, periodUserTime, periodKernelTime int64
		totalPageFaults, totalProcesses, activeProcesses, terminated     uint32
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&accounting)), uint32(unsafe.Sizeof(accounting)), nil)
		if err != nil {
			return fmt.Errorf("%w: check process job: %w", errDeploymentProcessesRunning, err)
		}
		if accounting.activeProcesses == 0 {
			return nil
		}
		if !time.Now().Before(deadline) {
			return errDeploymentProcessesRunning
		}
		time.Sleep(10 * time.Millisecond)
	}
}
