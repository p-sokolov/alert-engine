package command

import (
	"context"
	"log/slog"
	"time"

	"github.com/spf13/cobra"
	"github.com/twelve-data/alert-engine/app/platform/config"
	"github.com/twelve-data/alert-engine/app/platform/httpapi"
	"github.com/twelve-data/alert-engine/app/platform/postgres"
	"github.com/twelve-data/alert-engine/app/platform/twelvedata"
	"github.com/twelve-data/alert-engine/app/rule"
)

func init() { rootCmd.AddCommand(serveCmd) }

var serveCmd = &cobra.Command{
	Use: "serve",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		startupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := postgres.Migrate(startupCtx, cfg.DatabaseURL); err != nil {
			return err
		}
		pool, err := postgres.Open(startupCtx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		index := rule.NewIndex()
		repository := postgres.NewRuleRepository(pool)
		service := rule.NewService(repository, index)
		if err := service.RestoreIndex(startupCtx); err != nil {
			return err
		}
		daily := twelvedata.New(cfg.TwelveDataBaseURL, cfg.TwelveDataAPIKey)
		controller := rule.NewController(service, daily)
		events := rule.NewEventProcessor(postgres.NewTickStore(pool), index)
		controller.SetEvents(events)
		wsURL := cfg.TwelveDataWSURL
		if wsURL == "" {
			wsURL = "wss://ws.twelvedata.com/v1/quotes/price"
		}
		twelvedata.NewStream(wsURL, cfg.TwelveDataAPIKey, index, events, slog.Default()).Start(context.Background())
		router := httpapi.NewRouter(slog.Default(), controller)
		return router.Run(cfg.HTTPAddress)
	},
}
