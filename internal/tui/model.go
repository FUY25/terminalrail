package tui

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"terminalrail/internal/app"
	"terminalrail/internal/session"
	"terminalrail/internal/wrapper"
)

type rowKind int

const (
	rowHeader rowKind = iota
	rowSession
)

type row struct {
	Kind         rowKind
	Project      string
	ProjectLabel string
	Count        int
	SessionID    string
	Session      session.Session
}

func (r row) key() string {
	switch r.Kind {
	case rowHeader:
		return "header:" + r.Project
	case rowSession:
		return "session:" + r.SessionID
	default:
		return ""
	}
}

type sessionsLoadedMsg struct {
	sessions []session.Session
	err      error
}

type peekLoadedMsg struct {
	content string
	err     error
}

type actionResultMsg struct {
	err error
}

type railWindowMsg struct {
	id  int
	err error
}

type model struct {
	reader *session.Store
	writer *session.Store
	paths  app.Paths

	width  int
	height int

	sessions []session.Session
	rows     []row
	selected int

	keys keyMap

	searching   bool
	searchInput textinput.Model

	editingNotes bool
	notesSession string
	notesInput   textinput.Model

	showPeek    bool
	peekSession string
	peekTitle   string
	peekView    viewport.Model
	peekError   string

	statusMenu     bool
	statusSession  string
	statusChoice   int
	statusChoices  []statusChoice
	collapsed      map[string]bool
	previousStatus map[string]session.Status
	notifiedAt     map[string]time.Time
	railWindowID   int
	err            error
}

type statusChoice struct {
	Label  string
	Status session.Status
	Clear  bool
}

func Run() error {
	paths, err := app.ResolvePaths()
	if err != nil {
		return err
	}

	reader, err := session.Open(paths, session.AccessReader)
	if err != nil {
		return err
	}
	defer reader.Close()

	writerStore, err := session.Open(paths, session.AccessWriter)
	if err != nil {
		return err
	}
	defer writerStore.Close()

	searchInput := textinput.New()
	searchInput.Prompt = "/ "
	searchInput.Placeholder = "Search project or task"
	searchInput.CharLimit = 64
	searchInput.Width = 24

	notesInput := textinput.New()
	notesInput.Prompt = "> "
	notesInput.Placeholder = "Add a short note"
	notesInput.CharLimit = 180
	notesInput.Width = 30

	peekView := viewport.New(30, 10)

	m := model{
		reader:         reader,
		writer:         writerStore,
		paths:          paths,
		keys:           defaultKeyMap(),
		searchInput:    searchInput,
		notesInput:     notesInput,
		peekView:       peekView,
		statusChoices:  buildStatusChoices(),
		collapsed:      map[string]bool{},
		previousStatus: map[string]session.Status{},
		notifiedAt:     map[string]time.Time{},
	}

	windowID, _ := wrapper.FrontWindowID()
	processStartTime, _ := session.ProcessStartTime(os.Getpid())
	if windowID != 0 {
		if err := app.WriteRailState(paths, app.RailState{
			PID:              os.Getpid(),
			ProcessStartTime: processStartTime,
			WindowID:         windowID,
		}); err != nil {
			return err
		}
		defer func() {
			_ = app.ClearRailState(paths, os.Getpid())
		}()
	}

	_, err = tea.NewProgram(m).Run()
	return err
}

