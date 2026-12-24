package cmd

import (
	"fmt"
	"os"
	"os/exec"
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
On Windows, writes a silent VBScript launcher and registers a Task Scheduler task.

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

// setupWindows writes a silent VBScript launcher and registers a Task Scheduler task.
func setupWindows(binary string) error {
	installDir := filepath.Dir(binary)
	vbsPath := filepath.Join(installDir, "kronk-tick.vbs")

	// Write the VBScript wrapper that launches kronk tick with no console window.
	vbsContent := fmt.Sprintf(`CreateObject("WScript.Shell").Run "%s tick", 0, False`, binary)
	if err := os.WriteFile(vbsPath, []byte(vbsContent), 0644); err != nil {
		return fmt.Errorf("could not write launcher script: %w", err)
	}
	ui.PrintSuccess(fmt.Sprintf("Silent launcher written: %s", vbsPath))

	// Build the Task Scheduler XML definition.
	// Note: no encoding declaration — schtasks accepts UTF-8 without it.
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
  <Settings>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT5M</ExecutionTimeLimit>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <Enabled>true</Enabled>
  </Settings>
  <Actions>
    <Exec>
      <Command>wscript.exe</Command>
      <Arguments>//B "%s"</Arguments>
    </Exec>
  </Actions>
</Task>`, vbsPath)

	// Write XML to a temp file — schtasks requires a file path.
	xmlPath := filepath.Join(os.TempDir(), "kronk-task.xml")
	if err := os.WriteFile(xmlPath, []byte(taskXML), 0644); err != nil {
		return fmt.Errorf("could not write task XML: %w", err)
	}
	defer os.Remove(xmlPath)

	// Remove existing task silently before re-creating.
	exec.Command("schtasks", "/delete", "/tn", "kronk", "/f").Run() //nolint:errcheck

	// Register the task.
	out, err := exec.Command("schtasks", "/create", "/tn", "kronk", "/xml", xmlPath, "/f").CombinedOutput()
	if err != nil {
		return fmt.Errorf("could not register Task Scheduler task: %s", strings.TrimSpace(string(out)))
	}

	ui.PrintSuccess("Task Scheduler task 'kronk' registered (runs every minute, including on battery)")
	return nil
}
