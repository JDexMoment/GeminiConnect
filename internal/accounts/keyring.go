package accounts

import (
	"encoding/base64"
	"errors"
	"os"
	"runtime"
	"strings"

	"github.com/zalando/go-keyring"
)

// KeyringStore abstracts OS keyring access for testability and headless fallback.
type KeyringStore interface {
	Kind() string
	Available() bool
	Read() (string, error)
	Write(secret string) error
	Delete() error
}

// DualKeyringStore optionally exposes Antigravity's unified session keyring entry
// alongside the legacy keyring slot.
type DualKeyringStore interface {
	KeyringStore
	ReadUnified() (string, error)
	WriteUnified(secret string) error
	DeleteUnified() error
}

// OSKeyring implements KeyringStore and DualKeyringStore using github.com/zalando/go-keyring.
type OSKeyring struct {
	Service        string
	Account        string
	UnifiedAccount string
}

// NewOSKeyring returns an OSKeyring configured for Antigravity's default service/account.
func NewOSKeyring() *OSKeyring {
	return &OSKeyring{
		Service:        KeyringService,
		Account:        KeyringAccount,
		UnifiedAccount: KeyringAccountUnified,
	}
}

// Kind returns the store identifier.
func (k *OSKeyring) Kind() string { return "os-keyring" }

// Available reports whether the OS keyring can be used in the current session.
func (k *OSKeyring) Available() bool {
	if runtime.GOOS == "linux" {
		return os.Getenv("DBUS_SESSION_BUS_ADDRESS") != ""
	}
	return true
}

// normalizeKeyringSecret strips any GoKeyringPrefix ("go-keyring-base64:") layers
// because zalando/go-keyring on macOS automatically base64-encodes values on Set()
// and decodes one layer on Get(). Passing an already-prefixed string to Set() would
// double-encode it and break Antigravity's JSON parsing on launch.
func normalizeKeyringSecret(secret string) string {
	s := strings.TrimSpace(secret)
	for i := 0; i < 3 && strings.HasPrefix(s, GoKeyringPrefix); i++ {
		dec, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, GoKeyringPrefix))
		if err != nil {
			break
		}
		s = strings.TrimSpace(string(dec))
	}
	return s
}

func (k *OSKeyring) readAccount(acct string) (string, error) {
	if !k.Available() {
		return "", nil
	}
	val, err := keyring.Get(k.service(), acct)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return normalizeKeyringSecret(val), nil
}

func (k *OSKeyring) writeAccount(acct, secret string) error {
	if !k.Available() {
		return errors.New("os keyring unavailable in headless session")
	}
	return keyring.Set(k.service(), acct, normalizeKeyringSecret(secret))
}

func (k *OSKeyring) deleteAccount(acct string) error {
	if !k.Available() {
		return nil
	}
	err := keyring.Delete(k.service(), acct)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// Read retrieves the legacy secret from the OS keyring, returning ("", nil) if not found.
func (k *OSKeyring) Read() (string, error) { return k.readAccount(k.account()) }

// Write stores secret in the legacy OS keyring entry.
func (k *OSKeyring) Write(secret string) error { return k.writeAccount(k.account(), secret) }

// Delete removes the legacy secret from the OS keyring, ignoring not-found errors.
func (k *OSKeyring) Delete() error { return k.deleteAccount(k.account()) }

// ReadUnified retrieves the unified session secret from the OS keyring, returning ("", nil) if not found.
func (k *OSKeyring) ReadUnified() (string, error) { return k.readAccount(k.unifiedAccount()) }

// WriteUnified stores secret in the unified OS keyring entry.
func (k *OSKeyring) WriteUnified(secret string) error {
	return k.writeAccount(k.unifiedAccount(), secret)
}

// DeleteUnified removes the unified session secret from the OS keyring, ignoring not-found errors.
func (k *OSKeyring) DeleteUnified() error { return k.deleteAccount(k.unifiedAccount()) }

func (k *OSKeyring) service() string {
	if k.Service != "" {
		return k.Service
	}
	return KeyringService
}

func (k *OSKeyring) account() string {
	if k.Account != "" {
		return k.Account
	}
	return KeyringAccount
}

func (k *OSKeyring) unifiedAccount() string {
	if k.UnifiedAccount != "" {
		return k.UnifiedAccount
	}
	return KeyringAccountUnified
}
