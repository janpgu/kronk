package cmd

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/janpgu/kronk/internal/db"
	"github.com/janpgu/kronk/internal/job"
)

// editTestFile simulates saving the editor buffer, even on coarse file clocks.
func editTestFile(change func(string) string) func(string) error {
	return func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(change(string(data))), 0600); err != nil {
			return err
		}
		past := time.Now().Add(-time.Hour)
		return os.Chtimes(path, past, past)
	}
}

func TestEditCopyEvery(t *testing.T) {
	setupTestDB(t)
	args := []string{"backup.py", "two words", "", "|", "$HOME"}
	if err := every(append([]string{"night", "--", "python"}, args...)...); err != nil {
		t.Fatal(err)
	}
	if err := every("hour", "--", "program"); err != nil {
		t.Fatal(err)
	}
	err := editJobs(editTestFile(func(text string) string {
		copies := strings.NewReplacer("backup |", "copy |", "program |", "solo |").Replace(text)
		return text + copies + "shell | every night | 0 | 0 | [ -f file ] && echo found\n"
	}))
	if err != nil {
		t.Fatal(err)
	}
	database := testConnection(t)
	copyJob, err := db.GetJob(database, "copy")
	if err != nil || copyJob.Command != "python" || !slices.Equal(copyJob.Args, args) {
		t.Errorf("copied program: %+v, %v", copyJob, err)
	}
	solo, err := db.GetJob(database, "solo")
	if err != nil || solo.Command != "program" || solo.Args == nil || len(solo.Args) != 0 {
		t.Errorf("copied zero-argument program: %+v, %v", solo, err)
	}
	shell, err := db.GetJob(database, "shell")
	if err != nil || shell.Args != nil || shell.Command != "[ -f file ] && echo found" {
		t.Errorf("shell command: %+v, %v", shell, err)
	}
}

func TestEditPreservesConcurrentPause(t *testing.T) {
	setupTestDB(t)
	addTestJob(t, "backup", "echo old", "every night", "0 2 * * *")
	err := editJobs(editTestFile(func(text string) string {
		if err := runTrigger(nil, []string{"backup"}); err != nil {
			t.Fatal(err)
		}
		if err := runPause(nil, []string{"backup"}); err != nil {
			t.Fatal(err)
		}
		return strings.Replace(text, "echo old", "echo new", 1)
	}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.GetJob(testConnection(t), "backup")
	if err != nil || got.Status != job.StatusPaused || got.Command != "echo new" || got.LastRunAt == nil {
		t.Fatalf("expected edited job to stay paused with its last run: %+v, %v", got, err)
	}
}
