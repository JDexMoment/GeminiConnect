package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"github.com/javadSharifi/AgyConnect/v2/internal/launcher"
	"github.com/spf13/cobra"
)

func newShimCmd(opts *rootOpts) *cobra.Command {
	var jsonOut bool

	cmd := &cobra.Command{
		Use:   "shim",
		Short: "Manage transparent 'agy' CLI PATH shim for automatic proxy injection",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runShimStatus(opts, jsonOut)
		},
	}
	cmd.PersistentFlags().BoolVar(&jsonOut, "json", false, "Output status as JSON")

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show agy CLI shim status",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runShimStatus(opts, jsonOut)
		},
	}

	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install transparent 'agy' CLI shim and prepend it to PATH",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			st, err := launcher.InstallAgyShim(paths, exe)
			if err != nil {
				return err
			}
			if jsonOut {
				return printShimJSON(st)
			}
			fmt.Printf("CLI Shim installed: %s\n", st.ShimPath)
			if st.RealAgyPath != "" {
				fmt.Printf("Real 'agy' CLI   : %s\n", st.RealAgyPath)
			} else {
				fmt.Println("Real 'agy' CLI   : not found yet (shim will activate once 'agy' is installed)")
			}
			if len(st.RCFiles) > 0 {
				fmt.Printf("Updated PATH in  : %v\n", st.RCFiles)
				if runtime.GOOS != "windows" {
					fmt.Println("Note: Open a new terminal (or reload your shell profile) for PATH changes to take effect.")
				}
			}
			return nil
		},
	}

	uninstallCmd := &cobra.Command{
		Use:     "uninstall",
		Aliases: []string{"remove"},
		Short:   "Remove transparent 'agy' CLI shim and restore PATH",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, err := resolvePaths(opts)
			if err != nil {
				return err
			}
			if err := launcher.UninstallAgyShim(paths); err != nil {
				return err
			}
			if jsonOut {
				return printShimJSON(launcher.ShimStatus(paths))
			}
			fmt.Println("CLI Shim removed and PATH restored.")
			return nil
		},
	}

	cmd.AddCommand(statusCmd, installCmd, uninstallCmd)
	return cmd
}

func runShimStatus(opts *rootOpts, jsonOut bool) error {
	paths, err := resolvePaths(opts)
	if err != nil {
		return err
	}
	st := launcher.ShimStatus(paths)
	if jsonOut {
		return printShimJSON(st)
	}
	fmt.Printf("CLI Shim : installed=%v in_path=%v disabled=%v\n", st.Installed, st.InPath, st.Disabled)
	fmt.Printf("Shim Path: %s\n", st.ShimPath)
	if st.RealAgyPath != "" {
		fmt.Printf("Real agy : %s\n", st.RealAgyPath)
	} else {
		fmt.Println("Real agy : not found")
	}
	return nil
}

func printShimJSON(st launcher.ShimStatusInfo) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}
