package wrapper

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"terminalrail/internal/app"
	"terminalrail/internal/session"
)

type windowBounds struct {
	Left   int
	Top    int
	Right  int
	Bottom int
}

func (b windowBounds) args(role string) []string {
	return []string{
		strconv.Itoa(b.Left),
		strconv.Itoa(b.Top),
		strconv.Itoa(b.Right),
		strconv.Itoa(b.Bottom),
		role,
	}
}

func LaunchSession(tool, task, cwd string) error {
	binaryPath, err := app.ExecutablePath()
	if err != nil {
		return err
	}

	paths, err := app.ResolvePaths()
	if err != nil {
		return err
	}

	launchedRail, err := ensureRail(paths, binaryPath, cwd)
	if err != nil {
		return err
	}
	if launchedRail {
		time.Sleep(700 * time.Millisecond)
	}

	command := buildLaunchCommand(binaryPath, tool, task, cwd)
	windowID, err := launchTerminalCommand(command)
	if err != nil {
		return err
	}

	return positionSessionWindow(windowID)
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

func ensureRail(paths app.Paths, binaryPath, cwd string) (bool, error) {
	state, err := app.ReadRailState(paths)
	if err == nil {
		alive, aliveErr := railStateAlive(state)
		if aliveErr != nil {
			return false, aliveErr
		}
		if alive {
			if err := positionRailWindow(state.WindowID); err != nil {
				return false, err
			}
			return false, nil
		}
		_ = app.ClearRailState(paths, 0)
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	railCommand := buildRailCommand(binaryPath, cwd)
	windowID, err := launchTerminalCommand(railCommand)
	if err != nil {
		return false, fmt.Errorf("launch rail window: %w", err)
	}
	if err := positionRailWindow(windowID); err != nil {
		return false, err
	}
	return true, nil
}

func positionRailWindow(windowID int) error {
	if windowID == 0 {
		return nil
	}
	return positionWindow(windowID, "rail")
}

func positionSessionWindow(windowID int) error {
	if windowID == 0 {
		return nil
	}
	return positionWindow(windowID, "session")
}

func positionWindow(windowID int, role string) error {
	current, err := terminalWindowBounds(windowID)
	if err != nil {
		return err
	}

	target, err := computeWindowBounds(current, role)
	if err != nil {
		return err
	}

	return setTerminalWindowBounds(windowID, target)
}

func railStateAlive(state app.RailState) (bool, error) {
	if state.PID <= 0 {
		return false, nil
	}
	if _, err := os.FindProcess(state.PID); err != nil {
		return false, nil
	}
	if err := syscall.Kill(state.PID, 0); err != nil {
		return false, nil
	}
	if state.ProcessStartTime == 0 {
		return true, nil
	}
	start, err := session.ProcessStartTime(state.PID)
	if err != nil {
		return false, err
	}
	return start == state.ProcessStartTime, nil
}

func launchTerminalCommand(command string) (int, error) {
	result, err := runAppleScriptResult([]string{
		`tell application "Terminal" to activate`,
		fmt.Sprintf(`tell application "Terminal" to do script "%s"`, escapeAppleScriptString(command)),
		`tell application "Terminal" to get id of front window`,
	})
	if err != nil {
		return 0, err
	}

	windowID, err := strconv.Atoi(strings.TrimSpace(result))
	if err != nil {
		return 0, fmt.Errorf("parse launched terminal window id: %w", err)
	}
	return windowID, nil
}

func terminalWindowBounds(windowID int) (windowBounds, error) {
	result, err := runAppleScriptResult([]string{
		fmt.Sprintf(`tell application "Terminal" to get bounds of window id %d`, windowID),
	})
	if err != nil {
		return windowBounds{}, err
	}

	parts := strings.Split(result, ",")
	if len(parts) != 4 {
		return windowBounds{}, fmt.Errorf("unexpected window bounds format: %q", result)
	}

	values := [4]int{}
	for i := range parts {
		value, convErr := strconv.Atoi(strings.TrimSpace(parts[i]))
		if convErr != nil {
			return windowBounds{}, fmt.Errorf("parse window bounds %q: %w", parts[i], convErr)
		}
		values[i] = value
	}

	return windowBounds{
		Left:   values[0],
		Top:    values[1],
		Right:  values[2],
		Bottom: values[3],
	}, nil
}

func setTerminalWindowBounds(windowID int, bounds windowBounds) error {
	return runAppleScript([]string{
		fmt.Sprintf(
			`tell application "Terminal" to set bounds of window id %d to {%d, %d, %d, %d}`,
			windowID, bounds.Left, bounds.Top, bounds.Right, bounds.Bottom,
		),
	})
}

func computeWindowBounds(current windowBounds, role string) (windowBounds, error) {
	script := `
ObjC.import("AppKit");

function visibleFrameToAppleBounds(frame, globalMaxY) {
  var left = Math.round(frame.origin.x);
  var right = Math.round(frame.origin.x + frame.size.width);
  var top = Math.round(globalMaxY - (frame.origin.y + frame.size.height));
  var bottom = Math.round(globalMaxY - frame.origin.y);
  return { left: left, top: top, right: right, bottom: bottom, width: right - left, height: bottom - top };
}

function run(argv) {
  var win = {
    left: parseFloat(argv[0]),
    top: parseFloat(argv[1]),
    right: parseFloat(argv[2]),
    bottom: parseFloat(argv[3])
  };
  var role = argv[4];
  var screens = $.NSScreen.screens;
  var count = screens.count;
  var globalMaxY = -1000000;

  for (var i = 0; i < count; i++) {
    var screen = screens.objectAtIndex(i);
    var frame = screen.frame;
    var maxY = frame.origin.y + frame.size.height;
    if (maxY > globalMaxY) {
      globalMaxY = maxY;
    }
  }

  var centerX = (win.left + win.right) / 2.0;
  var centerY = (win.top + win.bottom) / 2.0;
  var chosen = null;

  for (var j = 0; j < count; j++) {
    var candidate = visibleFrameToAppleBounds(screens.objectAtIndex(j).visibleFrame, globalMaxY);
    if (centerX >= candidate.left && centerX <= candidate.right && centerY >= candidate.top && centerY <= candidate.bottom) {
      chosen = candidate;
      break;
    }
  }

  if (chosen === null) {
    chosen = visibleFrameToAppleBounds($.NSScreen.mainScreen.visibleFrame, globalMaxY);
  }

  var marginX = Math.max(18, Math.round(chosen.width * 0.018));
  var topInset = Math.max(28, Math.round(chosen.height * 0.03));
  var bottomInset = Math.max(20, Math.round(chosen.height * 0.025));
  var railWidth = Math.max(320, Math.round(chosen.width / 5));
  railWidth = Math.min(railWidth, Math.round(chosen.width * 0.28));

  if (role === "rail") {
    return [
      chosen.left,
      chosen.top + topInset,
      chosen.left + railWidth,
      chosen.bottom - bottomInset
    ].join(",");
  }

  var gap = Math.max(18, Math.round(chosen.width * 0.014));
  var left = chosen.left + railWidth + gap;
  var right = chosen.right - marginX;
  var top = chosen.top + topInset;
  var bottom = chosen.bottom - bottomInset;

  if (right - left < 900) {
    left = chosen.left + Math.max(28, marginX);
  }

  return [left, top, right, bottom].join(",");
}
`

	args := append([]string{"-l", "JavaScript", "-e", script, "--"}, current.args(role)...)
	cmd := exec.Command("osascript", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return windowBounds{}, fmt.Errorf("compute %s window bounds: %w: %s", role, err, strings.TrimSpace(string(output)))
	}

	parts := strings.Split(strings.TrimSpace(string(output)), ",")
	if len(parts) != 4 {
		return windowBounds{}, fmt.Errorf("unexpected %s bounds result: %q", role, strings.TrimSpace(string(output)))
	}

	values := [4]int{}
	for i := range parts {
		value, convErr := strconv.Atoi(strings.TrimSpace(parts[i]))
		if convErr != nil {
			return windowBounds{}, fmt.Errorf("parse %s bounds %q: %w", role, parts[i], convErr)
		}
		values[i] = value
	}

	return windowBounds{
		Left:   values[0],
		Top:    values[1],
		Right:  values[2],
		Bottom: values[3],
	}, nil
}

func runAppleScript(lines []string) error {
	_, err := runAppleScriptResult(lines)
	return err
}

func runAppleScriptResult(lines []string) (string, error) {
	args := make([]string, 0, len(lines)*2)
	for _, line := range lines {
		args = append(args, "-e", line)
	}

	cmd := exec.Command("osascript", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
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

func buildRailCommand(binaryPath, cwd string) string {
	sanitizedCWD := sanitizeAppleScriptText(cwd)
	return strings.Join([]string{
		"cd", shellQuote(sanitizedCWD), "&&",
		"exec", shellQuote(binaryPath),
	}, " ")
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
