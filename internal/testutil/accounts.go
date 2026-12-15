// Package testutil provides fixtures shared by the account, API and CLI tests.
package testutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
)

// RunWithIsolatedAccounts prevents default managers in tests from reaching
// the developer's credentials. A temporary home alone cannot isolate Keychain.
func RunWithIsolatedAccounts(m *testing.M) {
	keyring.MockInitWithError(errors.New("OS keyring disabled in tests: inject a test keyring"))
	home, err := os.MkdirTemp("", "agy-test-home-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(home)
	for key, path := range map[string]string{
		"AGY_HOME":      home,
		"AGY_PROXY_DIR": filepath.Join(home, ".config", "agy-proxy"),
		"APPDATA":       filepath.Join(home, "AppData", "Roaming"),
	} {
		if err := os.Setenv(key, path); err != nil {
			panic(err)
		}
	}
	m.Run()
}
