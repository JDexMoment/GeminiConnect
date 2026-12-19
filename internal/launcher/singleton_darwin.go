//go:build darwin

package launcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ListOverlappingInstancePIDs returns PIDs of other running persistent AgyConnect instances on macOS
// (default UI, web, menu, proxy, watch), excluding short-lived CLI commands such as exec or shim.
func ListOverlappingInstancePIDs() []int {
	out, err := exec.Command("ps", "-axo", "pid=,comm=").Output()
	if err != nil {
		return nil
	}
	self := os.Getpid()
	exeReal, exeBase := selfExecutableNames()
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		sp := strings.IndexAny(trimmed, " \t")
		if sp <= 0 {
			continue
		}
		pid, err := strconv.Atoi(trimmed[:sp])
		if err != nil || pid <= 0 || pid == self {
			continue
		}
		comm := strings.TrimSpace(trimmed[sp+1:])
		if !isSelfBinaryPath(comm, exeReal, exeBase) {
			continue
		}
		cmdOut, cmdErr := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
		if cmdErr != nil {
			continue
		}
		args := extractArgsAfterExe(string(cmdOut), comm)
		if isPersistentAgyConnectArgs(args) {
			pids = append(pids, pid)
		}
	}
	return pids
}

// ListSelfBinaryPIDs returns PIDs of all other running AgyConnect processes on macOS.
func ListSelfBinaryPIDs() []int {
	out, err := exec.Command("ps", "-axo", "pid=,comm=").Output()
	if err != nil {
		return nil
	}
	self := os.Getpid()
	exeReal, exeBase := selfExecutableNames()
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 || pid == self {
			continue
		}
		comm := strings.TrimSpace(strings.Join(fields[1:], " "))
		base := filepath.Base(comm)
		if base == "agyconnect" ||
			(exeReal != "" && comm == exeReal) ||
			(exeBase != "" && base == exeBase) {
			pids = append(pids, pid)
		}
	}
	return pids
}
