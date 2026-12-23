package cmd

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/janpgu/kronk/internal/db"
	"github.com/janpgu/kronk/internal/job"
)

func testConnection(t *testing.T) *sql.DB {
	t.Helper()
	database, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func makeDue(t *testing.T, database *sql.DB, name string) {
	t.Helper()
	if _, err := database.Exec("UPDATE jobs SET next_run_at = ? WHERE name = ?", time.Now().Add(-time.Minute), name); err != nil {
		t.Fatal(err)
	}
}

func TestRetriesBelongToOneOccurrence(t *testing.T) {
	setupTestDB(t)
	j := addTestJob(t, "backup", "echo ok", "every night", "0 2 * * *")
	database := testConnection(t)
	j.MaxRetries = 1
	if err := db.UpdateJob(database, j); err != nil {
		t.Fatal(err)
	}
	if err := runTrigger(nil, []string{j.Name}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("UPDATE jobs SET command = 'exit 7'"); err != nil {
		t.Fatal(err)
	}
	if err := runTrigger(nil, []string{j.Name}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{1, 2, 1} {
		if i > 0 {
			makeDue(t, database, j.Name)
			if err := runTickLogic(false); err != nil {
				t.Fatal(err)
			}
		}
		runs, err := db.GetRunsForJob(database, j.ID, 10)
		if err != nil || len(runs) != i+2 {
			t.Fatalf("step %d: %d runs, error %v", i, len(runs), err)
		}
		if runs[0].Attempt != want || runs[0].Succeeded() {
			t.Fatalf("step %d: want failed attempt %d, got %d runs (%v), latest %+v", i, want, len(runs), err, runs[0])
		}
		got, err := db.GetJob(database, j.Name)
		if err != nil || got.Status != job.StatusActive || got.NextRunAt == nil || got.LastRunAt == nil {
			t.Fatalf("step %d: job %+v, error %v", i, got, err)
		}
		if i == 1 {
			if got.NextRunAt.Hour() != 2 || got.NextRunAt.Minute() != 0 || !got.NextRunAt.After(*got.LastRunAt) {
				t.Fatalf("exhausted retries, want next night, got %v", got.NextRunAt)
			}
		} else if got.NextRunAt.Sub(*got.LastRunAt) != 2*time.Second {
			t.Fatalf("expected 2s backoff, got %v", got.NextRunAt.Sub(*got.LastRunAt))
		}
	}
}

func TestTriggerDoesNotEnableDisabledJobs(t *testing.T) {
	setupTestDB(t)
	database := testConnection(t)
	for _, status := range []job.Status{job.StatusPaused, job.StatusFailed} {
		j := addTestJob(t, string(status), "echo ok", "every minute", "* * * * *")
		j.Status = status
		if err := db.UpdateJob(database, j); err != nil {
			t.Fatal(err)
		}
		if err := runTrigger(nil, []string{j.Name}); err != nil {
			t.Fatal(err)
		}
		got, err := db.GetJob(database, j.Name)
		if err != nil || got.Status != status {
			t.Fatalf("want %s after trigger, got %+v (%v)", status, got, err)
		}
	}
}

func TestHistoryWithUnfinishedRun(t *testing.T) {
	setupTestDB(t)
	j := addTestJob(t, "backup", "echo ok", "every night", "0 2 * * *")
	if err := runTrigger(nil, []string{j.Name}); err != nil {
		t.Fatal(err)
	}
	database := testConnection(t)
	if _, err := db.AddRun(database, &job.Run{JobID: j.ID, StartedAt: time.Now(), Attempt: 1}); err != nil {
		t.Fatal(err)
	}
	runs, err := db.GetAllRunsWithNames(database, 10)
	if err != nil || len(runs) != 2 || runs[0].FinishedAt != nil || runs[0].Stdout != "" || !runs[1].Succeeded() {
		t.Fatalf("mixed history: %+v, %v", runs, err)
	}
}

func TestTickUsesSavedDirectory(t *testing.T) {
	setupTestDB(t)
	dir := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.WriteFile("input.txt", []byte("project data"), 0600); err != nil {
		t.Fatal(err)
	}
	command := "cat input.txt"
	if runtime.GOOS == "windows" {
		command = "type input.txt"
	}
	addName, addSchedule, addRetries = "backup", "every night", 0
	if err := runAdd(nil, []string{command}); err != nil {
		t.Fatal(err)
	}
	// The first t.Chdir restores the original directory. A second would keep
	// the project open until cleanup, blocking its rename on Windows.
	if err := os.Chdir(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	database := testConnection(t)
	for i := range 2 {
		if i == 1 {
			if err := os.Rename(dir, dir+"-moved"); err != nil {
				t.Fatal(err)
			}
		}
		makeDue(t, database, addName)
		if err := runTickLogic(false); err != nil {
			t.Fatal(err)
		}
		runs, err := db.GetAllRuns(database, 1)
		if err != nil || len(runs) != 1 {
			t.Fatalf("runs: %v, %v", runs, err)
		}
		if i == 0 && (!runs[0].Succeeded() || runs[0].Stdout != "project data") {
			t.Fatalf("wrong working directory: %+v", runs[0])
		}
		if i == 1 && (runs[0].Succeeded() || !strings.Contains(runs[0].Stderr, strconv.Quote(dir))) {
			t.Fatalf("missing directory: %+v", runs[0])
		}
	}
}

func TestInterruptedWorker(t *testing.T) {
	if path := os.Getenv("KRONK_TEST_WORKER_DB"); path != "" {
		// Run the child in this test binary so Windows also exercises handle
		// inheritance, without depending on shell commands or external tools.
		if os.Args[len(os.Args)-1] == "wait-for-release" {
			if err := os.WriteFile("ready", nil, 0600); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(15 * time.Second)
			for time.Now().Before(deadline) {
				if _, err := os.Stat("done"); err == nil {
					return
				}
				time.Sleep(25 * time.Millisecond)
			}
			t.Fatal("child was never released")
		}
		cfg.DBPath = path
		if err := runTrigger(nil, []string{"backup"}); err != nil {
			t.Fatal(err)
		}
		return
	}
	setupTestDB(t)
	dir := t.TempDir()
	worker := exec.Command(os.Args[0], "-test.run=^TestInterruptedWorker$")
	worker.Dir = dir
	worker.Env = append(os.Environ(), "KRONK_TEST_WORKER_DB="+cfg.DBPath)
	j := addTestJob(t, "backup", os.Args[0], "every minute", "* * * * *")
	database := testConnection(t)
	j.Args = []string{"-test.run=^TestInterruptedWorker$", "--", "wait-for-release"}
	if err := db.UpdateJob(database, j); err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.WriteFile(filepath.Join(dir, "done"), nil, 0600)
		if worker.ProcessState == nil {
			worker.Process.Kill()
			worker.Wait()
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := worker.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := worker.Wait(); err == nil {
		t.Fatal("expected interrupted worker")
	}
	j.Command, j.Args = "echo recovered", nil
	if err := db.UpdateJob(database, j); err != nil {
		t.Fatal(err)
	}
	if err := runTrigger(nil, []string{j.Name}); err != nil {
		t.Fatal(err)
	}
	if runs, err := db.GetRunsForJob(database, j.ID, 10); err != nil || len(runs) != 1 || runs[0].FinishedAt != nil {
		t.Fatalf("live child overlapped: %v, %v", runs, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "done"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := runTickLogic(false); err != nil {
			t.Fatal(err)
		}
		runs, err := db.GetRunsForJob(database, j.ID, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 2 && runs[0].Succeeded() && runs[1].ExitCode == nil && runs[1].FinishedAt != nil {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("abandoned run still blocks execution or was recorded incorrectly")
}

func TestExportImportPreservesDirectoryAndPause(t *testing.T) {
	setupTestDB(t)
	t.Chdir(t.TempDir())
	addName, addSchedule, addRetries = "backup", "every night", 0
	if err := runAdd(nil, []string{"echo hi"}); err != nil {
		t.Fatal(err)
	}
	if err := runPause(nil, []string{addName}); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	exportFile = filepath.Join(t.TempDir(), "jobs.json")
	t.Cleanup(func() { exportFile = "" })
	if err := runExport(nil, nil); err != nil {
		t.Fatal(err)
	}
	setupTestDB(t)
	t.Chdir(t.TempDir())
	if err := runImport(nil, []string{exportFile}); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetJob(testConnection(t), addName)
	if err != nil || got.WorkingDir != dir || got.Status != job.StatusPaused {
		t.Fatalf("imported job: %+v, %v", got, err)
	}
}

func TestLegacyImpossibleSchedule(t *testing.T) {
	setupTestDB(t)
	database := testConnection(t)
	j := addTestJob(t, "impossible", "exit 1", "0 0 31 2 *", "0 0 31 2 *")
	if _, err := database.Exec("UPDATE jobs SET next_run_at = ?", time.Time{}); err != nil {
		t.Fatal(err)
	}
	addTestJob(t, "valid", "echo ok", "every hour", "@every 1h")
	if err := runTickLogic(false); err == nil || !strings.Contains(err.Error(), "no future") {
		t.Fatalf("want invalid schedule error, got %v", err)
	}
	if err := runTickLogic(false); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetJob(database, j.Name)
	if err != nil || got.NextRunAt != nil {
		t.Fatalf("invalid deadline still set: %+v, %v", got, err)
	}
	runs, err := db.GetAllRuns(database, 10)
	if err != nil || len(runs) != 1 || runs[0].JobID == j.ID || !runs[0].Succeeded() {
		t.Fatalf("only the valid job should have run: %v, %v", runs, err)
	}
}
