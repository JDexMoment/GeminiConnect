package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/spf13/cobra"
)

func newServiceCmd(opts *rootOpts) *cobra.Command {
	var jsonOut bool

	cmd := &cobra.Command{
		Use:   "service",
		Short: "Manage OS auto-start background service (disabled by default)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServiceStatus(opts, jsonOut)
		},
	}
	cmd.PersistentFlags().BoolVar(&jsonOut, "json", false, "Output status as JSON")

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show OS auto-start service status",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServiceStatus(opts, jsonOut)
		},
	}

	enableCmd := &cobra.Command{
		Use:   "enable",
		Short: "Enable OS auto-start service on system boot/login",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			if err := launcher.EnableService(paths, exe); err != nil {
				return err
			}
			launcher.EnsureAgyShimAuto(paths, exe)
			svc := launcher.ServiceStatus(paths)
			fmt.Printf("Auto-start service enabled (%s).\n", svc.Kind)
			return nil
		},
	}

	disableCmd := &cobra.Command{
		Use:   "disable",
		Short: "Disable OS auto-start service",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			if err := launcher.DisableService(paths); err != nil {
				return err
			}
			svc := launcher.ServiceStatus(paths)
			fmt.Printf("Auto-start service disabled (%s).\n", svc.Kind)
			return nil
		},
	}

	cmd.AddCommand(statusCmd, enableCmd, disableCmd)
	return cmd
}

func runServiceStatus(opts *rootOpts, jsonOut bool) error {
	paths, err := resolvePaths(opts)
	if err != nil {
		return err
	}
	svc := launcher.ServiceStatus(paths)
	if jsonOut {
		b, err := json.MarshalIndent(svc, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("Service : %s installed=%v enabled=%v\n", svc.Kind, svc.Installed, svc.Enabled)
	return nil
}
