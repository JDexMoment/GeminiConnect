//go:build linux

package launcher

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ListOverlappingInstancePIDs returns PIDs of other running persistent AgyConnect instances on Linux
// (default UI, web, menu, proxy, watch), excluding short-lived CLI commands such as exec or shim.
func ListOverlappingInstancePIDs() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	self := os.Getpid()
	exeReal, exeBase := selfExecutableNames()
	var pids []int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || pid == self {
			continue
		}
		procExe, _ := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		procExe = strings.TrimSuffix(procExe, " (deleted)")

		commBytes, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		comm := strings.TrimSpace(string(commBytes))

		if !isSelfBinaryPath(procExe, exeReal, exeBase) && !isSelfBinaryPath(comm, exeReal, exeBase) {
			continue
		}
		rawCmd, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil || len(rawCmd) == 0 {
			continue
		}
		parts := strings.Split(strings.TrimRight(string(rawCmd), "\x00"), "\x00")
		if len(parts) == 0 {
			continue
		}
		// Exclude transparent `agy` shim invocations (which symlink to `agyconnect`).
		invBase := strings.TrimSuffix(strings.ToLower(filepath.Base(strings.TrimSpace(parts[0]))), ".exe")
		if invBase == "agy" {
			continue
		}
		if isPersistentAgyConnectArgs(parts[1:]) {
			pids = append(pids, pid)
		}
	}
	return pids
}

// ListSelfBinaryPIDs returns PIDs of all other running AgyConnect processes on Linux.
func ListSelfBinaryPIDs() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	self := os.Getpid()
	exeReal, exeBase := selfExecutableNames()
	var pids []int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || pid == self {
			continue
		}
		procExe, _ := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		procExe = strings.TrimSuffix(procExe, " (deleted)")
		procExeBase := filepath.Base(procExe)

		commBytes, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		comm := strings.TrimSpace(string(commBytes))

		if procExeBase == "agyconnect" ||
			comm == "agyconnect" ||
			(exeReal != "" && procExe == exeReal) ||
			(exeBase != "" && (procExeBase == exeBase || comm == exeBase)) {
			pids = append(pids, pid)
		}
	}
	return pids
}