func buildStatusChoices() []statusChoice {
	return []statusChoice{
		{Label: "waiting", Status: session.StatusNeedsInput},
		{Label: "running", Status: session.StatusRunning},
		{Label: "quiet", Status: session.StatusQuiet},
		{Label: "done", Status: session.StatusDone},
		{Label: "error", Status: session.StatusError},
		{Label: "stale", Status: session.StatusStale},
		{Label: "clear override", Clear: true},
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		reconcileCmd(m.writer),
		pollCmd(m.reader),
		railWindowCmd(),
		tickCmd(),
	)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeInputs()
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case tickMsg:
		return m, tea.Batch(pollCmd(m.reader), tickCmd())
	case sessionsLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.sessions = msg.sessions
		m.rebuildRows()
		return m, m.notificationCmds(msg.sessions)
	case peekLoadedMsg:
		if msg.err != nil {
			m.peekError = msg.err.Error()
			m.peekView.SetContent("Peek unavailable")
			return m, nil
		}
		m.peekError = ""
		m.peekView.SetContent(msg.content)
		m.peekView.GotoTop()
		return m, nil
	case actionResultMsg:
		if msg.err != nil {
			m.err = msg.err
		}
		return m, pollCmd(m.reader)
	case railWindowMsg:
		if msg.err == nil {
			m.railWindowID = msg.id
		}
		return m, nil
	}

	if m.showPeek {
		var cmd tea.Cmd
		m.peekView, cmd = m.peekView.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if keyMatches(msg, m.keys.Quit) {
		if m.searching || m.editingNotes || m.statusMenu || m.showPeek {
			return m.closeModal(), nil
		}
		return m, tea.Quit
	}

	if m.searching {
		return m.updateSearch(msg)
	}
	if m.editingNotes {
		return m.updateNotes(msg)
	}
	if m.statusMenu {
		return m.updateStatusMenu(msg)
	}
	if m.showPeek {
		if keyMatches(msg, m.keys.CloseDialog) || keyMatches(msg, m.keys.Peek) {
			m.showPeek = false
			return m, nil
		}
		var cmd tea.Cmd
		m.peekView, cmd = m.peekView.Update(msg)
		return m, cmd
	}

	switch {
	case keyMatches(msg, m.keys.Up):
		m.moveSelection(-1)
	case keyMatches(msg, m.keys.Down):
		m.moveSelection(1)
	case keyMatches(msg, m.keys.Search):
		m.searching = true
		m.searchInput.Focus()
	case keyMatches(msg, m.keys.Open):
		current, ok := m.currentRow()
		if !ok {
			return m, nil
		}
		if current.Kind == rowHeader {
			m.toggleProject(current.Project)
			return m, nil
		}
		return m, jumpCmd(current.Session.WindowID)
	case keyMatches(msg, m.keys.Collapse):
		current, ok := m.currentRow()
		if !ok {
			return m, nil
		}
		target := current.Project
		if current.Kind == rowSession && target == "" {
			target = groupKey(current.Session)
		}
		if target != "" {
			m.toggleProject(target)
		}
	case keyMatches(msg, m.keys.Peek):
		current, ok := m.currentSession()
		if !ok {
			return m, nil
		}
		m.showPeek = true
		m.peekSession = current.SessionID
		m.peekTitle = current.ProjectName
		m.peekView.SetContent("Loading peek...")
		return m, peekCmd(m.paths, current.SessionID)
	case keyMatches(msg, m.keys.Pin):
		current, ok := m.currentSession()
		if !ok {
			return m, nil
		}
		return m, pinCmd(m.writer, current.SessionID, !current.IsPinned)
	case keyMatches(msg, m.keys.Archive):
		current, ok := m.currentSession()
		if !ok {
			return m, nil
		}
		return m, archiveCmd(m.writer, current.SessionID, !current.IsArchived)
	case keyMatches(msg, m.keys.Notes):
		current, ok := m.currentSession()
		if !ok {
			return m, nil
		}
		m.editingNotes = true
		m.notesSession = current.SessionID
		m.notesInput.SetValue(current.Notes)
		m.notesInput.Focus()
	case keyMatches(msg, m.keys.Status):
		current, ok := m.currentSession()
		if !ok {
			return m, nil
		}
		m.statusMenu = true
		m.statusSession = current.SessionID
		m.statusChoice = 0
	}

	return m, nil
}

func (m model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyMatches(msg, m.keys.CloseDialog):
		m.searching = false
		m.searchInput.Blur()
		m.searchInput.SetValue("")
		m.rebuildRows()
		return m, nil
	case keyMatches(msg, m.keys.Open):
		m.searching = false
		m.searchInput.Blur()
		m.rebuildRows()
		return m, nil
	default:
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		m.rebuildRows()
		return m, cmd
	}
}

func (m model) updateNotes(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyMatches(msg, m.keys.CloseDialog):
		m.editingNotes = false
		m.notesInput.Blur()
		return m, nil
	case keyMatches(msg, m.keys.Open):
		m.editingNotes = false
		m.notesInput.Blur()
		return m, notesCmd(m.writer, m.notesSession, m.notesInput.Value())
	default:
		var cmd tea.Cmd
		m.notesInput, cmd = m.notesInput.Update(msg)
		return m, cmd
	}
}

func (m model) updateStatusMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyMatches(msg, m.keys.CloseDialog):
		m.statusMenu = false
		return m, nil
	case keyMatches(msg, m.keys.Up):
		if m.statusChoice > 0 {
			m.statusChoice--
		}
	case keyMatches(msg, m.keys.Down):
		if m.statusChoice < len(m.statusChoices)-1 {
			m.statusChoice++
		}
	case keyMatches(msg, m.keys.Open):
		choice := m.statusChoices[m.statusChoice]
		m.statusMenu = false
		if choice.Clear {
			return m, manualStatusCmd(m.writer, m.statusSession, "")
		}
		return m, manualStatusCmd(m.writer, m.statusSession, choice.Status)
	}

	return m, nil
}

