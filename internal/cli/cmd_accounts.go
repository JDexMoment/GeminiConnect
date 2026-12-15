package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/javadSharifi/AgyConnect/v2/internal/accounts"
	"github.com/javadSharifi/AgyConnect/v2/internal/config"
	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/javadSharifi/AgyConnect/v2/internal/netutil"
	"github.com/javadSharifi/AgyConnect/v2/internal/vpn"
	"github.com/spf13/cobra"
)

func newAccountCmd(opts *rootOpts) *cobra.Command {
	acctCmd := &cobra.Command{Use: "account", Short: "Manage saved Antigravity accounts"}

	makeMgr := func() (*accounts.Manager, error) {
		paths, err := resolvePaths(opts)
		if err != nil {
			return nil, err
		}
		exe, _ := os.Executable()
		ctrl := &launcher.AppControllerAdapter{Paths: paths, PreferredPort: opts.port, ExePath: exe}
		return accounts.NewManager(paths, nil, nil, ctrl)
	}

	acctCmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List saved accounts and active session",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			mgr, err := makeMgr()
			if err != nil {
				return err
			}
			qCtx, cancel := context.WithTimeout(cmd.Context(), 8*time.Second)
			qClient := newQuotaClientForPaths(paths)
			if qClient.HTTP != nil {
				defer qClient.HTTP.CloseIdleConnections()
			}
			active, list, err := mgr.RefreshStaleQuotas(qCtx, qClient, 60*time.Second)
			cancel()
			if err != nil {
				active, list, err = mgr.ListAccounts()
				if err != nil {
					return err
				}
			}
			fmt.Printf("Active: signed_in=%v email=%q profile=%q", active.SignedIn, active.Email, active.ProfileName)
			if summary := formatCompactQuota(active.Quota); summary != "" {
				fmt.Printf("  [%s]", summary)
			}
			fmt.Println()
			for _, a := range list {
				mark := " "
				if a.Active {
					mark = "*"
				}
				qStr := formatCompactQuota(a.Quota)
				if qStr != "" {
					fmt.Printf(" %s %-20s %-30s [%s]\n", mark, a.Name, a.Email, qStr)
				} else {
					fmt.Printf(" %s %-20s %s\n", mark, a.Name, a.Email)
				}
			}
			return nil
		},
	})

	acctCmd.AddCommand(&cobra.Command{
		Use:   "save [name]",
		Short: "Save the active Antigravity session",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := makeMgr()
			if err != nil {
				return err
			}
			name := ""
			if len(args) > 0 {
				name = args[0]
			}
			prof, err := mgr.SaveCurrentAccount(cmd.Context(), name)
			if err != nil {
				return err
			}
			fmt.Printf("Saved profile %q (%s)\n", prof.Name, prof.Email)
			return nil
		},
	})

	var noRestart bool
	swCmd := &cobra.Command{
		Use:   "switch <name>",
		Short: "Switch to a saved account profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := makeMgr()
			if err != nil {
				return err
			}
			res, err := mgr.SwitchAccount(cmd.Context(), args[0], !noRestart, true)
			if err != nil {
				return err
			}
			fmt.Printf("Switched to %q (%s, restarted=%v)\n", res.SwitchedTo, res.Email, res.Restarted)
			if res.Warning != "" {
				fmt.Fprintf(os.Stderr, "Warning: %s\n", res.Warning)
			}
			return nil
		},
	}
	swCmd.Flags().BoolVar(&noRestart, "no-restart", false, "Switch only if Antigravity is already closed")
	acctCmd.AddCommand(swCmd)

	acctCmd.AddCommand(&cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a saved account profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := makeMgr()
			if err != nil {
				return err
			}
			if err := mgr.DeleteAccount(args[0]); err != nil {
				return err
			}
			fmt.Printf("Deleted profile %q\n", args[0])
			return nil
		},
	})

	acctCmd.AddCommand(&cobra.Command{
		Use:   "doctor",
		Short: "Check credential stores for identity conflicts",
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := makeMgr()
			if err != nil {
				return err
			}
			rep, err := mgr.DoctorAccounts()
			if err != nil {
				return err
			}
			fmt.Printf("Healthy: %v\n", rep.Healthy)
			for _, c := range rep.Conflicts {
				fmt.Printf("  CONFLICT: %s\n", c)
			}
			for _, id := range rep.Identities {
				fmt.Printf("  %-28s email=%-25s token=%v\n", id.Store, id.Email, id.HasToken)
			}
			return nil
		},
	})

	var quotaJSON bool
	quotaCmd := &cobra.Command{
		Use:   "quota [name]",
		Short: "Fetch remaining credit/quota for saved accounts",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			exe, _ := os.Executable()
			ctrl := &launcher.AppControllerAdapter{Paths: paths, PreferredPort: opts.port, ExePath: exe}
			mgr, err := accounts.NewManager(paths, nil, nil, ctrl)
			if err != nil {
				return err
			}
			client := newQuotaClientForPaths(paths)
			if client.HTTP != nil {
				defer client.HTTP.CloseIdleConnections()
			}

			if len(args) == 1 {
				snap, err := mgr.RefreshAccountQuota(cmd.Context(), client, args[0])
				if err != nil {
					return err
				}
				if quotaJSON {
					b, _ := json.MarshalIndent(snap, "", "  ")
					fmt.Println(string(b))
					return nil
				}
				printQuotaSnapshot(args[0], snap)
				return nil
			}

			active, summaries, err := mgr.RefreshAllQuotas(cmd.Context(), client)
			if err != nil {
				return err
			}
			if quotaJSON {
				b, _ := json.MarshalIndent(map[string]any{"active": active, "accounts": summaries}, "", "  ")
				fmt.Println(string(b))
				return nil
			}
			if len(summaries) == 0 && active.SignedIn {
				printQuotaSnapshot(active.Email, active.Quota)
				return nil
			}
			for _, a := range summaries {
				label := a.Name
				if a.Active {
					label = "* " + label
				}
				printQuotaSnapshot(label, a.Quota)
			}
			return nil
		},
	}
	quotaCmd.Flags().BoolVar(&quotaJSON, "json", false, "Output quota as JSON")
	acctCmd.AddCommand(quotaCmd)

	return acctCmd
}

