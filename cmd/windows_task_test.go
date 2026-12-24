package cmd

import (
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"testing"
)

func TestWindowsTaskRegistration(t *testing.T) {
	const binary = `C:\Users\Renée & Co\scoop\apps\kronk\current\kronk.exe`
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
				Commands  []string `xml:"Actions>Exec>Command"`
				Arguments []string `xml:"Actions>Exec>Arguments"`
				Interval  string   `xml:"Triggers>TimeTrigger>Repetition>Interval"`
				Limit     string   `xml:"Settings>ExecutionTimeLimit"`
				Instances string   `xml:"Settings>MultipleInstancesPolicy"`
			}
			if err := xml.Unmarshal(data, &task); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(task.Commands, []string{binary}) || !slices.Equal(task.Arguments, []string{"tick"}) {
				t.Fatalf("expected a direct tick action: %+v", task)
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
					$action = $task.Actions.Item(1)
					if ($action.Path -cne $env:KRONK_TEST_BINARY -or $action.Arguments -cne 'tick') {
						throw 'Unexpected Windows task action'
					}`)
				check.Env = append(os.Environ(), "KRONK_TEST_TASK_XML="+taskPath, "KRONK_TEST_BINARY="+binary)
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
