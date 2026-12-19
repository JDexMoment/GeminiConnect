package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/ca"
	"github.com/javadSharifi/AgyConnect/v2/internal/checker"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/proxy"
	"github.com/javadSharifi/AgyConnect/v2/internal/updater"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
	"github.com/spf13/cobra"
)

func newProxyCmd(opts *rootOpts) *cobra.Command {
	var strictPort bool
	var upstreamRaw string
	var capture bool

	cmd := &cobra.Command{
		Use:   "proxy",
		Short: "Run foreground selective MITM proxy + VPN supervisor",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			if !launcher.IsManagedChild() {
				if err := launcher.AcquireSingleInstance(cmd.Context(), paths, opts.port); err != nil {
					return err
				}
				defer launcher.ReleaseSingleInstance()
			}
			caMgr, err := ca.NewManager(paths)
			if err != nil {
				return err
			}
			if err := caMgr.EnsureCA(); err != nil {
				return err
			}

			var upCfg *netutil.ProxyConfig
			if upstreamRaw != "" {
				upCfg, err = netutil.ParseProxyURL(upstreamRaw)
				if err != nil {
					return err
				}
			}

			bridge := &supervisorBridge{}
			srv, err := proxy.NewServer(caMgr, proxy.Options{
				Paths:          paths,
				PreferredPort:  opts.port,
				StrictPort:     strictPort,
				Upstream:       upCfg,
				Resolver:       netutil.NewDoHResolver(),
				VPNNotifier:    bridge,
				ControlHandler: bridge,
				TrafficCapture: capture,
			})
			if err != nil {
				return err
			}
			if err := srv.Start(cmd.Context()); err != nil {
				return err
			}
			defer srv.Close()

			sup := vpn.NewSupervisor(paths, srv.Upstream(), srv.Port(), nil, nil)
			bridge.sup.Store(sup)
			sup.Start(cmd.Context(), 200*time.Millisecond)
			defer sup.Stop()

			fmt.Printf("agyconnect proxy listening on 127.0.0.1:%d\n", srv.Port())
			<-cmd.Context().Done()
			return nil
		},
	}
	cmd.Flags().BoolVar(&strictPort, "strict-port", false, "Fail if preferred port is unavailable")
	cmd.Flags().StringVar(&upstreamRaw, "upstream", "", "Optional upstream proxy URL")
	cmd.Flags().BoolVar(&capture, "capture", true, "Record redacted Antigravity traffic to antigravity-traffic.jsonl")
	return cmd
}

func newWatchCmd(opts *rootOpts) *cobra.Command {
	var startProxy bool
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Run foreground Antigravity auto-attach watcher",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			exe, _ := os.Executable()
			appCtrl := &launcher.AppControllerAdapter{Paths: paths, PreferredPort: opts.port, ExePath: exe}
			acctMgr, _ := accounts.NewManager(paths, nil, nil, appCtrl)
			return launcher.RunWatch(cmd.Context(), launcher.WatchOptions{
				Paths:         paths,
				PreferredPort: opts.port,
				ExePath:       exe,
				StartProxy:    startProxy,
				OnAccountSync: func(c context.Context) {
					if acctMgr != nil {
						_, _, _ = acctMgr.AutoSaveActiveAccount(c)
					}
				},
				OnWebChannelRecovery: func(c context.Context) error {
					if acctMgr == nil {
						return fmt.Errorf("accounts manager unavailable")
					}
					return acctMgr.ReapplyActiveAccount(c, true)
				},
			})
		},
	}
	cmd.Flags().BoolVar(&startProxy, "start-proxy", true, "Ensure the local proxy daemon is running")
	return cmd
}

