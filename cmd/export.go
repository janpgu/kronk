package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/janpgu/kronk/internal/db"
	"github.com/janpgu/kronk/internal/job"
	"github.com/spf13/cobra"
)

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export all job definitions to JSON",
	RunE:  runExport,
}

var exportFile string

func init() {
	exportCmd.Flags().StringVar(&exportFile, "file", "", "write output to this file (default: stdout)")
	rootCmd.AddCommand(exportCmd)
}

// exportedJob is the JSON shape shared by export and import.
type exportedJob struct {
	Name       string     `json:"name"`
	Status     job.Status `json:"status,omitempty"`
	WorkingDir string     `json:"working_dir,omitempty"`
	Args       []string   `json:"args,omitzero"`
	Command    string     `json:"command"`
	Schedule   string     `json:"schedule"`
	Retries    int        `json:"retries"`
	Timeout    int        `json:"timeout"`
}

func runExport(cmd *cobra.Command, args []string) error {
	database, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer database.Close()

	jobs, err := db.GetAllJobs(database)
	if err != nil {
		return err
	}

	exported := make([]exportedJob, len(jobs))
	for i, j := range jobs {
		exported[i] = exportedJob{
			Name:       j.Name,
			Status:     j.Status,
			WorkingDir: j.WorkingDir,
			Command:    j.Command,
			Args:       j.Args,
			Schedule:   j.ScheduleRaw,
			Retries:    j.MaxRetries,
			Timeout:    j.TimeoutSeconds,
		}
	}

	data, err := json.MarshalIndent(exported, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode jobs: %w", err)
	}
	data = append(data, '\n')

	if exportFile == "" {
		_, err = os.Stdout.Write(data)
		return err
	}

	if err := os.WriteFile(exportFile, data, 0644); err != nil {
		return fmt.Errorf("could not write %s: %w", exportFile, err)
	}
	fmt.Printf("Exported %d job(s) to %s\n", len(jobs), exportFile)
	return nil
}
