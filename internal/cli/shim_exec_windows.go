//go:build windows

package cli

import (
	"errors"
	"os"
	"os/exec"
)

func execRealAgy(realAgy string, args, env []string) (int, error) {
	cmd := exec.Command(realAgy, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = env
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}
