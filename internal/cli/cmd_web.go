package cli

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/api"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/updater"
	"github.com/spf13/cobra"
)

func newWebCmd(opts *rootOpts) *cobra.Command {
	var listenAddr, password string
	var noBrowser bool

	cmd := &cobra.Command{
		Use:   "web",
		Short: "Start the embedded Web UI server",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			exe, _ := os.Executable()
			restart, restartToken, err := runWebSession(cmd.Context(), opts, paths, exe, listenAddr, password, noBrowser)
			if err != nil {
				return err
			}
			if restart {
				return reexecSelf(exe, restartToken)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&listenAddr, "listen", "127.0.0.1:8990", "Address to bind Web UI")
	cmd.Flags().StringVar(&password, "password", "", "Password required when binding non-loopback addresses")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "Do not open browser automatically")
	return cmd
}

func runWebSession(
	ctx context.Context,
	opts *rootOpts,
	paths *config.Paths,
	exe string,
	listenAddr string,
	password string,
	noBrowser bool,
) (bool, string, error) {
	shutdownCh := make(chan struct{}, 1)
	restartCh := make(chan struct{}, 1)
	srv, err := api.NewServer(api.Options{
		Paths:         paths,
		PreferredPort: opts.port,
		ListenAddr:    listenAddr,
		Password:      password,
		ExePath:       exe,
		AutoAttach:    true,
		ShutdownCh:    shutdownCh,
		RestartCh:     restartCh,
	})
	if err != nil {
		return false, "", err
	}

	if err := launcher.AcquireSingleInstance(ctx, paths, opts.port); err != nil {
		return false, "", err
	}
	defer launcher.ReleaseSingleInstance()
	startedDaemon := false
	if _, err := launcher.StartProxyDaemon(ctx, paths, opts.port, exe); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: proxy daemon did not start (%v); opening Web UI for diagnostics.\n", err)
	} else {
		startedDaemon = true
	}
	launcher.EnsureAgyShimAuto(paths, exe)

	var uiURL string
	for attempt := 0; attempt < 5; attempt++ {
		uiURL, err = srv.Start(ctx)
		if err == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		if startedDaemon && !launcher.ServiceStatus(paths).Enabled {
			_ = launcher.StopProxyDaemon(paths, opts.port)
		}
		return false, "", err
	}
	if err := srv.VerifyReady(ctx, 3*time.Second); err != nil {
		config.LogError("cli", "web startup HTTP health probe failed; keeping rollback backup: %v", err)
	} else {
		if _, cErr := updater.CommitUpdate(paths, exe, config.Version); cErr != nil {
			config.LogInfo("cli", "update commit deferred/skipped: %v", cErr)
		}
		signalStartupReady()
	}
	fmt.Printf("AgyConnect Web UI: %s\n", uiURL)
	host, port, _ := net.SplitHostPort(listenAddr)
	if uPort := extractPort(uiURL); uPort != "" {
		port = uPort
	}
	if config.IsHeadless() && netutil.IsLoopbackHost(host) {
		fmt.Printf("SSH Tunnel Hint: ssh -N -L %s:127.0.0.1:%s user@your-vps\n", port, port)
	}
	if !noBrowser && !config.IsHeadless() {
		_ = api.OpenBrowser(uiURL)
	}

	var restart bool
	select {
	case <-ctx.Done():
	case <-shutdownCh:
	case <-restartCh:
		restart = true
	}
	closeUISession(srv, paths, opts.port, restart)
	if restart {
		return true, srv.Token(), nil
	}
	return false, "", nil
}
