package wrapper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/google/uuid"
	"golang.org/x/term"

	"terminalrail/internal/app"
	"terminalrail/internal/session"
)

type ExecOptions struct {
	Tool string
	Task string
	Cwd  string
}

func RunExec(ctx context.Context, opts ExecOptions) (int, error) {
	if opts.Tool == "" {
		return 1, errors.New("tool is required")
	}
	if opts.Cwd == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return 1, fmt.Errorf("resolve working directory: %w", err)
		}
		opts.Cwd = cwd
	}

	paths, err := app.ResolvePaths()
	if err != nil {
		return 1, err
	}
	store, err := session.Open(paths, session.AccessWriter)
	if err != nil {
		return 1, err
	}
	defer store.Close()

	restoreTerminal, err := makeTerminalRaw(os.Stdin)
	if err != nil {
		return 1, err
	}
	defer restoreTerminal()

	command := exec.CommandContext(ctx, opts.Tool)
	if opts.Task != "" {
		command.Args = append(command.Args, opts.Task)
	}
	command.Dir = opts.Cwd
	command.Env = os.Environ()

	ptmx, err := pty.Start(command)
	if err != nil {
		return 1, fmt.Errorf("start %s in pty: %w", opts.Tool, err)
	}
	defer func() { _ = ptmx.Close() }()

	windowID, _ := FrontWindowID()
	processStart, _ := sessionProcessStart(command.Process.Pid)
	sessionID := uuid.NewString()
	now := time.Now().UTC()

	sess := session.Session{
		SessionID:        sessionID,
		PID:              command.Process.Pid,
		ProcessStartTime: processStart,
		Tool:             opts.Tool,
		Task:             opts.Task,
		ProjectPath:      opts.Cwd,
		ProjectName:      filepathBase(opts.Cwd),
		Status:           session.StatusRunning,
		StatusDetail:     "session started",
		StatusConfidence: session.ConfidenceExplicit,
		WindowID:         windowID,
		CreatedAt:        now,
		LastActive:       now,
		UpdatedAt:        now,
	}
	if err := store.CreateSession(ctx, sess); err != nil {
		return 1, err
	}

	ring := NewRingBuffer(100)
	server, err := newPeekServer(paths, sessionID, ring)
	if err != nil {
		return 1, err
	}
	defer server.Close()

	resizePTY(ptmx)
	go watchResize(ptmx)
	go pipeInput(ptmx)

	detector := session.NewDetector(opts.Tool, now)
	writer := newStoreWriter(store, sessionID)

	readErrCh := make(chan error, 1)
	go func() {
		readErrCh <- relayOutput(ptmx, os.Stdout, ring, detector, writer)
	}()

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- command.Wait()
	}()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case err := <-readErrCh:
			if err != nil && !errors.Is(err, io.EOF) && !isClosedError(err) {
				return 1, err
			}
			readErrCh = nil
		case err := <-waitCh:
			exitCode := exitCodeFor(err)
			if recordErr := store.RecordExit(ctx, sessionID, exitCode); recordErr != nil {
				return exitCode, recordErr
			}
			return exitCode, nil
		case now := <-ticker.C:
			if err := writer.observe(ctx, detector.Tick(now)); err != nil {
				return 1, err
			}
		}
	}
}

type RingBuffer struct {
	mu        sync.RWMutex
	max       int
	lines     []string
	partial   strings.Builder
	pendingCR bool
}

func NewRingBuffer(max int) *RingBuffer {
	return &RingBuffer{max: max}
}

func (r *RingBuffer) WriteChunk(chunk []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, b := range chunk {
		if r.pendingCR {
			if b == '\n' {
				r.push(r.partial.String())
				r.partial.Reset()
				r.pendingCR = false
				continue
			}
			r.partial.Reset()
			r.pendingCR = false
		}

		switch b {
		case '\r':
			r.pendingCR = true
		case '\n':
			r.push(r.partial.String())
			r.partial.Reset()
		default:
			r.partial.WriteByte(b)
		}
	}
}

func (r *RingBuffer) Snapshot() string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	lines := append([]string(nil), r.lines...)
	if r.partial.Len() > 0 {
		lines = append(lines, r.partial.String())
	}
	return strings.Join(lines, "\n")
}

func (r *RingBuffer) push(line string) {
	r.lines = append(r.lines, line)
	if len(r.lines) > r.max {
		r.lines = append([]string(nil), r.lines[len(r.lines)-r.max:]...)
	}
}

