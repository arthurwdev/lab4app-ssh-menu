package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/arthurwdev/lab4app-ssh-menu/internal/sshconfig"
)

func sampleHosts() []sshconfig.Host {
	return []sshconfig.Host{
		{Alias: "vuecorevm", Description: "Docker core server", HostName: "10.10.2.4", User: "vueadmin", UseKey: true, VPN: true, VPNName: "OpenVPN Vuepay"},
		{Alias: "no-comments", HostName: "10.10.2.9", User: "defaultuser"},
	}
}

func TestModel_RendersBeforeFirstResize(t *testing.T) {
	m := New(sampleHosts(), "0.1.0", "myhost", "arthur")
	view := m.View()

	for _, want := range []string{"SSH Menu v0.1.0", "arthur@myhost", "vuecorevm", "no-comments", "ALIAS"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() missing %q before any WindowSizeMsg; got:\n%s", want, view)
		}
	}
}

func TestModel_ResizeThenNavigateAndSelect(t *testing.T) {
	m := New(sampleHosts(), "0.1.0", "myhost", "arthur")

	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = updated.(Model)

	view := m.View()
	if !strings.Contains(view, "vuecorevm") || !strings.Contains(view, "OpenVPN Vuepay") {
		t.Fatalf("View() after resize missing expected content:\n%s", view)
	}

	// Hosts are sorted alphabetically: no-comments, vuecorevm.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1 after down", m.cursor)
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected tea.Quit command after enter")
	}
	if got, ok := m.Selected(); !ok || got.Alias != "vuecorevm" {
		t.Fatalf("Selected() = %q, %v, want vuecorevm", got.Alias, ok)
	}
}

func TestModel_EscCancelsWithoutSelection(t *testing.T) {
	m := New(sampleHosts(), "0.1.0", "myhost", "arthur")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected tea.Quit command after esc")
	}
	if got, ok := m.Selected(); ok {
		t.Fatalf("Selected() = %q, want no selection after esc", got.Alias)
	}
}

func TestModel_CursorWrapsAtListBounds(t *testing.T) {
	m := New(sampleHosts(), "0.1.0", "myhost", "arthur")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	m = updated.(Model)

	last := len(sampleHosts()) - 1

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(Model)
	if m.cursor != last {
		t.Fatalf("cursor = %d, want %d (up from first item wraps to last)", m.cursor, last)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0 (down from last item wraps to first)", m.cursor)
	}
}

func TestModel_EmptyHostList(t *testing.T) {
	m := New(nil, "0.1.0", "myhost", "arthur")
	view := m.View()
	if !strings.Contains(view, "No hosts found") {
		t.Fatalf("expected empty-state message, got:\n%s", view)
	}
}

func folderHosts() []sshconfig.Host {
	return []sshconfig.Host{
		{Alias: "vuepay-b", Folder: "Vuepay", HostName: "10.0.0.2"},
		{Alias: "loose-host", HostName: "10.0.0.9"},
		{Alias: "homelab", Folder: "Homelab", HostName: "192.168.0.100"},
		{Alias: "Vuepay-a", Folder: "Vuepay", HostName: "10.0.0.1"},
		{Alias: "explicit-others", Folder: "others", HostName: "10.0.0.8"},
		{Alias: "nexus", Folder: "nexus", HostName: "10.0.0.5"},
	}
}

func selectedAlias(t *testing.T, m Model) string {
	t.Helper()
	return m.list.rows[m.list.hostRows[m.cursor]].host.Alias
}

func press(m Model, key tea.KeyType) Model {
	updated, _ := m.Update(tea.KeyMsg{Type: key})
	return updated.(Model)
}

func TestBuildListing_GroupsAndSorts(t *testing.T) {
	l := buildListing(folderHosts())
	if !l.grouped {
		t.Fatal("grouped = false, want true")
	}

	var got []string
	for _, r := range l.rows {
		if r.isHost {
			got = append(got, "  "+r.host.Alias)
		} else {
			got = append(got, r.folder)
		}
	}
	want := []string{
		"Homelab", "  homelab",
		"nexus", "  nexus",
		"Vuepay", "  Vuepay-a", "  vuepay-b",
		"Others", "  explicit-others", "  loose-host",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestBuildListing_FlatWhenNoFolders(t *testing.T) {
	l := buildListing(sampleHosts())
	if l.grouped {
		t.Fatal("grouped = true, want false when no host has a folder")
	}
	for _, r := range l.rows {
		if !r.isHost {
			t.Fatalf("unexpected folder row %q in a flat list", r.folder)
		}
	}
}

func TestModel_CursorSkipsFolderRows(t *testing.T) {
	m := New(folderHosts(), "0.1.0", "myhost", "arthur")

	order := []string{"homelab", "nexus", "Vuepay-a", "vuepay-b", "explicit-others", "loose-host"}
	for i, want := range order {
		if got := selectedAlias(t, m); got != want {
			t.Fatalf("step %d: selected %q, want %q", i, got, want)
		}
		m = press(m, tea.KeyDown)
	}
	if got := selectedAlias(t, m); got != "homelab" {
		t.Fatalf("down from last host selected %q, want homelab (wrap)", got)
	}
	m = press(m, tea.KeyUp)
	if got := selectedAlias(t, m); got != "loose-host" {
		t.Fatalf("up from first host selected %q, want loose-host (wrap)", got)
	}
}

func TestModel_PageKeysJumpBetweenFolders(t *testing.T) {
	m := New(folderHosts(), "0.1.0", "myhost", "arthur")

	for i, want := range []string{"nexus", "Vuepay-a", "explicit-others", "homelab"} {
		m = press(m, tea.KeyPgDown)
		if got := selectedAlias(t, m); got != want {
			t.Fatalf("pgdown #%d selected %q, want %q", i+1, got, want)
		}
	}

	m = press(m, tea.KeyPgUp)
	if got := selectedAlias(t, m); got != "explicit-others" {
		t.Fatalf("pgup from first folder selected %q, want explicit-others (wrap)", got)
	}

	// From the middle of a folder, pgup goes to the first host of the
	// previous folder.
	m = press(m, tea.KeyUp) // vuepay-b
	m = press(m, tea.KeyPgUp)
	if got := selectedAlias(t, m); got != "nexus" {
		t.Fatalf("pgup from vuepay-b selected %q, want nexus", got)
	}
}

func TestModel_ViewShowsFoldersAndKeepsHeaderVisible(t *testing.T) {
	m := New(folderHosts(), "0.1.0", "myhost", "arthur")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: reservedLines + 3})
	m = updated.(Model)

	m = press(m, tea.KeyPgDown)
	m = press(m, tea.KeyPgDown) // Vuepay-a, first host of the Vuepay folder
	view := m.View()
	for _, want := range []string{folderIcon + "Vuepay", treeMid + "Vuepay-a", "pgup/pgdn"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "homelab") {
		t.Errorf("View() should have scrolled past homelab:\n%s", view)
	}

	m = press(m, tea.KeyDown)
	if view := m.View(); !strings.Contains(view, treeLast+"vuepay-b") {
		t.Errorf("View() missing %q:\n%s", treeLast+"vuepay-b", view)
	}
}
