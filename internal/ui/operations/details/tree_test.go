package details

import (
	"strings"
	"testing"

	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func treeItems(paths ...string) []*item {
	var items []*item
	for _, p := range paths {
		items = append(items, &item{status: Modified, name: p, fileName: jj.NewFileName(p)})
	}
	return items
}

func newTreeList(paths ...string) *DetailsList {
	list := newTestDetailsList()
	list.tree = true
	list.setItems(treeItems(paths...))
	return list
}

func rowPaths(list *DetailsList) []string {
	var paths []string
	for i := range list.VisibleLen() {
		paths = append(paths, list.itemAt(i).fileName.Path())
	}
	return paths
}

func renderList(list *DetailsList) []string {
	dl := render.NewDisplayContext()
	height := list.VisibleLen()
	list.RenderFileList(dl, layout.NewBox(layout.Rect(0, 0, 60, height)))
	lines := strings.Split(test.RenderDisplay(dl, 60, height), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

func TestTree_GroupsFilesUnderDirectoriesFirst(t *testing.T) {
	list := newTreeList("README.md", "cmd/main.go", "internal/ui/a.go", "internal/ui/b.go", "internal/x.go")

	assert.Equal(t, []string{
		"cmd/", "cmd/main.go",
		"internal/", "internal/ui/", "internal/ui/a.go", "internal/ui/b.go", "internal/x.go",
		"README.md",
	}, rowPaths(list))
}

func TestTree_SingleChildDirectoriesShareARow(t *testing.T) {
	list := newTreeList("a/b/c/one.go", "a/b/c/two.go", "z.go")

	assert.Equal(t, []string{"a/b/c/", "a/b/c/one.go", "a/b/c/two.go", "z.go"}, rowPaths(list))
	assert.Equal(t, []string{
		" ▼ a/b/c",
		"   M one.go",
		"   M two.go",
		" M z.go",
	}, renderList(list))
}

func TestTree_FileAndDirectoryMayShareAName(t *testing.T) {
	list := newTreeList("a", "a/b.go")

	assert.Equal(t, []string{"a/", "a/b.go", "a"}, rowPaths(list))
}

func TestTree_CollapseHidesContentsAndSurvivesReload(t *testing.T) {
	list := newTreeList("a/one.go", "a/sub/two.go", "b.go")
	list.setCursor(0)

	list.toggleCollapse()

	assert.Equal(t, []string{"a/", "b.go"}, rowPaths(list))
	assert.Equal(t, " ▶ a", renderList(list)[0])

	list.setItems(treeItems("a/one.go", "a/sub/two.go", "b.go"))
	assert.Equal(t, []string{"a/", "b.go"}, rowPaths(list))
	assert.Equal(t, "a/", list.current().fileName.Path())

	list.toggleCollapse()
	assert.Len(t, rowPaths(list), 5)
}

func TestTree_CollapseAllKeepsCursorOnEnclosingDirectory(t *testing.T) {
	list := newTreeList("a/sub/deep/one.go", "a/two.go", "b.go")
	list.setCursor(2)
	require.Equal(t, "a/sub/deep/one.go", list.current().fileName.Path())

	list.setAllCollapsed(true)

	assert.Equal(t, []string{"a/", "b.go"}, rowPaths(list))
	assert.Equal(t, "a/", list.current().fileName.Path())

	list.setAllCollapsed(false)
	assert.Len(t, rowPaths(list), 5)
	assert.Equal(t, "a/", list.current().fileName.Path())
}

func TestTree_ToggleKeepsTheFileUnderTheCursor(t *testing.T) {
	list := newTreeList("a/one.go", "a/two.go", "b.go")
	list.setCursor(2)
	require.Equal(t, "a/two.go", list.current().fileName.Path())

	list.toggleTree()
	assert.Equal(t, []string{"a/one.go", "a/two.go", "b.go"}, rowPaths(list))
	assert.Equal(t, "a/two.go", list.current().fileName.Path())

	list.toggleTree()
	list.setCursor(0)
	list.toggleCollapse()
	list.toggleTree()
	assert.Equal(t, "a/one.go", list.current().fileName.Path(), "a directory maps to its first file")

	list.setCursor(1)
	list.toggleTree()
	assert.Equal(t, "a/two.go", list.current().fileName.Path(), "the tree opens up to the file")
}

func TestTree_TogglingADirectoryChecksItsFiles(t *testing.T) {
	list := newTreeList("a/one.go", "a/sub/two.go", "b.go")
	list.setCursor(0)

	list.toggleSelection()
	assert.True(t, list.isChecked(jj.NewFileName("a/one.go")))
	assert.True(t, list.isChecked(jj.NewFileName("a/sub/two.go")))
	assert.False(t, list.isChecked(jj.NewFileName("b.go")))
	assert.False(t, list.isChecked(jj.NewFileName("a/")), "only files are ever checked")

	list.toggle(jj.NewFileName("a/one.go"))
	list.toggleSelection()
	assert.True(t, list.isChecked(jj.NewFileName("a/one.go")), "a partly checked directory gets completed")

	list.toggleSelection()
	assert.False(t, list.hasSelectedItems())
}

func TestTree_RangeSelectTogglesEachFileOnce(t *testing.T) {
	list := newTreeList("a/one.go", "a/two.go", "b/three.go")
	list.setCursor(3)
	list.toggleCollapse()
	require.Equal(t, []string{"a/", "a/one.go", "a/two.go", "b/"}, rowPaths(list))

	list.rangeSelect(0, 3)

	for _, file := range list.files {
		assert.True(t, list.isChecked(file.fileName), file.fileName.Path())
	}
}

func TestTree_FilterFallsBackToFlatList(t *testing.T) {
	list := newTreeList("a/one.go", "a/two.go", "b.go")

	list.setFilter("o", true)
	assert.Equal(t, []string{"a/one.go", "a/two.go", "b.go"}, rowPaths(list))
	assert.Contains(t, renderList(list)[0], "M a/one.go")

	list.setFilter("", false)
	assert.Equal(t, "a/", rowPaths(list)[0])
}

func TestTree_IconsAndRenameSource(t *testing.T) {
	list := newTestDetailsList()
	list.tree = true
	list.icons = true
	list.setItems([]*item{
		{status: Renamed, name: "{old => a}/main.go", renamedFrom: "old/main.go", fileName: jj.NewFileName("a/main.go")},
	})

	assert.Equal(t, []string{
		" ▼ " + directoryIcon + " a",
		"   R " + extIcons[".go"] + " main.go ← old/main.go",
	}, renderList(list))

	list.toggleTree()
	assert.Equal(t, []string{" R " + extIcons[".go"] + " {old => a}/main.go"}, renderList(list))
}
