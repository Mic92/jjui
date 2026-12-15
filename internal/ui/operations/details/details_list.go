package details

import (
	"strings"
	"unicode/utf8"

	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/style"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

type FileClickedMsg struct {
	Index int
	Ctrl  bool
	Alt   bool
}

type FileListScrollMsg struct {
	Delta      int
	Horizontal bool
}

type fileMatch struct {
	index int
	start int
	end   int
}

func newFileListScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	return FileListScrollMsg{Delta: delta, Horizontal: horizontal}
}

type DetailsList struct {
	files []*item
	// roots and rows hold the tree and its visible rows; rows is the flat file list outside tree mode.
	roots     []*item
	rows      []*item
	tree      bool
	icons     bool
	collapsed map[string]bool
	// cursor is -1 while the focus is on the change id above the files.
	cursor           int
	listRenderer     *render.ListRenderer
	selectedHint     string
	unselectedHint   string
	ensureCursorView bool
	filtering        bool
	filterQuery      string
	matches          []fileMatch
	isChecked        func(jj.FileName) bool
	toggle           func(jj.FileName)
}

func NewDetailsList(isChecked func(jj.FileName) bool, toggle func(jj.FileName)) *DetailsList {
	d := &DetailsList{
		files:          []*item{},
		cursor:         -1,
		selectedHint:   "",
		unselectedHint: "",
		tree:           config.Current.Revisions.Details.Tree,
		icons:          config.Current.Revisions.Details.Icons,
		collapsed:      map[string]bool{},
		isChecked:      isChecked,
		toggle:         toggle,
	}
	d.listRenderer = render.NewListRenderer(newFileListScrollMsg)
	return d
}

func (d *DetailsList) setItems(files []*item) {
	currentFile := jj.FileName{}
	if current := d.current(); current != nil {
		currentFile = current.fileName
	}
	d.files = files
	d.roots = buildTree(files)
	d.rebuildMatches(currentFile)
	d.listRenderer.SetScrollOffset(0)
	d.ensureCursorView = true
}

func (d *DetailsList) setFilter(query string, enabled bool) {
	currentFile := jj.FileName{}
	if current := d.current(); current != nil {
		currentFile = current.fileName
	}
	d.filtering = enabled
	d.filterQuery = query
	d.rebuildMatches(currentFile)
	d.listRenderer.SetScrollOffset(0)
	d.ensureCursorView = true
}

func (d *DetailsList) rebuildMatches(preferredFile jj.FileName) {
	if d.filtering {
		d.matches = nil
		query := strings.TrimSpace(d.filterQuery)
		for index, item := range d.files {
			start, end, matched := findSubstringFold(item.name, query)
			if matched {
				d.matches = append(d.matches, fileMatch{index: index, start: start, end: end})
			}
		}
	} else {
		d.matches = nil
	}
	if d.tree {
		d.rows = visibleRows(d.roots, d.collapsed)
	} else {
		d.rows = d.files
	}

	visibleLen := d.VisibleLen()
	if visibleLen == 0 {
		d.cursor = -1
		return
	}
	if !preferredFile.IsEmpty() {
		d.cursor = d.closestRow(preferredFile.Path())
		return
	}
	if d.cursor < 0 {
		if d.filtering {
			d.cursor = 0
		}
	} else if d.cursor >= visibleLen {
		d.cursor = visibleLen - 1
	}
}

func (d *DetailsList) navigate(delta int, page bool) {
	if d.VisibleLen() == 0 {
		return
	}

	// Calculate step (convert page scroll to item count)
	step := delta
	if page {
		firstRowIndex := d.listRenderer.FirstRowIndex()
		lastRowIndex := d.listRenderer.LastRowIndex()
		span := max(lastRowIndex-firstRowIndex-1, 1)
		if step < 0 {
			step = -span
		} else {
			step = span
		}
	}

	// Calculate new cursor position
	totalItems := d.VisibleLen()
	newCursor := d.cursor + step
	if newCursor < 0 {
		d.LeaveFiles()
		return
	}
	if newCursor >= totalItems {
		newCursor = totalItems - 1
	}

	d.setCursor(newCursor)
}

// closestRow finds the row for path. When it has none, the directory hiding it
// or the first file below it stands in, so the cursor survives collapsing and
// switching between tree and flat list.
func (d *DetailsList) closestRow(path string) int {
	enclosing, enclosingLen, below := -1, 0, -1
	for index := range d.VisibleLen() {
		candidate := d.itemAt(index).fileName.Path()
		switch {
		case candidate == path:
			return index
		case strings.HasSuffix(candidate, "/") && strings.HasPrefix(path, candidate) && len(candidate) > enclosingLen:
			enclosing, enclosingLen = index, len(candidate)
		case below < 0 && strings.HasSuffix(path, "/") && strings.HasPrefix(candidate, path):
			below = index
		}
	}
	return max(enclosing, below, 0)
}

