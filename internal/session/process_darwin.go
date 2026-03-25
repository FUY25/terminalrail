//go:build darwin

package session

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func processStartTime(pid int) (int64, error) {
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("read process start time for pid %d: %w", pid, err)
	}

	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return 0, nil
	}

	// Store a stable integer hash of the launch timestamp string for reuse checks.
	var total int64
	for _, b := range bytes.TrimSpace(output) {
		total = total*33 + int64(b)
	}
	return total, nil
}

func signalZero(pid int) error {
	return syscall.Kill(pid, 0)
}
