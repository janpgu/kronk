// Package job defines the core data types for kronk.
package job

import (
	"encoding/json"
	"time"
)

// Config holds runtime configuration passed through all commands.
// It is populated in the root command's PersistentPreRunE and threaded
// into every subcommand — there is no global state.
type Config struct {
	DBPath string
}

// Status represents the current state of a job.
type Status string

const (
	StatusActive Status = "active"
	StatusFailed Status = "failed"
	StatusPaused Status = "paused"
)

// Job represents a scheduled task stored in the jobs table.
type Job struct {
	ID             int64
	Name           string
	Command        string
	Args           []string // nil for shell commands, otherwise literal arguments
	ScheduleRaw    string   // human-readable input, e.g. "every night"
	ScheduleCron   string   // resolved cron expression, e.g. "0 2 * * *"
	MaxRetries     int
	NextAttempt    int    // 1 unless a retry is scheduled
	WorkingDir     string // empty for legacy jobs
	TimeoutSeconds int    // 0 means no timeout
	Status         Status
	CreatedAt      time.Time
	UpdatedAt      time.Time
	LastRunAt      *time.Time // nil if never run
	NextRunAt      *time.Time // nil if not scheduled
}

// CommandLine keeps literal arguments unambiguous in show and edit.
func (j *Job) CommandLine() string {
	if j.Args == nil {
		return j.Command
	}
	line, _ := json.Marshal(append([]string{j.Command}, j.Args...))
	return string(line)
}

// Run represents a single execution of a job, stored in the runs table.
type Run struct {
	ID         int64
	JobID      int64
	StartedAt  time.Time
	FinishedAt *time.Time // nil if unfinished
	ExitCode   *int       // nil if unfinished or interrupted
	Stdout     string
	Stderr     string
	Attempt    int
}

// Duration returns how long the run took. Returns zero if not finished.
func (r *Run) Duration() time.Duration {
	if r.FinishedAt == nil {
		return 0
	}
	return r.FinishedAt.Sub(r.StartedAt)
}

// Succeeded reports whether the run completed with exit code 0.
func (r *Run) Succeeded() bool {
	return r.ExitCode != nil && *r.ExitCode == 0
}
