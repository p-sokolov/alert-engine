package command

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/twelve-data/alert-engine/app/platform/config"
	"github.com/twelve-data/alert-engine/app/platform/postgres"
)

var rootCmd = &cobra.Command{
	Use:   "alert-engine",
	Short: "Twelve Data alert engine",
}

func init() {
	rootCmd.AddCommand(&cobra.Command{Use: "migrate", RunE: func(*cobra.Command, []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		return postgres.Migrate(context.Background(), cfg.DatabaseURL)
	}})
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