func (m *model) rebuildRows() {
	selectionKey := ""
	if current, ok := m.currentRow(); ok {
		selectionKey = current.key()
	}

	filtered := filterSessions(m.sessions, m.searchInput.Value())
	rows := buildRows(filtered, len(strings.TrimSpace(m.searchInput.Value())) < 2, m.collapsed)
	m.rows = rows
	if len(rows) == 0 {
		m.selected = 0
		return
	}

	for idx, item := range rows {
		if item.key() == selectionKey {
			m.selected = idx
			return
		}
	}

	if m.selected >= len(rows) {
		m.selected = len(rows) - 1
	}
	if m.selected < 0 {
		m.selected = 0
	}
}

func (m *model) moveSelection(delta int) {
	if len(m.rows) == 0 {
		return
	}
	m.selected += delta
	if m.selected < 0 {
		m.selected = 0
	}
	if m.selected >= len(m.rows) {
		m.selected = len(m.rows) - 1
	}
}

func (m model) currentRow() (row, bool) {
	if len(m.rows) == 0 || m.selected < 0 || m.selected >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.selected], true
}

func (m model) currentSession() (session.Session, bool) {
	current, ok := m.currentRow()
	if !ok || current.Kind != rowSession {
		return session.Session{}, false
	}
	return current.Session, true
}

func (m *model) toggleProject(project string) {
	m.collapsed[project] = !m.collapsed[project]
	m.rebuildRows()
}

func (m model) notificationCmds(sessions []session.Session) tea.Cmd {
	var commands []tea.Cmd
	now := time.Now()
	for _, sess := range sessions {
		previous := m.previousStatus[sess.SessionID]
		m.previousStatus[sess.SessionID] = sess.Status
		if previous == sess.Status || sess.Status != session.StatusNeedsInput {
			continue
		}
		if last, ok := m.notifiedAt[sess.SessionID]; ok && now.Sub(last) < time.Minute {
			continue
		}
		m.notifiedAt[sess.SessionID] = now
		commands = append(commands, notifyCmd(sess, m.railWindowID))
	}
	return tea.Batch(commands...)
}

func (m *model) resizeInputs() {
	width := 30
	if m.width > 6 {
		width = m.width - 6
	}
	m.searchInput.Width = width
	m.notesInput.Width = width
	m.peekView.Width = max(20, m.width-6)
	m.peekView.Height = max(8, m.height-8)
}

func (m model) closeModal() model {
	m.searching = false
	m.editingNotes = false
	m.statusMenu = false
	m.showPeek = false
	m.searchInput.Blur()
	m.notesInput.Blur()
	return m
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func pollCmd(store *session.Store) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		sessions, err := store.ListSessions(ctx, session.ListOptions{})
		return sessionsLoadedMsg{sessions: sessions, err: err}
	}
}

func reconcileCmd(store *session.Store) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := store.ReconcileOpenSessions(ctx)
		return actionResultMsg{err: err}
	}
}

func railWindowCmd() tea.Cmd {
	return func() tea.Msg {
		id, err := wrapper.FrontWindowID()
		return railWindowMsg{id: id, err: err}
	}
}

func peekCmd(paths app.Paths, sessionID string) tea.Cmd {
	return func() tea.Msg {
		content, err := wrapper.FetchPeek(paths, sessionID, 20)
		return peekLoadedMsg{content: content, err: err}
	}
}

func jumpCmd(windowID int) tea.Cmd {
	return func() tea.Msg {
		return actionResultMsg{err: wrapper.FocusWindow(windowID)}
	}
}

func pinCmd(store *session.Store, sessionID string, pinned bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return actionResultMsg{err: store.SetPinned(ctx, sessionID, pinned)}
	}
}

func archiveCmd(store *session.Store, sessionID string, archived bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return actionResultMsg{err: store.SetArchived(ctx, sessionID, archived)}
	}
}

func notesCmd(store *session.Store, sessionID, notes string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return actionResultMsg{err: store.SetNotes(ctx, sessionID, notes)}
	}
}

func manualStatusCmd(store *session.Store, sessionID string, status session.Status) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return actionResultMsg{err: store.SetManualStatus(ctx, sessionID, status)}
	}
}

func notifyCmd(sess session.Session, railWindowID int) tea.Cmd {
	return func() tea.Msg {
		if railWindowID != 0 {
			if frontID, err := wrapper.FrontWindowID(); err == nil && frontID == railWindowID {
				return actionResultMsg{}
			}
		}

		body := sess.Task
		if strings.TrimSpace(body) == "" {
			body = "Unknown task"
		}
		title := fmt.Sprintf("%s needs input", sess.ProjectName)
		if err := wrapper.Notify(title, body); err != nil {
			return actionResultMsg{err: err}
		}
		return actionResultMsg{}
	}
}

