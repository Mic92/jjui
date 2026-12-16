package comment

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// hunkMode is whether the cursor moves by hunk. A file without hunks, such as
// a pure rename, only has lines.
func (m *Model) hunkMode() bool {
	file := m.currentFile()
	return !m.lineMode && m.document.presentation == diffPresentation &&
		file != nil && file.Patch != nil && len(file.Patch.Hunks) > 0
}

// currentHunk is the hunk the cursor is in, or -1.
func (m *Model) currentHunk() (int, *patchHunk) {
	file := m.currentFile()
	if file == nil || file.Patch == nil || m.document.presentation != diffPresentation {
		return -1, nil
	}
	hunk := file.Patch.hunkAt(m.cursor)
	if hunk < 0 {
		return -1, nil
	}
	return hunk, &file.Patch.Hunks[hunk]
}

func (m *Model) moveHunk(delta int) {
	hunk, _ := m.currentHunk()
	if hunk < 0 {
		return
	}
	m.goToHunk(hunk + delta)
	if _, ok := m.focusedCommentAtCursor(); !ok {
		m.clearFocusedComment()
	}
}

// goToHunk puts the cursor on the nearest existing hunk to index.
func (m *Model) goToHunk(index int) {
	file := m.currentFile()
	if file == nil || file.Patch == nil || len(file.Patch.Hunks) == 0 {
		return
	}
	index = max(0, min(index, len(file.Patch.Hunks)-1))
	m.cursor = file.Patch.Hunks[index].firstChange(file.Patch.Lines)
	m.selectionAnchor = -1
	m.ensureCursorVisible()
}

// snapToHunk keeps the cursor on the first change of its hunk in hunk mode.
func (m *Model) snapToHunk() {
	if !m.hunkMode() {
		return
	}
	if hunk, _ := m.currentHunk(); hunk >= 0 {
		m.goToHunk(hunk)
	}
}

// selectHunkChanges selects the changed lines of the hunk in hunk mode, so a
// comment made there covers them.
func (m *Model) selectHunkChanges() {
	_, hunk := m.currentHunk()
	if !m.hunkMode() || hunk == nil {
		return
	}
	lines := m.currentFile().Patch.Lines
	last := hunk.firstChange(lines)
	for index := last; index < hunk.End; index++ {
		if lines[index].Kind == lineAdded || lines[index].Kind == lineRemoved {
			last = index
		}
	}
	m.selectionAnchor = hunk.firstChange(lines)
	m.cursor = last
}

// restorePosition moves to the pending position after a load.
func (m *Model) restorePosition() {
	pending := m.pending
	m.pending = nil
	if pending == nil {
		return
	}
	index := slices.IndexFunc(m.document.files, func(file fileItem) bool {
		return file.Path == pending.file
	})
	hunk := pending.hunk
	if index < 0 {
		// Its changes are gone, so move on to the file that took its place.
		index, hunk = min(pending.index, len(m.document.files)-1), 0
	}
	if index < 0 {
		return
	}
	m.document.file = index
	m.resetPosition()
	if m.document.presentation == diffPresentation {
		m.goToHunk(hunk)
	}
}

// reload reads the revision again and keeps the cursor where it is.
func (m *Model) reload() tea.Cmd {
	if file := m.currentFile(); file != nil {
		hunk, _ := m.currentHunk()
		m.pending = &position{file: file.Path, index: m.document.file, hunk: max(hunk, 0)}
	}
	cmd := m.loadRevision(m.changeID())
	if cmd != nil {
		m.document.loadingRevision = m.changeID()
	}
	return cmd
}

// toggleSelect checks what the cursor is on and moves on, as checking a file
// in the details view does.
func (m *Model) toggleSelect() {
	file := m.currentFile()
	_, hunk := m.currentHunk()
	if file == nil || hunk == nil {
		return
	}
	if m.hunkMode() {
		m.checks.toggle(file, hunk.Header, hunk.End)
		m.moveHunk(1)
		return
	}
	start, end := m.cursor, m.cursor
	if m.selectionAnchor >= 0 {
		start, end = min(m.selectionAnchor, m.cursor), max(m.selectionAnchor, m.cursor)
	}
	m.checks.toggle(file, start, end+1)
	m.endRange()
	m.cursor = end
	m.moveCursor(1, false)
}

// toggleRange starts a selection that moving the cursor extends, or ends it.
func (m *Model) toggleRange() {
	if m.rangeMode && m.selectionAnchor >= 0 {
		m.endRange()
		return
	}
	m.lineMode = true
	m.collapsed = false
	m.rangeMode = true
	m.selectionAnchor = m.cursor
	m.ensureCursorVisible()
}

func (m *Model) endRange() {
	m.rangeMode = false
	m.selectionAnchor = -1
}

func (m *Model) setCollapsed(collapsed bool) {
	m.collapsed = collapsed
	if collapsed {
		m.lineMode = false
		m.endRange()
		m.snapToHunk()
	}
	m.ensureCursorVisible()
}

func plural(count int, noun string) string {
	if count == 1 {
		return noun
	}
	return noun + "s"
}