func newUpCmd(opts *rootOpts) *cobra.Command {
	var launchApp bool
	var enableSvc bool

	cmd := &cobra.Command{
		Use:   "up",
		Short: "Start the background proxy daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			exe, _ := os.Executable()
			port, err := launcher.StartProxyDaemon(cmd.Context(), paths, opts.port, exe)
			if err != nil {
				return err
			}
			launcher.EnsureAgyShimAuto(paths, exe)
			fmt.Printf("Proxy running on 127.0.0.1:%d\n", port)
			if enableSvc {
				if err := launcher.EnableService(paths, exe); err != nil {
					return err
				}
				fmt.Println("Auto-start service enabled.")
			}
			if launchApp {
				unlock, lErr := accounts.AcquireSwitchLock(cmd.Context(), paths.AccountsDir())
				if lErr != nil {
					return lErr
				}
				defer unlock()
				ctrl := &launcher.AppControllerAdapter{Paths: paths, PreferredPort: port, ExePath: exe}
				if err := ctrl.Relaunch(true); err != nil {
					return err
				}
				fmt.Println("Antigravity launched with proxy attached.")
			}
			updater.MaybePrintCLIStarHint(paths, cmd.ErrOrStderr(), time.Now())
			return nil
		},
	}
	cmd.Flags().BoolVar(&launchApp, "launch", false, "Launch Antigravity attached to the proxy")
	cmd.Flags().BoolVar(&enableSvc, "service", false, "Enable OS auto-start service")
	return cmd
}

func newDownCmd(opts *rootOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "down",
		Short: "Stop proxy, watcher, and managed VPN tunnels",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			_ = launcher.SetProxyPaused(paths, true)
			if err := launcher.StopProxyDaemon(paths, opts.port); err != nil {
				return err
			}
			fmt.Println("Proxy and VPN stopped.")
			return nil
		},
	}
}

func newStatusCmd(opts *rootOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show proxy, VPN, service, and account status",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			port := launcher.FindHealthyPort(opts.port, paths, true)
			rt, _ := vpn.LoadVPNRuntime(paths)
			svc := launcher.ServiceStatus(paths)
			shimSt := launcher.ShimStatus(paths)
			acctMgr, _ := accounts.NewManager(paths, nil, nil, nil)
			var email string
			if acctMgr != nil {
				st, _ := acctMgr.GetActiveStatus()
				email = st.Email
			}
			fmt.Printf("Proxy   : running=%v port=%d\n", port > 0, port)
			fmt.Printf("VPN     : %s (%s)\n", rt.Status, rt.ServerName)
			fmt.Printf("Service : %s installed=%v enabled=%v\n", svc.Kind, svc.Installed, svc.Enabled)
			fmt.Printf("CLI Shim: installed=%v in_path=%v\n", shimSt.Installed, shimSt.InPath)
			fmt.Printf("Account : %s\n", email)
			return nil
		},
	}
}

func newDoctorCmd(opts *rootOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Run system diagnostics",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			for _, d := range launcher.RunDiagnostics(paths, opts.port) {
				state := "OK"
				if !d.OK {
					state = d.Code
				}
				fmt.Printf("[%s] %-16s %s\n", state, d.Name, d.Summary)
			}
			return nil
		},
	}
}

func newCheckIPCmd(opts *rootOpts) *cobra.Command {
	var proxyRaw string
	cmd := &cobra.Command{
		Use:   "check-ip",
		Short: "Probe Google reachability, Antigravity endpoints, and exit geo",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			if proxyRaw == "" {
				proxyRaw = vpn.GetActiveProxyURL(paths)
			}
			var proxyCfg *netutil.ProxyConfig
			if proxyRaw != "" {
				proxyCfg, err = netutil.ParseProxyURL(proxyRaw)
				if err != nil {
					return err
				}
			}
			res := checker.CheckConnection(cmd.Context(), proxyCfg, checker.ScanOptions{Timeout: 10 * time.Second})
			b, _ := json.MarshalIndent(res, "", "  ")
			fmt.Println(string(b))
			return nil
		},
	}
	cmd.Flags().StringVar(&proxyRaw, "proxy", "", "Proxy URL to probe through")
	return cmd
}

