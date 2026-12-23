package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/janpgu/kronk/internal/db"
)

func every(args ...string) error {
	cmd := newEveryCommand()
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(args)
	return cmd.Execute()
}

func TestEverySchedule(t *testing.T) {
	setupTestDB(t)
	for _, args := range [][]string{
		{"night", "python", "backup.py"}, {"--", "python"}, {"night", "--"}, {"never", "--", "python"},
	} {
		if err := every(args...); err == nil {
			t.Errorf("accepted invalid syntax %q", args)
		}
	}
	if err := every("night", "--", "python", "backup.py"); err != nil {
		t.Fatal(err)
	}
	database := testConnection(t)
	j, err := db.GetJob(database, "backup")
	if err != nil || j.Command != "python" || !slices.Equal(j.Args, []string{"backup.py"}) || j.ScheduleCron != "0 2 * * *" {
		t.Fatalf("nightly backup: %+v, %v", j, err)
	}
	if err := every("night", "--", "python", "backup.py"); err == nil {
		t.Fatal("duplicate name unexpectedly accepted")
	}
}

func TestEveryLiteralArguments(t *testing.T) {
	// Use this test binary to report exactly what reached the child process.
	if i := slices.Index(os.Args, "--"); i >= 0 && i+1 < len(os.Args) && os.Args[i+1] == "report-args" {
		data, err := json.Marshal(os.Args[i+2:])
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println(string(data))
		return
	}
	setupTestDB(t)
	args := []string{"two words", "", "a'b", "\"quoted\"", "$HOME", "; exit 7", "|", "--db", "other", "--name", "--"}
	cli := []string{"5", "minutes", "--name", "literal", "--timeout", "30", "--retries", "2", "--", os.Args[0], "-test.run=^TestEveryLiteralArguments$", "--", "report-args"}
	if err := every(append(cli, args...)...); err != nil {
		t.Fatal(err)
	}
	if err := every("hour", "--", "program"); err != nil {
		t.Fatal(err)
	}

	exportFile = filepath.Join(t.TempDir(), "jobs.json")
	t.Cleanup(func() { exportFile = "" })
	if err := runExport(nil, nil); err != nil {
		t.Fatal(err)
	}
	setupTestDB(t)
	if err := runImport(nil, []string{exportFile}); err != nil {
		t.Fatal(err)
	}
	database := testConnection(t)
	noArgs, err := db.GetJob(database, "program")
	if err != nil || noArgs.Args == nil || len(noArgs.Args) != 0 {
		t.Fatalf("zero-argument command lost direct execution: %+v (%v)", noArgs, err)
	}
	j, err := db.GetJob(database, "literal")
	if err != nil || j.ScheduleRaw != "every 5 minutes" || j.TimeoutSeconds != 30 || j.MaxRetries != 2 {
		t.Fatalf("job options: %+v (%v)", j, err)
	}
	if err := runTrigger(nil, []string{j.Name}); err != nil {
		t.Fatal(err)
	}
	runs, err := db.GetRunsForJob(database, j.ID, 1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs: %v, %v", runs, err)
	}
	var got []string
	if err := json.NewDecoder(strings.NewReader(runs[0].Stdout)).Decode(&got); err != nil || !runs[0].Succeeded() || !slices.Equal(got, args) {
		t.Fatalf("child got %q, want %q (run %+v, error %v)", got, args, runs[0], err)
	}
}
