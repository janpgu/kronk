package cmd

import (
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestWindowsTaskRegistration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Renée & Co")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "kronk.exe")
	launcher := filepath.Join(dir, "kronk-tick.exe")
	if err := registerWindowsTask(binary, func(string, ...string) ([]byte, error) {
		t.Fatal("attempted registration without the launcher")
		return nil, nil
	}); err == nil {
		t.Fatal("missing launcher accepted")
	}
	if err := os.WriteFile(launcher, nil, 0600); err != nil {
		t.Fatal(err)
	}
	owner, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	for _, fail := range []bool{false, true} {
		var taskPath string
		run := func(name string, args ...string) ([]byte, error) {
			if taskPath != "" || name != "schtasks.exe" || len(args) != 6 {
				t.Fatalf("unexpected command: %s %q", name, args)
			}
			taskPath = args[4]
			want := []string{"/create", "/tn", "kronk", "/xml", taskPath, "/f"}
			if !slices.Equal(args, want) {
				t.Fatalf("unexpected registration: %q", args)
			}
			data, err := os.ReadFile(taskPath)
			if err != nil {
				t.Fatal(err)
			}
			var task struct {
				UserID    string   `xml:"Principals>Principal>UserId"`
				Logon     string   `xml:"Principals>Principal>LogonType"`
				RunLevel  string   `xml:"Principals>Principal>RunLevel"`
				Hidden    bool     `xml:"Settings>Hidden"`
				Commands  []string `xml:"Actions>Exec>Command"`
				Arguments []string `xml:"Actions>Exec>Arguments"`
				Interval  string   `xml:"Triggers>TimeTrigger>Repetition>Interval"`
				Limit     string   `xml:"Settings>ExecutionTimeLimit"`
				Instances string   `xml:"Settings>MultipleInstancesPolicy"`
			}
			if err := xml.Unmarshal(data, &task); err != nil {
				t.Fatal(err)
			}
			if task.UserID != owner.Uid || task.Logon != "InteractiveToken" || task.RunLevel != "LeastPrivilege" || task.Hidden {
				t.Fatalf("expected a visible task in the signed-in user session: %+v", task)
			}
			if !slices.Equal(task.Commands, []string{launcher}) || len(task.Arguments) != 0 {
				t.Fatalf("expected the native tick launcher: %+v", task)
			}
			if task.Interval != "PT1M" || task.Limit != "PT0S" || task.Instances != "Parallel" {
				t.Fatalf("unexpected scheduling policy: %+v", task)
			}
			if fail {
				return []byte("Access denied"), errors.New("exit status 1")
			}
			if runtime.GOOS == "windows" {
				// Parse with the Windows scheduler in memory. Never register or run a task.
				check := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
					$ErrorActionPreference = 'Stop'
					$service = New-Object -ComObject Schedule.Service
					$service.Connect()
					$task = $service.NewTask(0)
					$task.XmlText = [IO.File]::ReadAllText($env:KRONK_TEST_TASK_XML)
					if ($task.Principal.LogonType -ne 3 -or $task.Principal.RunLevel -ne 0 -or $task.Settings.Hidden) {
						throw 'Unexpected Windows task security context'
					}
					$action = $task.Actions.Item(1)
					if ($action.Path -cne $env:KRONK_TEST_BINARY -or $action.Arguments) {
						throw 'Unexpected Windows task action'
					}`)
				check.Env = append(os.Environ(), "KRONK_TEST_TASK_XML="+taskPath, "KRONK_TEST_BINARY="+launcher)
				if out, err := check.CombinedOutput(); err != nil {
					t.Fatalf("Windows could not parse the task: %v: %s", err, out)
				}
			}
			return nil, nil
		}
		err := registerWindowsTask(binary, run)
		if taskPath == "" || (err != nil) != fail {
			t.Fatalf("task path %q, error %v", taskPath, err)
		}
		if _, err := os.Stat(taskPath); !os.IsNotExist(err) {
			t.Fatalf("temporary task file was not removed: %v", err)
		}
	}
}
