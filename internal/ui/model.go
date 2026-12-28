// Package ui implements the interactive bubbletea menu that lists SSH hosts
// and lets the user pick one to connect to.
package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/arthurwdev/lab4app-ssh-menu/internal/sshconfig"
)

// Lines reserved outside the scrollable host list: title line, divider,
// column header, blank spacer before the footer, and the footer itself.
const reservedLines = 5

// defaultWidth is used until the terminal reports its real size via the
// first WindowSizeMsg, so the very first frame isn't rendered blank.
const defaultWidth = 80

// Model is the bubbletea model driving the host selection menu.
type Model struct {
	list     listing
	hosts    []sshconfig.Host
	version  string
	hostname string
	username string
	styles   Styles

	columns     columns
	cursor      int // index in list.hostRows of the selected host
	offset      int // index in list.rows of the first visible row
	visibleRows int
	width       int

	selected *sshconfig.Host
	quitting bool
}

// New builds the initial model for the given hosts and header metadata.
func New(hosts []sshconfig.Host, version, hostname, username string) Model {
	m := Model{
		list:     buildListing(hosts),
		hosts:    hosts,
		version:  version,
		hostname: hostname,
		username: username,
		styles:   NewStyles(),
		width:    defaultWidth,
	}
	m.columns = computeColumns(hosts, m.width, m.aliasIndent())
	m.visibleRows = max(len(m.list.rows), 1)
	return m
}

// Selected returns the host the user chose; ok is false if they cancelled.
func (m Model) Selected() (host sshconfig.Host, ok bool) {
	if m.selected == nil {
		return sshconfig.Host{}, false
	}
	return *m.selected, true
}

func (m Model) aliasIndent() int {
	if m.list.grouped {
		return treeIndent
	}
	return 0
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.columns = computeColumns(m.hosts, m.width, m.aliasIndent())
		m.visibleRows = max(msg.Height-reservedLines, 1)
		m.clampOffset()
		return m, nil

	case tea.KeyMsg:
		total := len(m.list.hostRows)
		switch msg.String() {
		case "esc", "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		case "enter":
			if total > 0 {
				h := m.list.rows[m.list.hostRows[m.cursor]].host
				m.selected = &h
			}
			m.quitting = true
			return m, tea.Quit
		case "up", "k":
			if total > 0 {
				m.cursor = (m.cursor - 1 + total) % total
			}
			m.clampOffset()
		case "down", "j":
			if total > 0 {
				m.cursor = (m.cursor + 1) % total
			}
			m.clampOffset()
		case "pgup":
			if n := len(m.list.folderStarts); n > 0 {
				f := m.list.folderOf(m.cursor)
				m.cursor = m.list.folderStarts[(f-1+n)%n]
			}
			m.clampOffset()
		case "pgdown":
			if n := len(m.list.folderStarts); n > 0 {
				f := m.list.folderOf(m.cursor)
				m.cursor = m.list.folderStarts[(f+1)%n]
			}
			m.clampOffset()
		}
	}
	return m, nil
}

// clampOffset scrolls the list so the selected host is visible. When the
// selected host is the first of its folder, the folder header above it is
// kept visible too.
func (m *Model) clampOffset() {
	if m.visibleRows <= 0 || len(m.list.hostRows) == 0 {
		return
	}
	cursorRow := m.list.hostRows[m.cursor]
	top := cursorRow
	if top > 0 && !m.list.rows[top-1].isHost {
		top--
	}
	if top < m.offset {
		m.offset = top
	}
	if cursorRow >= m.offset+m.visibleRows {
		m.offset = cursorRow - m.visibleRows + 1
	}
	maxOffset := max(len(m.list.rows)-m.visibleRows, 0)
	m.offset = min(max(m.offset, 0), maxOffset)
}

func (m Model) View() string {
	if m.quitting {
		return ""
	}
	if len(m.list.hostRows) == 0 {
		return m.styles.Muted.Render(" No hosts found in the SSH config.\n")
	}

	var b strings.Builder
	b.WriteString(renderHeader(m.version, m.username, m.hostname, m.width, m.styles))
	b.WriteString("\n")
	b.WriteString(renderHeaderRow(m.columns, m.styles))
	b.WriteString("\n")

	selectedRow := m.list.hostRows[m.cursor]
	end := min(m.offset+m.visibleRows, len(m.list.rows))
	for i := m.offset; i < end; i++ {
		r := m.list.rows[i]
		if r.isHost {
			b.WriteString(renderRow(r, m.list.grouped, m.columns, i == selectedRow, m.styles))
		} else {
			b.WriteString(renderFolderRow(r, m.styles))
		}
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(renderFooter(m.list.grouped, m.styles))
	return b.String()
}
