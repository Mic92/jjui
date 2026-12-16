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
	if index < 0 {
		return
	}
	m.document.file = index
	m.resetPosition()
	if m.document.presentation == diffPresentation {
		m.goToHunk(pending.hunk)
	}
}

// reload reads the revision again and keeps the cursor where it is.
func (m *Model) reload() tea.Cmd {
	if file := m.currentFile(); file != nil {
		hunk, _ := m.currentHunk()
		m.pending = &position{file: file.Path, hunk: max(hunk, 0)}
	}
	cmd := m.loadRevision(m.changeID())
	if cmd != nil {
		m.document.loadingRevision = m.changeID()
	}
	return cmd
}
