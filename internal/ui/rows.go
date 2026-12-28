package ui

import (
	"sort"
	"strings"

	"github.com/arthurwdev/lab4app-ssh-menu/internal/sshconfig"
)

// ungroupedFolder holds every host that has no "# Folder" comment. It is
// always listed last. A folder explicitly named the same way is merged
// into it.
const ungroupedFolder = "Others"

// row is one line of the scrollable list: either a folder header or a host.
type row struct {
	isHost bool
	folder string         // folder name, for header rows
	count  int            // number of hosts in the folder, for header rows
	host   sshconfig.Host // the host, for host rows
	last   bool           // true for the last host of its folder
}

// listing is the full list shown in the menu, already grouped and sorted.
type listing struct {
	rows         []row
	hostRows     []int // index in rows of every host row, in display order
	folderStarts []int // index in hostRows of the first host of each folder
	grouped      bool  // false when no host has a folder: the list is flat
}

// buildListing sorts hosts alphabetically by alias and, when at least one
// host has a folder, groups them under folder header rows. Folders are
// sorted alphabetically, with ungroupedFolder always last.
func buildListing(hosts []sshconfig.Host) listing {
	sorted := make([]sshconfig.Host, len(hosts))
	copy(sorted, hosts)
	sort.SliceStable(sorted, func(i, j int) bool {
		return lessFold(sorted[i].Alias, sorted[j].Alias)
	})

	var l listing
	for _, h := range sorted {
		if h.Folder != "" {
			l.grouped = true
			break
		}
	}

	if !l.grouped {
		for i, h := range sorted {
			l.rows = append(l.rows, row{isHost: true, host: h})
			l.hostRows = append(l.hostRows, i)
		}
		if len(sorted) > 0 {
			l.folderStarts = []int{0}
		}
		return l
	}

	byFolder := map[string][]sshconfig.Host{}
	var names []string
	for _, h := range sorted {
		name := folderName(h)
		if _, ok := byFolder[name]; !ok {
			names = append(names, name)
		}
		byFolder[name] = append(byFolder[name], h)
	}
	sort.SliceStable(names, func(i, j int) bool {
		if names[i] == ungroupedFolder || names[j] == ungroupedFolder {
			return names[j] == ungroupedFolder && names[i] != ungroupedFolder
		}
		return lessFold(names[i], names[j])
	})

	for _, name := range names {
		group := byFolder[name]
		l.rows = append(l.rows, row{folder: name, count: len(group)})
		l.folderStarts = append(l.folderStarts, len(l.hostRows))
		for i, h := range group {
			l.hostRows = append(l.hostRows, len(l.rows))
			l.rows = append(l.rows, row{isHost: true, host: h, last: i == len(group)-1})
		}
	}
	return l
}

func folderName(h sshconfig.Host) string {
	if h.Folder == "" || strings.EqualFold(h.Folder, ungroupedFolder) {
		return ungroupedFolder
	}
	return h.Folder
}

// lessFold compares case-insensitively, falling back to a case-sensitive
// comparison so the order is stable and deterministic.
func lessFold(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		return la < lb
	}
	return a < b
}

// folderOf returns the index in folderStarts of the folder that contains
// the host at position cursor (an index in hostRows).
func (l listing) folderOf(cursor int) int {
	idx := 0
	for i, start := range l.folderStarts {
		if start <= cursor {
			idx = i
		}
	}
	return idx
}
