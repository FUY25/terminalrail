package wrapper

import (
	"bytes"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"terminalrail/internal/app"
)

func LaunchSession(tool, task, cwd string) error {
	binaryPath, err := app.ExecutablePath()
	if err != nil {
		return err
	}

	command := buildLaunchCommand(binaryPath, tool, task, cwd)
	script := []string{
		`tell application "Terminal" to activate`,
		fmt.Sprintf(`tell application "Terminal" to do script "%s"`, escapeAppleScriptString(command)),
	}

	args := []string{}
	for _, line := range script {
		args = append(args, "-e", line)
	}

	cmd := exec.Command("osascript", args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("launch terminal session: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func FocusWindow(windowID int) error {
	if windowID == 0 {
		return fmt.Errorf("missing terminal window id")
	}

	cmd := exec.Command("osascript",
		"-e", `tell application "Terminal" to activate`,
		"-e", fmt.Sprintf(`tell application "Terminal" to set index of window id %d to 1`, windowID),
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("focus terminal window %d: %w: %s", windowID, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func Notify(title, body string) error {
	title = sanitizeAppleScriptText(title)
	body = sanitizeAppleScriptText(body)

	cmd := exec.Command("osascript",
		"-e", fmt.Sprintf(`display notification "%s" with title "%s"`, escapeAppleScriptString(body), escapeAppleScriptString(title)),
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("display notification: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func FrontWindowID() (int, error) {
	cmd := exec.Command("osascript", "-e", `tell application "Terminal" to get id of front window`)
	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("read front terminal window id: %w", err)
	}

	value, err := strconv.Atoi(strings.TrimSpace(string(output)))
	if err != nil {
		return 0, fmt.Errorf("parse front terminal window id: %w", err)
	}
	return value, nil
}

func FetchPeek(paths app.Paths, sessionID string, limit int) (string, error) {
	conn, err := net.DialTimeout("unix", app.PeekSocketPath(paths, sessionID), 2*time.Second)
	if err != nil {
		return "", fmt.Errorf("connect to peek socket: %w", err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	var buffer bytes.Buffer
	if _, err := buffer.ReadFrom(conn); err != nil {
		return "", fmt.Errorf("read peek output: %w", err)
	}

	lines := strings.Split(strings.TrimRight(buffer.String(), "\n"), "\n")
	if limit > 0 && len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return strings.Join(lines, "\n"), nil
}

func buildLaunchCommand(binaryPath, tool, task, cwd string) string {
	sanitizedTask := sanitizeAppleScriptText(task)
	sanitizedCWD := sanitizeAppleScriptText(cwd)

	parts := []string{
		"cd", shellQuote(sanitizedCWD), "&&",
		"exec", shellQuote(binaryPath),
		"_exec",
		"--tool", shellQuote(tool),
		"--cwd", shellQuote(sanitizedCWD),
	}

	if sanitizedTask != "" {
		parts = append(parts, "--task", shellQuote(sanitizedTask))
	}

	return strings.Join(parts, " ")
}

func sanitizeAppleScriptText(input string) string {
	var builder strings.Builder
	builder.Grow(len(input))
	for _, r := range input {
		if r < 32 && r != '\t' {
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func escapeAppleScriptString(input string) string {
	input = strings.ReplaceAll(input, `\`, `\\`)
	input = strings.ReplaceAll(input, `"`, `\"`)
	return input
}

func shellQuote(input string) string {
	if input == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(input, "'", `'\''`) + "'"
}
