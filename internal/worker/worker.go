// Package worker handles job execution as subprocesses.
package worker

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/janpgu/kronk/internal/db"
	"github.com/janpgu/kronk/internal/job"
	"github.com/janpgu/kronk/internal/scheduler"
)

// Execute runs a scheduled occurrence if it is still due.
func Execute(database *sql.DB, j *job.Job, verbose bool) error {
	return execute(database, j, verbose, db.RunOptions{})
}

// Trigger starts a new occurrence even when the schedule is disabled.
func Trigger(database *sql.DB, j *job.Job, recoverLegacy bool) error {
	return execute(database, j, true, db.RunOptions{Manual: true, RecoverLegacy: recoverLegacy})
}

func execute(database *sql.DB, candidate *job.Job, verbose bool, opts db.RunOptions) error {
	// Keep the same lock inode across executions. Both Kronk and the child
	// hold it, so killing Kronk alone cannot let a second tick run the job.
	var path string
	if err := database.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&path); err != nil {
		return err
	}
	var lock *os.File
	if path != "" { // In-memory databases have no surviving runs after a crash.
		var err error
		lock, err = tryLock(fmt.Sprintf("%s.job-%d.lock", path, candidate.ID))
		if err != nil {
			return fmt.Errorf("could not lock %q: %w", candidate.Name, err)
		}
		if lock == nil {
			if verbose {
				fmt.Printf("skipping %q — already running\n", candidate.Name)
			}
			return nil
		}
		defer lock.Close()
		opts.Locked = true
	}

	j, run, err := db.StartRun(database, candidate.ID, opts)
	if err != nil {
		return fmt.Errorf("could not start %q: %w", candidate.Name, err)
	}
	if run == nil {
		return nil
	}
	if verbose {
		fmt.Printf("running %q (attempt %d): %s\n", j.Name, run.Attempt, j.CommandLine())
	}
	stdout, stderr, code := runCommand(j, lock)
	now := time.Now()
	run.FinishedAt, run.ExitCode = &now, &code
	run.Stdout, run.Stderr = stdout, stderr

	next, scheduleErr := scheduler.NextRun(j.ScheduleCron, now)
	attempt := 1
	if scheduleErr == nil && code != 0 && run.Attempt <= j.MaxRetries && j.Status == job.StatusActive {
		// Cap the delay before shifting to avoid overflowing time.Duration.
		delay := time.Second << min(run.Attempt, 33)
		next = now.Add(delay)
		attempt = run.Attempt + 1
	}
	if err := db.FinishRun(database, j, run, next, attempt); err != nil {
		return fmt.Errorf("could not save result for %q: %w", j.Name, err)
	}
	if scheduleErr != nil {
		return scheduleErr
	}
	if verbose {
		if code == 0 {
			fmt.Printf("  ✓ %q finished OK\n", j.Name)
		} else {
			fmt.Printf("  ✗ %q failed with exit code %d\n", j.Name, code)
			if attempt > 1 {
				fmt.Printf("    retry %d/%d due in %s\n", run.Attempt, j.MaxRetries, next.Sub(now))
			}
		}
	}
	return nil
}

// runCommand executes a job and returns stdout, stderr, and exit code.
// Shell commands use "sh -c" on Unix and "cmd /C" on Windows.
// If timeoutSeconds > 0, the process is killed after that many seconds.
func runCommand(j *job.Job, lock *os.File) (stdout, stderr string, exitCode int) {
	var stdoutBuf, stderrBuf bytes.Buffer
	command, timeoutSeconds := j.Command, j.TimeoutSeconds

	ctx := context.Background()
	if timeoutSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
		defer cancel()
	}

	var cmd *exec.Cmd
	if j.Args != nil {
		cmd = exec.CommandContext(ctx, command, j.Args...)
	} else if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}

	cmd.Dir = j.WorkingDir
	if lock != nil {
		inheritLock(cmd, lock)
	}
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	err := cmd.Run()
	// Normalise Windows line endings (\r\n → \n) so \r does not corrupt terminal output.
	stdout = strings.ReplaceAll(stdoutBuf.String(), "\r\n", "\n")
	stderr = strings.ReplaceAll(stderrBuf.String(), "\r\n", "\n")

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return stdout, fmt.Sprintf("killed: exceeded timeout of %ds", timeoutSeconds), 1
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return stdout, stderr, exitErr.ExitCode()
		}
		// Command could not be started at all (e.g. binary not found).
		if j.WorkingDir != "" {
			return stdout, fmt.Sprintf("could not start in working directory %q: %v", j.WorkingDir, err), 1
		}
		return stdout, err.Error(), 1
	}
	return stdout, stderr, 0
}