func (d *DetailsList) showsTree() bool {
	return d.tree && !d.filtering
}

func (d *DetailsList) rebuildRows() {
	currentFile := jj.FileName{}
	if current := d.current(); current != nil {
		currentFile = current.fileName
	}
	d.rebuildMatches(currentFile)
	d.ensureCursorView = true
}

func (d *DetailsList) toggleTree() {
	if d.filtering {
		return
	}
	d.tree = !d.tree
	if current := d.current(); current != nil && d.tree {
		path := current.fileName.Path()
		for i, r := range path {
			if r == '/' {
				delete(d.collapsed, path[:i+1])
			}
		}
	}
	d.rebuildRows()
}

func (d *DetailsList) toggleCollapse() {
	current := d.current()
	if current == nil || !current.dir || !d.showsTree() {
		return
	}
	path := current.fileName.Path()
	d.collapsed[path] = !d.collapsed[path]
	d.rebuildRows()
}

func (d *DetailsList) setAllCollapsed(collapsed bool) {
	if !d.showsTree() {
		return
	}
	clear(d.collapsed)
	if collapsed {
		var mark func(nodes []*item)
		mark = func(nodes []*item) {
			for _, node := range nodes {
				if node.dir {
					d.collapsed[node.fileName.Path()] = true
					mark(node.children)
				}
			}
		}
		mark(d.roots)
	}
	d.rebuildRows()
}

// underCursor reports whether the cursor is on the item or on a directory containing it.
func (d *DetailsList) underCursor(it *item) bool {
	current := d.current()
	if current == nil {
		return false
	}
	return current == it || (current.dir && strings.HasPrefix(it.fileName.Path(), current.fileName.Path()))
}

// checked reports whether a file, or every file below a directory, is checked.
func (d *DetailsList) checked(it *item) bool {
	for _, leaf := range it.leaves() {
		if !d.isChecked(leaf.fileName) {
			return false
		}
	}
	return true
}

// toggleItem checks every file below a directory unless all of them already are.
func (d *DetailsList) toggleItem(it *item) {
	target := !d.checked(it)
	for _, leaf := range it.leaves() {
		if d.isChecked(leaf.fileName) != target {
			d.toggle(leaf.fileName)
		}
	}
}

// LeaveFiles moves the cursor to the change id and unchecks the files, which are only checked while a file is focused.
func (d *DetailsList) LeaveFiles() {
	d.cursor = -1
	for _, item := range d.files {
		if d.isChecked(item.fileName) {
			d.toggle(item.fileName)
		}
	}
}

func (d *DetailsList) setCursor(index int) {
	if index >= 0 && index < d.VisibleLen() {
		d.cursor = index
		d.ensureCursorView = true
	}
}

func (d *DetailsList) current() *item {
	return d.itemAt(d.cursor)
}

func (d *DetailsList) itemAt(index int) *item {
	if index < 0 || index >= d.VisibleLen() {
		return nil
	}
	if d.filtering {
		return d.files[d.matches[index].index]
	}
	return d.rows[index]
}

// RenderFileList renders the file list to a DisplayContext
func (d *DetailsList) RenderFileList(dl *render.DisplayContext, viewRect layout.Box) {
	if d.VisibleLen() == 0 {
		return
	}

	// Measure function - all items have height 1
	measure := func(index int) int {
		return 1
	}

	textStyle := theme.DefaultPalette.Get("revisions", "details", "text", false)

	// Render function - renders each visible item
	renderItem := func(dl *render.DisplayContext, index int, rect layout.Rectangle) {
		item := d.itemAt(index)
		if item == nil {
			return
		}
		isSelected := index == d.cursor

		baseStyle := d.getStatusStyle(item.status, isSelected)
		if !isSelected {
			baseStyle = baseStyle.Background(textStyle.GetBackground())
		}
		background := style.Style{}.Background(baseStyle.GetBackground())
		dl.AddFill(rect, ' ', background, 0)
		if isSelected {
			cursor := tea.NewCursor(0, 0)
			cursor.Shape = tea.CursorBlock
			cursor.Blink = false
			dl.SetPassiveCursorAt(cursor, rect.Min.X, rect.Min.Y, 0)
		}

		tb := dl.Text(rect.Min.X, rect.Min.Y, 0)
		var match *fileMatch
		if d.filtering {
			match = &d.matches[index]
		}
		d.renderItemContent(tb, item, match, baseStyle, isSelected)
		tb.Done()
	}

	clickMsg := func(index int, mouse tea.Mouse) tea.Msg {
		return FileClickedMsg{
			Index: index,
			Ctrl:  mouse.Mod&tea.ModCtrl != 0,
			Alt:   mouse.Mod&tea.ModAlt != 0,
		}
	}

	d.listRenderer.Render(
		dl,
		viewRect,
		d.VisibleLen(),
		d.cursor,
		d.ensureCursorView,
		measure,
		renderItem,
		clickMsg,
	)
	d.listRenderer.RegisterScroll(dl, viewRect)
}

