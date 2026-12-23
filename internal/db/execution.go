package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/janpgu/kronk/internal/job"
	"github.com/janpgu/kronk/internal/scheduler"
)

// RunOptions describes how the worker acquired this occurrence.
type RunOptions struct {
	Manual        bool
	RecoverLegacy bool
	Locked        bool
}

// StartRun is called under the job's OS lock. Finish abandoned runs and
// recheck eligibility in one write transaction, including for stale ticks.
func StartRun(database *sql.DB, id int64, opts RunOptions) (*job.Job, *job.Run, error) {
	tx, err := database.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	now := time.Now()
	_, err = tx.Exec(`UPDATE runs SET finished_at = ?
		WHERE job_id = ? AND finished_at IS NULL AND ((guarded = 1 AND ?) OR ?)`, now, id, opts.Locked, opts.RecoverLegacy)
	if err != nil {
		return nil, nil, err
	}
	j, err := scanJob(tx.QueryRow("SELECT "+jobColumns+" FROM jobs WHERE id = ?", id))
	if err != nil {
		return nil, nil, err
	}
	if !opts.Manual && (j.Status != job.StatusActive || j.NextRunAt == nil || j.NextRunAt.After(now)) {
		return nil, nil, tx.Commit()
	}

	// Older versions stored the zero time when cron could not find a match.
	// Clear the invalid deadline once, before the command can run.
	if _, scheduleErr := scheduler.NextRun(j.ScheduleCron, now); scheduleErr != nil {
		if _, err := tx.Exec("UPDATE jobs SET next_run_at = NULL, next_attempt = 1 WHERE id = ?", id); err != nil {
			return nil, nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, nil, err
		}
		return nil, nil, scheduleErr
	}

	attempt := j.NextAttempt
	if opts.Manual {
		attempt = 1
	}
	r := &job.Run{JobID: id, StartedAt: now, Attempt: attempt}
	err = tx.QueryRow(`INSERT INTO runs (job_id, started_at, attempt, guarded)
		SELECT ?, ?, ?, ? WHERE NOT EXISTS (
			SELECT 1 FROM runs WHERE job_id = ? AND finished_at IS NULL
		) RETURNING id`, id, now, attempt, opts.Locked, id).Scan(&r.ID)
	if err == sql.ErrNoRows && !opts.Locked {
		return nil, nil, nil
	}
	if err == sql.ErrNoRows {
		return nil, nil, fmt.Errorf("unfinished run from an older version; after verifying it has stopped, use kronk trigger --recover %q", j.Name)
	}
	if err != nil {
		return nil, nil, err
	}
	return j, r, tx.Commit()
}

// FinishRun commits history and scheduling together. Never write back a stale
// status or replace a new schedule installed while the command was running.
func FinishRun(database *sql.DB, j *job.Job, r *job.Run, next time.Time, attempt int) error {
	tx, err := database.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := updateRun(tx, r); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE jobs SET last_run_at = ?, updated_at = ?
		WHERE id = ?`, r.FinishedAt, r.FinishedAt, j.ID)
	if err != nil {
		return err
	}
	if j.Status == job.StatusActive {
		args, err := json.Marshal(j.Args)
		if err != nil {
			return err
		}
		// Still save the completed run if no later occurrence exists.
		var deadline *time.Time
		if !next.IsZero() {
			deadline = &next
		}
		_, err = tx.Exec(`UPDATE jobs SET next_run_at = ?, next_attempt = ?
			WHERE id = ? AND schedule_cron = ? AND command = ? AND args = ?
			AND working_dir = ? AND max_retries = ? AND timeout_seconds = ?`,
			deadline, attempt, j.ID, j.ScheduleCron, j.Command, string(args), j.WorkingDir, j.MaxRetries, j.TimeoutSeconds)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
