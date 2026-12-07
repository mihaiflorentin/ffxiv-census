package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpserver "github.com/mihaiflorentin88/ffxiv-census/cmd/http"
	"github.com/mihaiflorentin88/ffxiv-census/container"
	"github.com/mihaiflorentin88/ffxiv-census/infrastructure/logging"
	"github.com/mihaiflorentin88/ffxiv-census/port/contract"
	"github.com/spf13/cobra"
)

var httpCmd = &cobra.Command{
	Use:   "server",
	Short: "Starts the web server",
	RunE: func(cmd *cobra.Command, args []string) error {
		start, _ := cmd.Flags().GetBool("start")
		if !start {
			return nil
		}

		port, _ := cmd.Flags().GetInt("port")
		poolSize, _ := cmd.Flags().GetInt("pool")
		certFile, _ := cmd.Flags().GetString("cert-file")
		keyFile, _ := cmd.Flags().GetString("key-file")
		profile, _ := cmd.Flags().GetBool("profile")
		maxRequests, _ := cmd.Flags().GetUint64("shutdown-max-requests")

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		// Initialize PostgreSQL driver (triggers runtime migrations). The UI and
		// API services are wired once at boot, so starting without a database
		// would leave them disabled until the next restart: wait for it, and
		// exit if it never comes up so the orchestrator restarts the server.
		driver, err := waitForDatabase(ctx, container.Load.Database, databaseBootTimeout, databaseBootRetryInterval)
		if err != nil {
			return err
		}
		defer func() { _ = driver.Close() }()

		if err := httpserver.StartServer(ctx, port, poolSize, certFile, keyFile, profile, maxRequests); err != nil {
			return fmt.Errorf("start http server: %w", err)
		}

		return nil
	},
}

const (
	databaseBootTimeout       = 2 * time.Minute
	databaseBootRetryInterval = 2 * time.Second
)

// waitForDatabase calls get until it returns a driver, retrying every interval
// until timeout passes or ctx ends. The container does not cache a failed
// driver, so each call is a fresh connection attempt.
func waitForDatabase(ctx context.Context, get func() contract.DatabaseDriver, timeout, interval time.Duration) (contract.DatabaseDriver, error) {
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("waiting for database: %w", err)
		}
		if driver := get(); driver != nil {
			return driver, nil
		}
		if time.Now().Add(interval).After(deadline) {
			return nil, fmt.Errorf("database unavailable after %s", timeout)
		}
		logging.Warn("server.boot", fmt.Sprintf("database unavailable, retrying in %s", interval))
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for database: %w", ctx.Err())
		case <-time.After(interval):
		}
	}
}

func init() {
	rootCmd.AddCommand(httpCmd)
	initHTTPFlags()
}

func initHTTPFlags() {
	httpCmd.PersistentFlags().Bool("start", false, "Starts the web server")
	httpCmd.PersistentFlags().Int("port", 80, "Sets the server port")
	httpCmd.PersistentFlags().Int("pool", 5, "Sets the server pool size")
	httpCmd.PersistentFlags().String("cert-file", "", "Sets the server certificate file")
	httpCmd.PersistentFlags().String("key-file", "", "Sets the server key file")
	httpCmd.PersistentFlags().Bool("profile", false, "Starts the profiling server on port 6060")
	httpCmd.PersistentFlags().Uint64("shutdown-max-requests", 0, "Graceful shuts down the server after serving x requests. Default is set to 0 and it means that it's disabled.")
}
