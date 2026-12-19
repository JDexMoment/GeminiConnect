package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/api"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/sysproxy"
	"github.com/javadSharifi/AgyConnect/v2/internal/updater"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
	"github.com/spf13/cobra"
)

type rootOpts struct {
	port int
	dir  string
}

// Execute runs the Cobra root command and returns the process exit code.
func Execute() int {
	if len(os.Args) > 0 && isAgyShimInvocation(os.Args[0]) {
		return runAgyShim(os.Args[1:])
	}

	for _, arg := range os.Args[1:] {
		if arg == "--self-test" {
			b, _ := json.Marshal(map[string]any{
				"ok":      true,
				"version": config.Version,
				"os":      runtime.GOOS,
				"arch":    runtime.GOARCH,
			})
			fmt.Println(string(b))
			return 0
		}
	}

	opts := &rootOpts{
		port: defaultPortFromEnv(),
	}

	root := &cobra.Command{
		Use:           "agyconnect",
		Short:         "AgyConnect v2 — Selective MITM Proxy, Built-in VPN & Account Switcher",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if p, err := resolvePaths(opts); err == nil {
				exe, _ := os.Executable()
				if raw := strings.TrimSpace(os.Getenv(launcher.RestartParentPIDEnvKey)); raw != "" && os.Getenv("AGY_RESTART_PARENT_WAITING") != "1" {
					if pid, convErr := strconv.Atoi(raw); convErr == nil && pid > 0 && pid != os.Getpid() {
						deadline := time.Now().Add(2 * time.Second)
						for launcher.PIDAlive(pid) && time.Now().Before(deadline) {
							time.Sleep(25 * time.Millisecond)
						}
					}
				}
				if _, recErr := updater.RecoverInterruptedUpdate(p, exe); recErr != nil {
					config.LogInfo("cli", "update recovery error: %v", recErr)
				} else if !updater.HasPendingUpdateTx(p) {
					updater.CleanupOldBinary(exe)
				}
				config.InitAppLogger(p, exe)
				config.LogInfo("cli", "agyconnect %s started", config.Version)
			}
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDefault(cmd.Context(), opts)
		},
	}

	root.PersistentFlags().IntVar(&opts.port, "port", opts.port, "Preferred local MITM proxy port")
	root.PersistentFlags().StringVar(&opts.dir, "dir", "", "Override state directory (default: AGY_PROXY_DIR or ~/.config/agy-proxy)")

	root.AddCommand(
		newVersionCmd(),
		newProxyCmd(opts),
		newWatchCmd(opts),
		newUpCmd(opts),
		newDownCmd(opts),
		newStatusCmd(opts),
		newServiceCmd(opts),
		newDoctorCmd(opts),
		newCheckIPCmd(opts),
		newInstallXrayCmd(opts),
		newUpdateCmd(opts),
		newScanCmd(opts),
		newVPNCmd(opts),
		newAccountCmd(opts),
		newWebCmd(opts),
		newExecCmd(opts),
		newShimCmd(opts),
		newMenuCmd(opts),
		newTrafficCmd(opts),
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := root.ExecuteContext(ctx); err != nil {
		if ec, ok := err.(*exitCodeError); ok {
			return ec.code
		}
		config.LogError("cli", "%v", err)
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

func defaultPortFromEnv() int {
	if raw := strings.TrimSpace(os.Getenv("AGY_PROXY_PORT")); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p > 0 && p <= 65535 {
			return p
		}
	}
	return config.DefaultPort
}

func resolvePaths(opts *rootOpts) (*config.Paths, error) {
	return config.ResolvePaths(opts.dir)
}

func runDefault(ctx context.Context, opts *rootOpts) error {
	paths, err := resolvePaths(opts)
	if err != nil {
		return err
	}

	if config.IsHeadless() {
		if isInteractiveTTY() {
			exe, _ := os.Executable()
			launcher.EnsureAgyShimAuto(paths, exe)
			return runInteractiveMenu(ctx, paths, opts, os.Stdin, os.Stdout)
		}
		printHeadlessSummary(paths, opts.port)
		return nil
	}

	exe, _ := os.Executable()
	restart, restartToken, err := runDefaultSession(ctx, opts, paths, exe)
	if err != nil {
		return err
	}
	if restart {
		return reexecSelf(exe, restartToken)
	}
	return nil
}

func runDefaultSession(ctx context.Context, opts *rootOpts, paths *config.Paths, exe string) (bool, string, error) {
	if err := launcher.AcquireSingleInstance(ctx, paths, opts.port); err != nil {
		return false, "", err
	}
	defer launcher.ReleaseSingleInstance()
	proxyHealthy := true
	if _, err := launcher.StartProxyDaemon(ctx, paths, opts.port, exe); err != nil {
		proxyHealthy = false
		fmt.Fprintf(os.Stderr, "Warning: proxy daemon did not start (%v); opening Web UI for diagnostics.\n", err)
	}
	launcher.EnsureAgyShimAuto(paths, exe)

	shutdownCh := make(chan struct{}, 1)
	restartCh := make(chan struct{}, 1)
	var wantRestart atomic.Bool
	doneWatch := make(chan struct{})
	defer close(doneWatch)
	go func() {
		select {
		case <-restartCh:
			wantRestart.Store(true)
			select {
			case shutdownCh <- struct{}{}:
			default:
			}
		case <-doneWatch:
		}
	}()

	// Share the app lifecycle check and quota refresh lock across both UIs.
	ctrl := &launcher.AppControllerAdapter{Paths: paths, PreferredPort: opts.port, ExePath: exe}
	mgr, err := accounts.NewManager(paths, nil, nil, ctrl)
	if err != nil {
		return false, "", err
	}
	newUIServer := func(listenAddr string) (*api.Server, error) {
		return api.NewServer(api.Options{
			Paths:         paths,
			AccountsMgr:   mgr,
			PreferredPort: opts.port,
			ListenAddr:    listenAddr,
			ExePath:       exe,
			AutoAttach:    true,
			ShutdownCh:    shutdownCh,
			RestartCh:     restartCh,
		})
	}
	srv, err := newUIServer("127.0.0.1:8990")
	if err != nil {
		return false, "", err
	}
	var uiURL string
	for attempt := 0; attempt < 5; attempt++ {
		uiURL, err = srv.Start(ctx)
		if err == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		// Fall back to an ephemeral port if 8990 is still unavailable.
		srv, err = newUIServer("127.0.0.1:0")
		if err != nil {
			return false, "", err
		}
		uiURL, err = srv.Start(ctx)
		if err != nil {
			return false, "", err
		}
	}
	if err := srv.VerifyReady(ctx, 3*time.Second); err != nil {
		config.LogError("cli", "startup HTTP health probe failed; keeping rollback backup: %v", err)
	} else if !proxyHealthy {
		config.LogError("cli", "mandatory proxy daemon failed to start; deferring update commit and keeping rollback backup")
	} else {
		if _, cErr := updater.CommitUpdate(paths, exe, config.Version); cErr != nil {
			config.LogInfo("cli", "update commit deferred/skipped: %v", cErr)
		}
		signalStartupReady()
	}
	runTerminalDashboard(ctx, paths, opts.port, uiURL, shutdownCh, mgr)
	restart := wantRestart.Load()
	closeUISession(srv, paths, opts.port, restart)
	if restart {
		return true, srv.Token(), nil
	}
	return false, "", nil
}

func closeUISession(srv *api.Server, paths *config.Paths, port int, restart bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// Close joins the auto-attach worker before the final daemon cleanup.
	if err := srv.Close(ctx); err != nil {
		config.LogInfo("cli", "UI shutdown: %v", err)
	}
	_ = sysproxy.DisableIfActive(paths)
	if restart || !launcher.ServiceStatus(paths).Enabled {
		_ = launcher.StopProxyDaemon(paths, port)
	}
}

func printHeadlessSummary(paths *config.Paths, preferredPort int) {
	port := launcher.FindHealthyPort(preferredPort, paths, true)
	rt, _ := vpn.LoadVPNRuntime(paths)
	fmt.Printf("AgyConnect %s (Headless Mode)\n", config.Version)
	fmt.Printf("  State Dir : %s\n", paths.BaseDir)
	fmt.Printf("  Proxy     : running=%v port=%d\n", port > 0, port)
	fmt.Printf("  VPN       : %s (%s)\n", rt.Status, rt.ServerName)
	fmt.Println("\nQuick Commands:")
	fmt.Println("  agyconnect menu                 Open interactive numbered menu")
	fmt.Println("  agyconnect up                   Start proxy daemon")
	fmt.Println("  agyconnect exec -- agy ...      Run Antigravity/CLI attached to proxy")
	fmt.Println("  agyconnect scan --connect       Scan free configs and enable VPN")
	fmt.Println("  agyconnect account list         List saved accounts")
	fmt.Println("  agyconnect web --no-browser     Start Web UI for SSH tunneling")
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version and commit",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("agyconnect %s (commit %s)\n", config.Version, config.Commit)
		},
	}
}
