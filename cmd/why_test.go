package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/janpgu/kronk/internal/job"
	"github.com/spf13/cobra"
)

func TestWhy(t *testing.T) {
	setupTestDB(t)
	j := addTestJob(t, "backup", "echo ok", "every night", "0 2 * * *")
	database := testConnection(t)
	var out strings.Builder
	cmd := &cobra.Command{}
	cmd.SetOut(&out)
	check := func(parts ...string) {
		t.Helper()
		out.Reset()
		if err := runWhy(cmd, []string{j.Name}); err != nil {
			t.Fatal(err)
		}
		for _, part := range parts {
			if !strings.Contains(out.String(), part) {
				t.Errorf("missing %q in %q", part, out.String())
			}
		}
	}

	if err := runWhy(cmd, []string{"unknown"}); err == nil {
		t.Fatal("expected error for unknown job")
	}
	check("Last success: none recorded", "Last failure: none recorded")
	record := func(code int, stdout, stderr string) {
		t.Helper()
		now := time.Now()
		if _, err := database.Exec(`INSERT INTO runs (job_id, started_at, finished_at, exit_code, stdout, stderr)
			VALUES (?, ?, ?, ?, ?, ?)`, j.ID, now, now, code, stdout, stderr); err != nil {
			t.Fatal(err)
		}
	}
	record(1, "", "")
	check("No output recorded")
	record(2, "fallback", "")
	check("stdout: \"fallback\"")
	record(7, "ignored", strings.Repeat("x", 600)+"disk full\n")
	for range 25 {
		record(0, "ok", "")
	}
	check("exit 0", "exit 7", "stderr:", "disk full")
	if strings.Contains(out.String(), "ignored") || strings.Contains(out.String(), strings.Repeat("x", 501)) {
		t.Fatal("expected only a bounded stderr excerpt")
	}
	if _, err := database.Exec("INSERT INTO runs (job_id, started_at) VALUES (?, ?)", j.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	check("unfinished", "exit 7", "exit 0")
	if _, err := database.Exec("UPDATE runs SET finished_at = ? WHERE exit_code IS NULL", time.Now()); err != nil {
		t.Fatal(err)
	}
	check("interrupted", "exit 7", "exit 0")
	if _, err := database.Exec("UPDATE jobs SET status = ?", job.StatusPaused); err != nil {
		t.Fatal(err)
	}
	check("backup (paused)")
	if strings.Contains(out.String(), "Next run") {
		t.Fatal("paused jobs have no next run")
	}
}