func newQuotaClientForPaths(paths *config.Paths) *accounts.QuotaClient {
	var httpClient *http.Client
	if raw := vpn.GetActiveProxyURL(paths); raw != "" {
		if proxyCfg, err := netutil.ParseProxyURL(raw); err == nil && proxyCfg != nil {
			httpClient = netutil.NewHTTPClient(proxyCfg, 15*time.Second, nil)
		}
	}
	if httpClient == nil {
		httpClient = netutil.NewHTTPClient(nil, 15*time.Second, nil)
	}
	return accounts.NewQuotaClient(httpClient)
}

func formatCompactQuota(q *accounts.QuotaSnapshot) string {
	if q == nil {
		return ""
	}
	if q.ReauthReq {
		return "re-login required"
	}
	if q.Error != "" && len(q.Groups) == 0 {
		return "error"
	}
	var parts []string
	if q.Tier != nil && q.Tier.Name != "" {
		parts = append(parts, q.Tier.Name)
	}
	for _, g := range q.Groups {
		label := g.Name
		switch g.ID {
		case "gemini":
			label = "Gem"
		case "third_party":
			label = "C/G"
		case "argon":
			label = "Argon"
		}
		if len(g.Buckets) > 0 {
			var bParts []string
			for _, b := range g.Buckets {
				win := b.Window
				if win == "weekly" {
					win = "wk"
				}
				if win != "" {
					bParts = append(bParts, fmt.Sprintf("%s:%d%%", win, b.RemainingPercent))
				} else {
					bParts = append(bParts, fmt.Sprintf("%d%%", b.RemainingPercent))
				}
			}
			parts = append(parts, fmt.Sprintf("%s %s", label, strings.Join(bParts, "/")))
		}
	}
	if q.RefreshError != "" {
		parts = append(parts, "! cached (refresh failed)")
	}
	if q.VerificationWarning {
		parts = append(parts, "! verify account (no weekly limit)")
	}
	return strings.Join(parts, " · ")
}

func printQuotaSnapshot(label string, snap *accounts.QuotaSnapshot) {
	if snap == nil {
		fmt.Printf("%-20s no quota data\n", label)
		return
	}
	tier := ""
	if snap.Tier != nil && snap.Tier.Name != "" {
		tier = " [" + snap.Tier.Name + "]"
	}
	if snap.Error != "" {
		fmt.Printf("%-20s%s ERROR: %s\n", label, tier, snap.Error)
		return
	}
	fmt.Printf("%-20s%s\n", label, tier)
	for _, g := range snap.Groups {
		for _, b := range g.Buckets {
			fmt.Printf("  %-14s %-8s %3d%% remaining (reset: %s)\n", g.Name, b.Window, b.RemainingPercent, b.ResetAt)
		}
	}
	if snap.VerificationWarning {
		fmt.Printf("  ! Warning: no weekly limit detected — account likely requires verification\n")
	}
	if snap.RefreshError != "" {
		fmt.Printf("  ! Cached snapshot (%s); refresh failed: %s\n", snap.ObservedAt, snap.RefreshError)
	}
}