func filterSessions(all []session.Session, query string) []session.Session {
	query = strings.TrimSpace(strings.ToLower(query))
	filtered := append([]session.Session(nil), all...)
	sortSessions(filtered)

	if len(query) < 2 {
		return filtered
	}

	result := make([]session.Session, 0, len(filtered))
	for _, sess := range filtered {
		project := strings.ToLower(sess.ProjectName)
		task := strings.ToLower(sess.Task)
		if fuzzyMatch(project, query) || fuzzyMatch(task, query) {
			result = append(result, sess)
		}
	}
	return result
}

func buildRows(sessions []session.Session, grouped bool, collapsed map[string]bool) []row {
	if !grouped {
		rows := make([]row, 0, len(sessions))
		for _, sess := range sessions {
			rows = append(rows, row{
				Kind:         rowSession,
				SessionID:    sess.SessionID,
				Session:      sess,
				Project:      groupKey(sess),
				ProjectLabel: groupLabel(sess),
			})
		}
		return rows
	}

	projected := map[string][]session.Session{}
	for _, sess := range sessions {
		project := groupKey(sess)
		projected[project] = append(projected[project], sess)
	}

	type projectGroup struct {
		Key      string
		Label    string
		Sessions []session.Session
	}

	groups := make([]projectGroup, 0, len(projected))
	for key, groupSessions := range projected {
		sortSessions(groupSessions)
		groups = append(groups, projectGroup{
			Key:      key,
			Label:    groupLabel(groupSessions[0]),
			Sessions: groupSessions,
		})
	}

	sort.Slice(groups, func(i, j int) bool {
		left := groups[i].Sessions[0]
		right := groups[j].Sessions[0]
		if left.IsPinned != right.IsPinned {
			return left.IsPinned
		}
		priorityLeft := session.StatusPriority(left.Status)
		priorityRight := session.StatusPriority(right.Status)
		if priorityLeft != priorityRight {
			return priorityLeft < priorityRight
		}
		return left.LastActive.After(right.LastActive)
	})

	rows := []row{}
	for _, group := range groups {
		rows = append(rows, row{
			Kind:         rowHeader,
			Project:      group.Key,
			ProjectLabel: group.Label,
			Count:        len(group.Sessions),
		})
		if collapsed[group.Key] {
			continue
		}
		for _, sess := range group.Sessions {
			rows = append(rows, row{
				Kind:         rowSession,
				Project:      group.Key,
				ProjectLabel: group.Label,
				SessionID:    sess.SessionID,
				Session:      sess,
			})
		}
	}
	return rows
}

func groupKey(sess session.Session) string {
	projectPath := strings.TrimSpace(sess.ProjectPath)
	if projectPath != "" {
		return projectPath
	}

	projectName := strings.TrimSpace(sess.ProjectName)
	if projectName != "" {
		return projectName
	}

	return "unknown"
}

func groupLabel(sess session.Session) string {
	projectName := strings.TrimSpace(sess.ProjectName)
	if projectName != "" {
		return projectName
	}

	projectPath := strings.TrimSpace(sess.ProjectPath)
	if projectPath != "" {
		return projectPath
	}

	return "unknown"
}

func sortSessions(items []session.Session) {
	sort.Slice(items, func(i, j int) bool {
		left := items[i]
		right := items[j]
		if left.IsPinned != right.IsPinned {
			return left.IsPinned
		}
		priorityLeft := session.StatusPriority(left.Status)
		priorityRight := session.StatusPriority(right.Status)
		if priorityLeft != priorityRight {
			return priorityLeft < priorityRight
		}
		if !left.LastActive.Equal(right.LastActive) {
			return left.LastActive.After(right.LastActive)
		}
		return left.CreatedAt.After(right.CreatedAt)
	})
}

func fuzzyMatch(value, query string) bool {
	value = strings.ToLower(value)
	query = strings.ToLower(query)
	if strings.Contains(value, query) {
		return true
	}
	qrunes := []rune(query)
	index := 0
	for _, r := range value {
		if index < len(qrunes) && r == qrunes[index] {
			index++
		}
	}
	return index == len(qrunes)
}

func keyMatches(msg tea.KeyMsg, binding interface{ Keys() []string }) bool {
	for _, candidate := range binding.Keys() {
		if msg.String() == candidate {
			return true
		}
	}
	return false
}
