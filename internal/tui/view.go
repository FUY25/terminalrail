package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"terminalrail/internal/session"
)

var (
	frameStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("240")).
			Padding(0, 1)
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("252"))
	headerMutedStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("244"))
	selectedCardStyle = lipgloss.NewStyle().
				BorderLeft(true).
				BorderForeground(lipgloss.Color("39")).
				PaddingLeft(1)
	cardStyle = lipgloss.NewStyle().
			BorderLeft(true).
			BorderForeground(lipgloss.Color("240")).
			PaddingLeft(1)
	selectedHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("39"))
	statusWaitingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	statusErrorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	statusDoneStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
	statusMutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	modalStyle         = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("39")).
				Padding(1, 1)
)

func (m model) View() string {
	width := m.width
	if width == 0 {
		width = 38
	}
	height := m.height
	if height == 0 {
		height = 24
	}

	bodyWidth := max(24, width-4)
	content := []string{
		headerStyle.Render("TERMINALRAIL"),
		headerMutedStyle.Render(m.headerSummary()),
	}
	listReservedLines := 3

	if m.searching {
		content = append(content, frameStyle.Width(bodyWidth).Render(m.searchInput.View()))
		listReservedLines++
	} else if query := strings.TrimSpace(m.searchInput.Value()); query != "" {
		content = append(content, frameStyle.Width(bodyWidth).Render("/ "+query))
		listReservedLines++
	}

	if len(m.rows) == 0 {
		content = append(content, frameStyle.Width(bodyWidth).Render("No active sessions"))
	} else {
		visibleRows, firstIndex := visibleRows(m.rows, m.selected, availableListLines(height, listReservedLines))
		for idx, item := range visibleRows {
			selected := firstIndex+idx == m.selected
			if item.Kind == rowHeader {
				content = append(content, renderProjectHeader(item, selected, m.collapsed[item.Project], bodyWidth))
				continue
			}
			content = append(content, renderSessionCard(item.Session, selected, bodyWidth))
		}
	}

	footer := headerMutedStyle.Render("j/k move  enter jump  p peek  n notes  s status  space pin  a archive  / search  q quit")
	content = append(content, footer)
	base := lipgloss.JoinVertical(lipgloss.Left, content...)

	switch {
	case m.showPeek:
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, renderPeekModal(m, bodyWidth))
	case m.editingNotes:
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, renderNotesModal(m, bodyWidth))
	case m.statusMenu:
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, renderStatusModal(m, bodyWidth))
	default:
		return frameStyle.Width(bodyWidth).Render(base)
	}
}

func renderProjectHeader(item row, selected bool, collapsed bool, width int) string {
	prefix := "[-]"
	if collapsed {
		prefix = "[+]"
	}
	label := item.ProjectLabel
	if strings.TrimSpace(label) == "" {
		label = item.Project
	}
	line := fmt.Sprintf("%s %s (%d)", prefix, label, item.Count)
	style := headerMutedStyle
	if selected {
		style = selectedHeaderStyle
	}
	return style.Width(width).Render(truncate(line, width))
}

func renderSessionCard(sess session.Session, selected bool, width int) string {
	duration := humanDuration(time.Since(sess.CreatedAt))
	project := sess.ProjectName
	if project == "" {
		project = "unknown"
	}

	title := project
	if sess.IsPinned {
		title += " [P]"
	}
	line1 := splitLine(title, duration, width-2)

	task := strings.TrimSpace(sess.Task)
	if task == "" {
		task = "Unknown task"
	}
	line2 := truncate(task, width-2)

	line3 := fmt.Sprintf("%s | %s", session.StatusLabel(sess.Status, sess.StatusConfidence), humanSince(time.Since(sess.LastActive)))
	if strings.TrimSpace(sess.Notes) != "" {
		line3 += " | note"
	}
	line3 = truncate(line3, width-2)

	style := cardStyle
	if selected {
		style = selectedCardStyle
	}

	lines := []string{
		line1,
		line2,
		renderStatusLine(line3, sess.Status),
	}
	return style.Width(width).Render(strings.Join(lines, "\n"))
}

func renderStatusLine(text string, status session.Status) string {
	switch status {
	case session.StatusNeedsInput:
		return statusWaitingStyle.Render(text)
	case session.StatusError:
		return statusErrorStyle.Render(text)
	case session.StatusDone:
		return statusDoneStyle.Render(text)
	default:
		return statusMutedStyle.Render(text)
	}
}

func renderPeekModal(m model, width int) string {
	title := m.peekTitle
	if title == "" {
		title = "Peek"
	}
	body := m.peekView.View()
	if strings.TrimSpace(body) == "" {
		body = "Peek unavailable"
	}
	return modalStyle.Width(max(24, width)).Render(
		headerStyle.Render(title) + "\n" +
			headerMutedStyle.Render("Last 20 lines. Esc closes.") + "\n\n" +
			body,
	)
}

func renderNotesModal(m model, width int) string {
	return modalStyle.Width(max(24, width)).Render(
		headerStyle.Render("Edit note") + "\n" +
			headerMutedStyle.Render("Enter saves. Esc cancels.") + "\n\n" +
			m.notesInput.View(),
	)
}

func renderStatusModal(m model, width int) string {
	lines := []string{
		headerStyle.Render("Override status"),
		headerMutedStyle.Render("Enter applies. Esc cancels."),
		"",
	}
	for idx, choice := range m.statusChoices {
		prefix := "  "
		if idx == m.statusChoice {
			prefix = "> "
		}
		lines = append(lines, prefix+choice.Label)
	}
	return modalStyle.Width(max(24, width)).Render(strings.Join(lines, "\n"))
}

func (m model) headerSummary() string {
	count := len(m.sessions)
	if count == 0 {
		return "No active sessions"
	}
	if m.err != nil {
		return truncate("Last error: "+m.err.Error(), 40)
	}
	return fmt.Sprintf("%d active sessions", count)
}

func splitLine(left, right string, width int) string {
	left = truncate(left, width)
	right = truncate(right, width)
	if len(left)+len(right)+1 >= width {
		return truncate(left+" "+right, width)
	}
	spaces := width - len(left) - len(right)
	if spaces < 1 {
		spaces = 1
	}
	return left + strings.Repeat(" ", spaces) + right
}

func truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width == 1 {
		return string(runes[:1])
	}
	return string(runes[:width-1]) + "."
}

func humanSince(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh", int(d.Hours()))
}

func humanDuration(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh %dm", hours, minutes)
}

func availableListLines(totalHeight int, reservedLines int) int {
	lines := totalHeight - reservedLines - 2
	if lines < 1 {
		return 1
	}
	return lines
}

func visibleRows(rows []row, selected int, maxLines int) ([]row, int) {
	if len(rows) == 0 {
		return nil, 0
	}
	if maxLines < 1 {
		maxLines = 1
	}
	if selected < 0 {
		selected = 0
	}
	if selected >= len(rows) {
		selected = len(rows) - 1
	}

	start := selected
	used := rowHeight(rows[selected])
	for i := selected - 1; i >= 0; i-- {
		height := rowHeight(rows[i])
		if used+height > maxLines {
			break
		}
		start = i
		used += height
	}

	end := selected + 1
	for end < len(rows) {
		height := rowHeight(rows[end])
		if used+height > maxLines {
			break
		}
		used += height
		end++
	}

	return rows[start:end], start
}

func rowHeight(item row) int {
	if item.Kind == rowHeader {
		return 1
	}
	return 3
}
