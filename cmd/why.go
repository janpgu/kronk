package cmd

import (
	"fmt"
	"strings"

	"github.com/janpgu/kronk/internal/db"
	"github.com/janpgu/kronk/internal/job"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "why <name>",
		Short: "Show the last success, failure and captured error output",
		Args:  cobra.ExactArgs(1),
		RunE:  runWhy,
	})
}

func runWhy(cmd *cobra.Command, args []string) error {
	database, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer database.Close()

	j, err := db.GetJob(database, args[0])
	if err != nil {
		return err
	}
	runs, err := db.LastOutcomes(database, j.ID)
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s (%s)\n", j.Name, j.Status)
	const layout = "2006-01-02 15:04:05 MST"
	if len(runs) > 0 && runs[0].ExitCode == nil {
		state := "unfinished"
		if runs[0].FinishedAt != nil {
			state = "interrupted"
		}
		fmt.Fprintf(out, "Latest run:   %s, started %s\n", state, runs[0].StartedAt.Format(layout))
	}
	var success, failure *job.Run
	for _, r := range runs {
		if r.Succeeded() {
			success = r
		} else if r.ExitCode != nil {
			failure = r
		}
	}
	describe := func(r *job.Run) string {
		if r == nil {
			return "none recorded"
		}
		return fmt.Sprintf("%s (exit %d, attempt %d)", r.StartedAt.Format(layout), *r.ExitCode, r.Attempt)
	}
	fmt.Fprintf(out, "Last success: %s\nLast failure: %s\n", describe(success), describe(failure))
	if failure != nil {
		source, message := "stderr", strings.TrimSpace(failure.Stderr)
		if message == "" {
			source, message = "stdout", strings.TrimSpace(failure.Stdout)
		}
		if message == "" {
			fmt.Fprintln(out, "No output recorded for that failure.")
		} else {
			fmt.Fprintf(out, "%s: %q\n", source, message)
		}
	}
	if j.Status == job.StatusActive && j.NextRunAt != nil {
		label := "Next run"
		if j.NextAttempt > 1 {
			label = "Retry due"
		}
		fmt.Fprintf(out, "%s: %s\n", label, j.NextRunAt.Format(layout))
	}
	return nil
}