// renderItemContent renders a single item to a string
func (d *DetailsList) renderItemContent(tb *render.TextBuilder, item *item, match *fileMatch, s style.Style, selected bool) {
	checked := d.checked(item)
	tb.Styled(" ", s)
	titleStyle := s
	if checked {
		titleStyle = theme.DefaultPalette.Get("revisions", "", "checked", false).Inherit(s)
	}
	marker, name := item.statusChar(), item.name
	if d.showsTree() {
		name = item.label
		if item.dir {
			marker = "▼"
			if d.collapsed[item.fileName.Path()] {
				marker = "▶"
			}
		}
		marker = strings.Repeat("  ", item.depth) + marker
	}
	if d.icons {
		marker += " " + iconFor(item)
	}
	tb.Styled(marker+" ", titleStyle)
	if match == nil || match.start == match.end {
		tb.Styled(name, titleStyle)
	} else {
		matchStyle := detailsPaletteStyle("matched", selected)
		tb.Styled(name[:match.start], titleStyle)
		tb.Styled(name[match.start:match.end], matchStyle)
		tb.Styled(name[match.end:], titleStyle)
	}
	tb.Styled(" ", s)
	if d.showsTree() && item.renamedFrom != "" {
		tb.Styled("← "+item.renamedFrom+" ", detailsPaletteStyle("dimmed", selected))
	}

	// Add conflict marker
	if item.conflict {
		conflictMarkerStyle := detailsPaletteStyle("conflict", selected)
		tb.Styled("conflict ", conflictMarkerStyle)
	}

	// Add hint
	hint := ""
	if d.selectedHint != "" || d.unselectedHint != "" {
		hint = d.unselectedHint
		if checked || (!d.hasSelectedItems() && d.underCursor(item)) {
			hint = d.selectedHint
		}
	}
	if hint != "" {
		hintStyle := detailsPaletteStyle("dimmed", selected)
		tb.Styled(hint, hintStyle)
	}
}

func (d *DetailsList) getStatusStyle(s status, selected bool) style.Style {
	role := "text"
	switch s {
	case Added:
		role = "added"
	case Deleted:
		role = "deleted"
	case Modified:
		role = "modified"
	case Renamed:
		role = "renamed"
	case Copied:
		role = "copied"
	}
	return detailsPaletteStyle(role, selected)
}

func detailsPaletteStyle(role string, selected bool) style.Style {
	if selected {
		return theme.DefaultPalette.GetBlended("revisions", "details", role, true)
	}
	return theme.DefaultPalette.Get("revisions", "details", role, false)
}

// Scroll handles mouse wheel scrolling
func (d *DetailsList) Scroll(delta int) {
	d.ensureCursorView = false
	d.listRenderer.SetScrollOffset(d.listRenderer.ScrollOffset() + delta)
}

func (d *DetailsList) rangeSelect(from, to int) {
	lo := min(from, to)
	hi := max(from, to)
	for i := lo; i <= hi; i++ {
		// The files of an open directory are rows of their own.
		if item := d.itemAt(i); item != nil && (!item.dir || d.collapsed[item.fileName.Path()]) {
			d.toggleItem(item)
		}
	}
}

func (d *DetailsList) toggleSelection() {
	if current := d.current(); current != nil {
		d.toggleItem(current)
	}
}

func (d *DetailsList) invertSelection() {
	if !d.hasSelectedItems() {
		current := d.current()
		if current == nil {
			return
		}
		d.toggleItem(current)
	}
	for _, item := range d.files {
		d.toggle(item.fileName)
	}
}

func (d *DetailsList) Len() int {
	if d.files == nil {
		return 0
	}
	return len(d.files)
}

func (d *DetailsList) VisibleLen() int {
	if d.filtering {
		return len(d.matches)
	}
	return len(d.rows)
}

func findSubstringFold(candidate, query string) (int, int, bool) {
	if query == "" {
		return 0, 0, true
	}

	queryRunes := utf8.RuneCountInString(query)
	offsets := make([]int, 0, utf8.RuneCountInString(candidate)+1)
	for offset := range candidate {
		offsets = append(offsets, offset)
	}
	offsets = append(offsets, len(candidate))
	for start := 0; start+queryRunes < len(offsets); start++ {
		startByte := offsets[start]
		endByte := offsets[start+queryRunes]
		if strings.EqualFold(candidate[startByte:endByte], query) {
			return startByte, endByte, true
		}
	}
	return 0, 0, false
}

func (d *DetailsList) hasSelectedItems() bool {
	for _, item := range d.files {
		if d.isChecked(item.fileName) {
			return true
		}
	}
	return false
}
