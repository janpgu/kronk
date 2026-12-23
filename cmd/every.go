package cmd

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/janpgu/kronk/internal/job"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(newEveryCommand())
}

func newEveryCommand() *cobra.Command {
	var name string
	var retries, timeout int
	cmd := &cobra.Command{
		Use:     "every <schedule> -- <program> [args...]",
		Short:   "Schedule a program with literal arguments",
		Example: "  kronk every night -- python backup.py\n  kronk every 5 minutes --name sync -- rsync -a src/ dest/",
		RunE: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			if dash < 1 || dash >= len(args) || args[dash] == "" {
				return fmt.Errorf("expected a schedule and a program separated by --, e.g. kronk every night -- python backup.py")
			}
			argv := args[dash:]
			jobName := name
			if jobName == "" {
				jobName = defaultJobName(argv)
			}
			if strings.TrimSpace(jobName) == "" || strings.ContainsAny(jobName, "|\r\n") || strings.HasPrefix(jobName, "-") || strings.HasPrefix(jobName, "#") {
				return fmt.Errorf("choose a valid job name with --name before --")
			}
			return scheduleJob(&job.Job{
				Name: jobName, Command: argv[0], Args: argv[1:],
				ScheduleRaw: "every " + strings.Join(args[:dash], " "),
				MaxRetries:  retries, TimeoutSeconds: timeout,
			})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "job name (defaults to script or program name)")
	cmd.Flags().IntVar(&retries, "retries", 0, "number of times to retry on failure")
	cmd.Flags().IntVar(&timeout, "timeout", 0, "kill the job after this many seconds (0 = no timeout)")
	return cmd
}

func defaultJobName(argv []string) string {
	name := filepath.Base(argv[0])
	if len(argv) > 1 && !strings.HasPrefix(argv[1], "-") {
		switch strings.ToLower(filepath.Ext(argv[1])) {
		case ".py", ".sh", ".js", ".rb", ".ps1":
			name = filepath.Base(argv[1])
		}
	}
	return strings.TrimSuffix(name, filepath.Ext(name))
}
