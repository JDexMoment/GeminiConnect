//go:build !windows

package cli

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

var syscallExecFn = syscall.Exec

func execRealAgy(realAgy string, args, env []string) (int, error) {
	argv := make([]string, 0, len(args)+1)
	argv = append(argv, realAgy)
	argv = append(argv, args...)

	err := syscallExecFn(realAgy, argv, env)
	if err == nil {
		return 0, nil
	}
	// Fallback to subprocess execution if syscall.Exec is unsupported in an environment.
	cmd := exec.Command(realAgy, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = env
	if runErr := cmd.Run(); runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			return ee.ExitCode(), nil
		}
		return 1, runErr
	}
	return 0, nil
}