type peekServer struct {
	listener net.Listener
	done     chan struct{}
}

func newPeekServer(paths app.Paths, sessionID string, ring *RingBuffer) (*peekServer, error) {
	socketPath := app.PeekSocketPath(paths, sessionID)
	_ = os.Remove(socketPath)

	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("listen on peek socket: %w", err)
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("chmod peek socket: %w", err)
	}

	server := &peekServer{
		listener: listener,
		done:     make(chan struct{}),
	}

	go server.serve(ring, socketPath)
	return server, nil
}

func (s *peekServer) serve(ring *RingBuffer, socketPath string) {
	defer close(s.done)
	defer os.Remove(socketPath)

	for {
		conn, err := s.listener.Accept()
		if err != nil {
			if isClosedError(err) {
				return
			}
			continue
		}
		go func(conn net.Conn) {
			defer conn.Close()
			_, _ = io.WriteString(conn, ring.Snapshot())
		}(conn)
	}
}

func (s *peekServer) Close() error {
	if s == nil {
		return nil
	}
	err := s.listener.Close()
	<-s.done
	return err
}

type storeWriter struct {
	store       *session.Store
	sessionID   string
	lastStatus  session.Status
	lastDetail  string
	lastSeenAt  time.Time
	lastUpdated time.Time
}

func newStoreWriter(store *session.Store, sessionID string) *storeWriter {
	return &storeWriter{
		store:     store,
		sessionID: sessionID,
	}
}

func (w *storeWriter) observe(ctx context.Context, detection session.Detection) error {
	if detection.LastActive.IsZero() {
		detection.LastActive = time.Now().UTC()
	}

	statusChanged := detection.Status != w.lastStatus || detection.Detail != w.lastDetail
	refreshNeeded := detection.LastActive.Sub(w.lastUpdated) >= 2*time.Second
	if !statusChanged && !refreshNeeded {
		return nil
	}

	if err := w.store.ApplyDetection(ctx, w.sessionID, detection); err != nil {
		return err
	}

	w.lastStatus = detection.Status
	w.lastDetail = detection.Detail
	w.lastSeenAt = detection.LastActive
	w.lastUpdated = detection.LastActive
	return nil
}

func relayOutput(ptmx *os.File, stdout io.Writer, ring *RingBuffer, detector *session.Detector, writer *storeWriter) error {
	buffer := make([]byte, 4096)
	for {
		n, err := ptmx.Read(buffer)
		if n > 0 {
			chunk := append([]byte(nil), buffer[:n]...)
			if _, writeErr := stdout.Write(chunk); writeErr != nil {
				return fmt.Errorf("write wrapped output: %w", writeErr)
			}
			ring.WriteChunk(chunk)
			if observeErr := writer.observe(context.Background(), detector.Observe(chunk, time.Now().UTC())); observeErr != nil {
				return observeErr
			}
		}
		if err != nil {
			return err
		}
	}
}

func pipeInput(ptmx *os.File) {
	_, _ = io.Copy(ptmx, os.Stdin)
}

func makeTerminalRaw(file *os.File) (func(), error) {
	fd := int(file.Fd())
	if !term.IsTerminal(fd) {
		return func() {}, nil
	}

	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, fmt.Errorf("set terminal raw mode: %w", err)
	}

	return func() {
		_ = term.Restore(fd, state)
	}, nil
}

func watchResize(ptmx *os.File) {
	resizeSignals := make(chan os.Signal, 1)
	signal.Notify(resizeSignals, syscall.SIGWINCH)
	defer signal.Stop(resizeSignals)

	for range resizeSignals {
		resizePTY(ptmx)
	}
}

func resizePTY(ptmx *os.File) {
	_ = pty.InheritSize(os.Stdin, ptmx)
}

func exitCodeFor(err error) int {
	if err == nil {
		return 0
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}

func isClosedError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "use of closed network connection") ||
		strings.Contains(err.Error(), "file already closed")
}

func filepathBase(path string) string {
	clean := strings.TrimSpace(path)
	if clean == "" {
		return ""
	}
	parts := strings.Split(strings.TrimRight(clean, string(os.PathSeparator)), string(os.PathSeparator))
	return parts[len(parts)-1]
}

func sessionProcessStart(pid int) (int64, error) {
	return session.ProcessStartTime(pid)
}