func newInstallXrayCmd(opts *rootOpts) *cobra.Command {
	var proxyRaw string
	cmd := &cobra.Command{
		Use:   "install-xray",
		Short: "Download and verify official Xray-core binary",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			var proxyCfg *netutil.ProxyConfig
			if proxyRaw != "" {
				proxyCfg, err = netutil.ParseProxyURL(proxyRaw)
				if err != nil {
					return err
				}
			}
			p, err := checker.InstallXray(cmd.Context(), paths, proxyCfg, "")
			if err != nil {
				return err
			}
			fmt.Printf("Installed Xray: %s\n", p)
			return nil
		},
	}
	cmd.Flags().StringVar(&proxyRaw, "proxy", "", "Optional proxy URL for download")
	return cmd
}

func newUpdateCmd(opts *rootOpts) *cobra.Command {
	var apply bool
	var proxyRaw string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Check for and optionally apply AgyConnect updates",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			var proxyCfg *netutil.ProxyConfig
			if proxyRaw != "" {
				proxyCfg, err = netutil.ParseProxyURL(proxyRaw)
				if err != nil {
					return err
				}
			}
			info := updater.CheckForUpdates(cmd.Context(), updater.CheckOptions{Paths: paths, Proxy: proxyCfg, Force: true})
			b, _ := json.MarshalIndent(info, "", "  ")
			fmt.Println(string(b))
			if apply && info.UpdateAvailable && info.AssetURL != "" {
				exe, _ := os.Executable()
				if err := updater.ApplyBinaryUpdate(cmd.Context(), updater.ApplyOptions{
					Paths:             paths,
					AssetURL:          info.AssetURL,
					ChecksumURL:       info.ChecksumURL,
					AssetName:         info.AssetName,
					CurrentExe:        exe,
					TargetVersion:     info.Latest,
					Channel:           info.Channel,
					ExpectedSHA256:    info.ExpectedSHA256,
					ExpectedSizeBytes: info.SizeBytes,
					Format:            info.Format,
					ManifestRaw:       info.ManifestRaw,
					ManifestSig:       info.ManifestSig,
					Proxy:             proxyCfg,
					RunSelfTest:       true,
				}); err != nil {
					return err
				}
				launcher.EnsureAgyShimAuto(paths, exe)
				fmt.Println("Update applied successfully.")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "Download and apply update if available")
	cmd.Flags().StringVar(&proxyRaw, "proxy", "", "Optional proxy URL")
	return cmd
}

type supervisorBridge struct {
	sup atomic.Pointer[vpn.Supervisor]
}

func (b *supervisorBridge) NoteSuccess() {
	if s := b.sup.Load(); s != nil {
		s.NoteSuccess()
	}
}
func (b *supervisorBridge) NoteSuccessGen(gen uint64) {
	if s := b.sup.Load(); s != nil {
		s.NoteSuccessGen(gen)
	}
}
func (b *supervisorBridge) NoteFailure(reason string) {
	if s := b.sup.Load(); s != nil {
		s.NoteFailure(reason)
	}
}
func (b *supervisorBridge) NoteFailureGen(gen uint64, reason string) {
	if s := b.sup.Load(); s != nil {
		s.NoteFailureGen(gen, reason)
	}
}
func (b *supervisorBridge) NoteBlocked(reason string) {
	if s := b.sup.Load(); s != nil {
		s.NoteBlocked(reason)
	}
}
func (b *supervisorBridge) NoteBlockedGen(gen uint64, reason string) {
	if s := b.sup.Load(); s != nil {
		s.NoteBlockedGen(gen, reason)
	}
}
func (b *supervisorBridge) VPNStatus() any {
	if s := b.sup.Load(); s != nil {
		return s.VPNStatus()
	}
	return map[string]any{"status": "starting"}
}
func (b *supervisorBridge) VPNReload() any {
	if s := b.sup.Load(); s != nil {
		return s.VPNReload()
	}
	return map[string]any{"status": "starting"}
}
