package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/janpgu/kronk/internal/db"
	"github.com/janpgu/kronk/internal/job"
	"github.com/janpgu/kronk/internal/scheduler"
	"github.com/janpgu/kronk/internal/ui"
	"github.com/spf13/cobra"
)

var importCmd = &cobra.Command{
	Use:   "import <file>",
	Short: "Import job definitions from a JSON file",
	Args:  cobra.ExactArgs(1),
	RunE:  runImport,
}

var importOverwrite bool

func init() {
	importCmd.Flags().BoolVar(&importOverwrite, "overwrite", false, "overwrite existing jobs with the same name")
	rootCmd.AddCommand(importCmd)
}

func runImport(cmd *cobra.Command, args []string) error {
	data, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("could not read %s: %w", args[0], err)
	}

	var incoming []exportedJob
	if err := json.Unmarshal(data, &incoming); err != nil {
		return fmt.Errorf("could not parse %s: %w", args[0], err)
	}

	if len(incoming) == 0 {
		fmt.Println(ui.MutedStyle.Render("No jobs in file."))
		return nil
	}

	// Validate all schedules upfront before touching the database.
	cronExprs := make(map[string]string, len(incoming))
	for _, e := range incoming {
		switch e.Status {
		case "", job.StatusActive, job.StatusPaused, job.StatusFailed:
		default:
			return fmt.Errorf("invalid status for %q: %q", e.Name, e.Status)
		}
		if e.WorkingDir != "" && !filepath.IsAbs(e.WorkingDir) {
			return fmt.Errorf("working directory for %q must be an absolute path", e.Name)
		}
		cronExpr, err := scheduler.Parse(e.Schedule)
		if err != nil {
			return fmt.Errorf("invalid schedule for job %q: %w", e.Name, err)
		}
		cronExprs[e.Name] = cronExpr
	}

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer database.Close()

	allJobs, err := db.GetAllJobs(database)
	if err != nil {
		return err
	}
	existingMap := make(map[string]*job.Job, len(allJobs))
	for _, j := range allJobs {
		existingMap[j.Name] = j
	}

	var added, skipped, overwritten int

	for _, e := range incoming {
		cronExpr := cronExprs[e.Name]
		nextRun, err := scheduler.NextRun(cronExpr, time.Now())
		if err != nil {
			return fmt.Errorf("could not compute next run for %q: %w", e.Name, err)
		}

		if existingJob, exists := existingMap[e.Name]; exists {
			if !importOverwrite {
				fmt.Printf("  %s skip %s (already exists)\n", ui.MutedStyle.Render("·"), e.Name)
				skipped++
				continue
			}
			existingJob.Status = "" // Only an explicit disable changes the current status.
			if e.Status == job.StatusPaused || e.Status == job.StatusFailed {
				existingJob.Status = e.Status
			}
			existingJob.WorkingDir = e.WorkingDir
			existingJob.NextAttempt = 1
			existingJob.Command = e.Command
			existingJob.Args = e.Args
			existingJob.ScheduleRaw = e.Schedule
			existingJob.ScheduleCron = cronExpr
			existingJob.MaxRetries = e.Retries
			existingJob.TimeoutSeconds = e.Timeout
			existingJob.NextRunAt = &nextRun
			if err := db.UpdateJob(database, existingJob); err != nil {
				return err
			}
			fmt.Printf("  %s overwrite %s\n", ui.WarnStyle.Render("~"), e.Name)
			overwritten++
		} else {
			j := &job.Job{
				Name:           e.Name,
				Status:         e.Status,
				WorkingDir:     e.WorkingDir,
				Command:        e.Command,
				Args:           e.Args,
				ScheduleRaw:    e.Schedule,
				ScheduleCron:   cronExpr,
				MaxRetries:     e.Retries,
				TimeoutSeconds: e.Timeout,
				NextRunAt:      &nextRun,
			}
			if _, err := db.AddJob(database, j); err != nil {
				return err
			}
			fmt.Printf("  %s add %s\n", ui.SuccessStyle.Render("+"), e.Name)
			added++
		}
	}

	fmt.Printf("\n%d added, %d overwritten, %d skipped\n", added, overwritten, skipped)
	return nil
}
