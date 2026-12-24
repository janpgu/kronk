package cmd

import (
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/janpgu/kronk/internal/ui"
	"github.com/spf13/cobra"
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Register kronk with the system scheduler (cron or Task Scheduler)",
	Long: `Sets up the system scheduler so that kronk runs automatically every minute.

On Linux and macOS, adds a crontab entry.
On Windows, enables the kronk task, even if it was previously disabled.
It runs while you are signed in, even when the screen is locked, as long as
the computer is awake. Signing out stops scheduled ticks.

Safe to run multiple times — existing entries are updated, not duplicated.`,
	Args: cobra.NoArgs,
	RunE: runSetup,
}

func init() {
	rootCmd.AddCommand(setupCmd)
}

func runSetup(cmd *cobra.Command, args []string) error {
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not determine binary path: %w", err)
	}

	switch runtime.GOOS {
	case "windows":
		return setupWindows(binary)
	default:
		return setupUnix(binary)
	}
}

// Homebrew moves the executable on each upgrade. Use its stable opt link
// only when it points at the exact binary running setup.
func cronBinary(binary string) string {
	resolved, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return binary
	}
	prefix, _, ok := strings.Cut(resolved, "/Cellar/kronk/")
	if !ok {
		return binary
	}
	stable := prefix + "/opt/kronk/bin/kronk"
	if target, err := filepath.EvalSymlinks(stable); err == nil && target == resolved {
		return stable
	}
	return binary
}

func updatedCrontab(existing, binary string) string {
	const schedule = "* * * * * "
	registered := false
	for line := range strings.SplitSeq(existing, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, binary+" tick") {
			registered = true
			break
		}
	}
	if prefix, ok := strings.CutSuffix(binary, "/opt/kronk/bin/kronk"); ok {
		// Replace only generated entries, in place so cron environment settings still apply.
		start := regexp.QuoteMeta(schedule + prefix + "/Cellar/kronk/")
		old := regexp.MustCompile(`(?m)^` + start + `[0-9][0-9A-Za-z._+-]*/bin/kronk tick(\n|$)`)
		existing = old.ReplaceAllStringFunc(existing, func(string) string {
			if registered {
				return ""
			}
			registered = true
			return schedule + binary + " tick\n"
		})
	}
	if registered {
		return existing
	}
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return existing + schedule + binary + " tick\n"
}

func setupUnix(binary string) error {
	binary = cronBinary(binary)
	read := exec.Command("crontab", "-l")
	read.Env = append(os.Environ(), "LC_ALL=C")
	out, err := read.Output()
	if err != nil {
		// Never replace a crontab that we could not read.
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 1 || !strings.Contains(string(exit.Stderr), "no crontab for") {
			return fmt.Errorf("could not read crontab: %w", err)
		}
	}
	updated := updatedCrontab(string(out), binary)
	if updated == string(out) {
		ui.PrintSuccess("Crontab entry already present — nothing to do.")
		return nil
	}

	pipe := exec.Command("crontab", "-")
	pipe.Stdin = strings.NewReader(updated)
	pipe.Stdout = os.Stdout
	pipe.Stderr = os.Stderr
	if err := pipe.Run(); err != nil {
		return fmt.Errorf("could not update crontab: %w", err)
	}

	ui.PrintSuccess(fmt.Sprintf("Crontab updated: * * * * * %s tick", binary))
	return nil
}

func setupWindows(binary string) error {
	err := registerWindowsTask(binary, func(name string, args ...string) ([]byte, error) {
		return exec.Command(name, args...).CombinedOutput()
	})
	if err != nil {
		return err
	}
	ui.PrintSuccess("Task 'kronk' runs every minute while you are signed in and the PC is awake.")
	return nil
}

func registerWindowsTask(binary string, run func(string, ...string) ([]byte, error)) error {
	launcher := filepath.Join(filepath.Dir(binary), "kronk-tick.exe")
	info, err := os.Stat(launcher)
	if err != nil {
		return fmt.Errorf("install kronk-tick.exe alongside kronk.exe before running setup: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a Windows launcher at %q", launcher)
	}

	owner, err := user.Current()
	if err != nil {
		return fmt.Errorf("could not identify the Windows task owner: %w", err)
	}

	var command strings.Builder
	if err := xml.EscapeText(&command, []byte(launcher)); err != nil {
		return fmt.Errorf("could not encode executable path: %w", err)
	}

	// The launcher waits for the tick. Leave timeouts and per-job
	// exclusion to the worker so a long job doesn't stop other ticks.
	taskXML := fmt.Sprintf(`<?xml version="1.0"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>kronk job scheduler tick</Description>
  </RegistrationInfo>
  <Triggers>
    <TimeTrigger>
      <Repetition>
        <Interval>PT1M</Interval>
        <StopAtDurationEnd>false</StopAtDurationEnd>
      </Repetition>
      <StartBoundary>2000-01-01T00:00:00</StartBoundary>
      <Enabled>true</Enabled>
    </TimeTrigger>
  </Triggers>
  <Principals>
    <Principal id="KronkUser">
      <UserId>%s</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <MultipleInstancesPolicy>Parallel</MultipleInstancesPolicy>
    <Enabled>true</Enabled>
  </Settings>
  <Actions Context="KronkUser">
    <Exec>
      <Command>%s</Command>
    </Exec>
  </Actions>
</Task>`, owner.Uid, command.String())

	file, err := os.CreateTemp("", "kronk-task-*.xml")
	if err != nil {
		return fmt.Errorf("could not create task XML: %w", err)
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(taskXML)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("could not write task XML: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("could not close task XML: %w", closeErr)
	}

	out, err := run("schtasks.exe", "/create", "/tn", "kronk", "/xml", file.Name(), "/f")
	if err != nil {
		return fmt.Errorf("could not register Task Scheduler task: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
