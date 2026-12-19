package api

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

const (
	opKindVPN         = "vpn_op"
	opKindVPNScan     = "vpn_scan"
	opKindXrayInstall = "xray_install"
	opKindAccount     = "account_op"
	opKindUnlock      = "unlock_op"
)

const (
	updateStateIdle           = "idle"
	updateStateChecking       = "checking"
	updateStateDownloading    = "downloading"
	updateStateStaging        = "staging"
	updateStateValidating     = "validating"
	updateStateApplying       = "applying"
	updateStateRestartPending = "restart_pending"
	updateStateRestarting     = "restarting"
	updateStateCompleted      = "completed"
	updateStateFailed         = "failed"
	updateStateCancelled      = "cancelled"
)

var errRestartReserved = errors.New("application update restart in progress; operation rejected")

// opCoordinator serializes conflicting operations (VPN, scan, Xray install, account ops)
// against update restart reservations using atomic reference counting.
//
// Lock ordering (strictly enforced to prevent deadlocks):
//  1. s.updateMu (may call opCoordinator methods, NEVER the reverse)
//  2. opCoordinator.mu (leaf lock; never acquires any other lock)
//  3. s.vpnOpMu, s.xrayMu, s.scanJob.mu (acquired only after BeginOp succeeds; never call opCoordinator while held)
type opCoordinator struct {
	mu              sync.Mutex
	activeOps       map[string]int
	restartReserved bool
	restartOwner    string
}

func newOpCoordinator() *opCoordinator {
	return &opCoordinator{
		activeOps: make(map[string]int),
	}
}

// BeginOp atomically reserves an active slot for kind unless an update restart is reserved.
// Callers must invoke the returned release function when the operation finishes.
func (c *opCoordinator) BeginOp(kind string) (func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.restartReserved {
		return nil, errRestartReserved
	}
	c.activeOps[kind]++
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			if c.activeOps[kind] > 0 {
				c.activeOps[kind]--
			}
			c.mu.Unlock()
		})
	}, nil
}

// TryReserveRestart atomically checks that no conflicting operations are active (via activeOps
// and extraBusyCheck) and acquires an exclusive restart reservation for opID, blocking any new
// conflicting operations from starting.
func (c *opCoordinator) TryReserveRestart(opID string, extraBusyCheck func() string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.restartReserved {
		return errRestartReserved
	}
	for _, kind := range []string{opKindVPNScan, opKindXrayInstall, opKindVPN, opKindAccount, opKindUnlock} {
		if c.activeOps[kind] > 0 {
			return fmt.Errorf("cannot restart while %s is active", kind)
		}
	}
	if extraBusyCheck != nil {
		if reason := extraBusyCheck(); reason != "" {
			return fmt.Errorf("cannot restart while %s is active", reason)
		}
	}
	c.restartReserved = true
	c.restartOwner = opID
	return nil
}

// ReleaseRestartReservation releases the restart reservation held by opID.
func (c *opCoordinator) ReleaseRestartReservation(opID string) {
	c.mu.Lock()
	if c.restartReserved && (opID == "" || c.restartOwner == opID) {
		c.restartReserved = false
		c.restartOwner = ""
	}
	c.mu.Unlock()
}

// updateOpStatus is the sanitized public view returned by /api/update/status and /api/update/cancel.
type updateOpStatus struct {
	OperationID       string `json:"operation_id,omitempty"`
	State             string `json:"state"`
	Stage             string `json:"stage,omitempty"`
	Version           string `json:"version,omitempty"`
	DownloadedBytes   int64  `json:"downloaded_bytes"`
	TotalBytes        int64  `json:"total_bytes"`
	Percent           int    `json:"percent"`
	SignatureVerified bool   `json:"signature_verified"`
	SHA256Verified    bool   `json:"sha256_verified"`
	Error             string `json:"error,omitempty"`
}

type updateOpRecord struct {
	status updateOpStatus
	cancel context.CancelFunc
}

func isTerminalUpdateState(state string) bool {
	switch state {
	case "", updateStateIdle, updateStateCompleted, updateStateFailed, updateStateCancelled:
		return true
	default:
		return false
	}
}

func isCancellableUpdateState(state string) bool {
	switch state {
	case updateStateChecking, updateStateDownloading, updateStateStaging:
		return true
	default:
		return false
	}
}
