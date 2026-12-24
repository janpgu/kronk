package cmd

import (
	"debug/pe"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/janpgu/kronk/internal/db"
	"golang.org/x/sys/windows"
)

func TestWindowsTickLauncher(t *testing.T) {
	if os.Getenv("KRONK_TEST_LAUNCHER_JOB") == "1" {
		window, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
		if window != 0 && windows.IsWindowVisible(windows.HWND(window)) {
			t.Fatal("scheduled job inherited a visible console")
		}
		return
	}

	dir := filepath.Join(t.TempDir(), "Kronk & Co")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(dir, "kronk-tick.exe")
	cli := filepath.Join(dir, "kronk.exe")
	for _, args := range [][]string{
		{"build", "-ldflags=-H=windowsgui", "-o", launcher, "./kronk-tick"},
		{"build", "-o", cli, ".."},
	} {
		if out, err := exec.Command("go", args...).CombinedOutput(); err != nil {
			t.Fatalf("building %v: %v: %s", args, err, out)
		}
	}
	image, err := pe.Open(launcher)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	header, ok := image.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		t.Fatal("launcher must start without a console")
	}

	setupTestDB(t)
	t.Setenv("KRONK_DB", cfg.DBPath)
	t.Setenv("KRONK_TEST_LAUNCHER_JOB", "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	j := addTestJob(t, "launcher", self, "every night", "0 2 * * *")
	j.Args = []string{"-test.run=^TestWindowsTickLauncher$"}
	database := testConnection(t)
	if err := db.UpdateJob(database, j); err != nil {
		t.Fatal(err)
	}

	// Task Scheduler need not start in the installation directory.
	t.Chdir(t.TempDir())
	if err := exec.Command(launcher).Run(); err != nil {
		t.Fatal(err)
	}
	runs, err := db.GetAllRuns(database, 1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("expected one run, got %d: %v", len(runs), err)
	}
	if !runs[0].Succeeded() {
		t.Fatalf("launcher job failed: %+v", runs[0])
	}

	t.Setenv("KRONK_DB", dir) // A directory cannot be opened as a database.
	if exit, ok := exec.Command(launcher).Run().(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		t.Fatalf("expected exit code 1 for an invalid database, got %v", exit)
	}
}
