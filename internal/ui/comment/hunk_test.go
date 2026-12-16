package comment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const threeHunkPatch = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,3 +1,4 @@
 one
+added
 two
 three
@@ -10,4 +11,3 @@ func place() {
 ten
-eleven
 twelve
 thirteen
@@ -20,3 +20,3 @@ func names() {
 twenty
-old
+new
 last`

func TestParseGitPatchCollectsHunks(t *testing.T) {
	files := parseGitPatch(threeHunkPatch)
	require.Len(t, files, 1)
	hunks := files[0].Hunks
	require.Len(t, hunks, 3)
	assert.NotEqual(t, hunks[0].Key, hunks[1].Key)
	for hunk := range hunks {
		hunks[hunk].Key = ""
	}

	assert.Equal(t, patchHunk{Header: 0, End: 5, Added: 1, EditLine: 2}, hunks[0])
	assert.Equal(t, patchHunk{
		Header: 5, End: 10, Section: "func place() {", Removed: 1, EditLine: 11, RemovedOnly: true,
	}, hunks[1])
	assert.Equal(t, patchHunk{
		Header: 10, End: 15, Section: "func names() {", Added: 1, Removed: 1, EditLine: 21,
	}, hunks[2])

	assert.Equal(t, 2, hunks[0].firstChange(files[0].Lines))
	assert.Equal(t, 7, hunks[1].firstChange(files[0].Lines))
	assert.Equal(t, -1, patchFile{}.hunkAt(0))
	assert.Equal(t, 1, files[0].hunkAt(9))
	assert.Equal(t, 2, files[0].hunkAt(10))
}

func TestHunkRemovingTheFirstLinesOpensAtTheTop(t *testing.T) {
	files := parseGitPatch(`diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,2 +1 @@
-gone
 kept`)
	require.Len(t, files[0].Hunks, 1)
	assert.Equal(t, 0, files[0].Hunks[0].EditLine)
	assert.True(t, files[0].Hunks[0].RemovedOnly)
}

func hunkTestModel(t *testing.T) *Model {
	t.Helper()
	files := patchFiles(parseGitPatch(threeHunkPatch + `
diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1 +1 @@
-b
+B`))
	model := &Model{document: reviewDocument{revision: "commit", files: files}, selectionAnchor: -1}
	model.resetPosition()
	return model
}

func TestCursorMovesByHunkAndStopsAtTheLastOne(t *testing.T) {
	model := hunkTestModel(t)
	assert.Equal(t, 2, model.cursor, "starts on the first change, not the first line")

	model.HandleIntent(intents.CommentMove{Delta: 1})
	assert.Equal(t, 7, model.cursor)
	model.HandleIntent(intents.CommentMove{Delta: 1})
	model.HandleIntent(intents.CommentMove{Delta: 1})
	assert.Equal(t, 12, model.cursor)
	assert.Equal(t, 0, model.document.file, "the next file needs its own key")

	model.HandleIntent(intents.CommentMove{Delta: -1})
	assert.Equal(t, 7, model.cursor)
}

func TestLineModeMovesByLineAndHunkModeSnapsBack(t *testing.T) {
	model := hunkTestModel(t)
	model.HandleIntent(intents.CommentMove{Delta: 1})

	model.HandleIntent(intents.CommentToggleLineMode{})
	model.HandleIntent(intents.CommentMove{Delta: 1})
	model.HandleIntent(intents.CommentMove{Delta: 1})
	assert.Equal(t, 9, model.cursor)

	model.HandleIntent(intents.CommentToggleLineMode{})
	assert.Equal(t, 7, model.cursor)
}

func TestEditLineFollowsTheCursor(t *testing.T) {
	model := hunkTestModel(t)
	assert.Equal(t, 2, model.editLine())

	model.HandleIntent(intents.CommentMove{Delta: 1})
	assert.Equal(t, 11, model.editLine(), "a removal opens on the line it follows")

	model.HandleIntent(intents.CommentMove{Delta: 1})
	model.HandleIntent(intents.CommentToggleLineMode{})
	model.HandleIntent(intents.CommentMove{Delta: 1})
	model.HandleIntent(intents.CommentMove{Delta: 1})
	assert.Equal(t, 22, model.editLine())
}

func TestHunkTitleSaysWhereItIsAndWhatItChanges(t *testing.T) {
	model := hunkTestModel(t)
	rows := strings.Split(ansi.Strip(test.RenderImmediate(model, 50, 12)), "\n")

	assert.Contains(t, rows[0], "hunk 1/3")
	assert.Equal(t, "┃ [ ] 1/3  line 2"+strings.Repeat(" ", 31)+"+1", rows[1])
	assert.True(t, strings.HasPrefix(rows[3], "┃    1    1 │ one"), rows[3])
	assert.Equal(t, "", strings.TrimSpace(rows[7]), "hunks are set apart")
	assert.Equal(t, "  [ ] 2/3  after line 11 · func place() {"+strings.Repeat(" ", 7)+"-1", rows[8])
}

func TestOpenOnStartsAtTheGivenFile(t *testing.T) {
	model := hunkTestModel(t)
	model.OpenOn("b.go")
	model.restorePosition()
	assert.Equal(t, "b.go", model.currentFile().Path)
	assert.Equal(t, 1, model.cursor)
}

func TestEditTargetIsTheFileOnDiskWhenItMatches(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("\nsame\n"), 0o644))

	target, err := prepareEditTarget(root, "a.go", 3, []byte("\nsame\n"))
	require.NoError(t, err)
	assert.Equal(t, editTarget{Path: "a.go", Line: 3}, target)
}

func TestEditTargetIsAReadOnlyCopyWhenTheFileOnDiskDiffers(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("newer\n"), 0o644))

	target, err := prepareEditTarget(root, "a.go", 3, []byte("older\n"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(target.Copy) })

	assert.Equal(t, "a.go", filepath.Base(target.Path))
	content, err := os.ReadFile(target.Path)
	require.NoError(t, err)
	assert.Equal(t, "older\n", string(content))
	info, err := os.Stat(target.Path)
	require.NoError(t, err)
	assert.Zero(t, info.Mode().Perm()&0o222, "nobody should edit a copy by mistake")
}

func renderedRows(model *Model, width, height int) []string {
	rows := strings.Split(ansi.Strip(test.RenderImmediate(model, width, height)), "\n")
	for row := range rows {
		rows[row] = strings.TrimRight(rows[row], " ")
	}
	return rows
}

func TestSpaceChecksTheHunkAndMovesOn(t *testing.T) {
	model := hunkTestModel(t)
	model.HandleIntent(intents.CommentToggleSelect{})

	assert.Equal(t, 7, model.cursor, "moves to the next hunk like checking a file does")
	rows := renderedRows(model, 50, 12)
	assert.Contains(t, rows[0], "1 checked")
	assert.True(t, strings.HasPrefix(rows[1], "  [x] 1/3"), rows[1])
	assert.Equal(t, "          2 ✓ added", rows[4])

	model.HandleIntent(intents.CommentMove{Delta: -1})
	model.HandleIntent(intents.CommentToggleSelect{})
	assert.True(t, model.checks.empty(), "space on a checked hunk unchecks it")
}

func TestRangeChecksOnlyItsChangedLines(t *testing.T) {
	model := hunkTestModel(t)
	model.goToHunk(2)
	// The last hunk is: context, removed, added, context.
	model.HandleIntent(intents.CommentToggleRange{})
	assert.True(t, model.lineMode, "a range is made of lines")
	model.HandleIntent(intents.CommentMove{Delta: 1})
	model.HandleIntent(intents.CommentMove{Delta: 1})
	model.HandleIntent(intents.CommentToggleSelect{})

	file := model.currentFile()
	checked, total := model.checks.checkedIn(file, 10, 15)
	assert.Equal(t, 2, checked)
	assert.Equal(t, 2, total)
	assert.Equal(t, -1, model.selectionAnchor, "the range ends once it is checked")

	model.HandleIntent(intents.CommentToggleLineMode{})
	model.goToHunk(2)
	model.HandleIntent(intents.CommentToggleLineMode{})
	model.HandleIntent(intents.CommentToggleSelect{})
	rows := renderedRows(model, 50, 30)
	assert.True(t, strings.Contains(strings.Join(rows, "\n"), "[~] 3/3"), "one of two lines is a partial check")
}

func TestInvertChecksTheWholeFileWhenNothingIsChecked(t *testing.T) {
	model := hunkTestModel(t)
	model.HandleIntent(intents.CommentInvertSelection{})
	assert.Equal(t, 3, model.checks.hunks("a.go"))

	model.HandleIntent(intents.CommentFileNavigate{Delta: 1})
	model.HandleIntent(intents.CommentToggleSelect{})
	rows := renderedRows(model, 80, 5)
	assert.Contains(t, rows[0], "1 checked + 3 in 1 other file")
}

func TestEscClearsChecksBeforeItClosesTheView(t *testing.T) {
	model := hunkTestModel(t)
	model.HandleIntent(intents.CommentToggleSelect{})

	cmd, _ := model.HandleIntent(intents.Cancel{})
	assert.Nil(t, cmd)
	assert.True(t, model.checks.empty())

	cmd, _ = model.HandleIntent(intents.Cancel{})
	assert.NotNil(t, cmd, "now it closes")
}

func TestCollapsedShowsOnlyTitlesAndStillChecks(t *testing.T) {
	model := hunkTestModel(t)
	model.HandleIntent(intents.CommentCollapseAll{Collapse: true})
	model.HandleIntent(intents.CommentMove{Delta: 1})
	model.HandleIntent(intents.CommentToggleSelect{})

	rows := renderedRows(model, 50, 6)
	assert.True(t, strings.HasPrefix(rows[1], "  [ ] 1/3"), rows[1])
	assert.True(t, strings.HasPrefix(rows[2], "  [x] 2/3"), rows[2])
	assert.True(t, strings.HasPrefix(rows[3], "┃ [ ] 3/3"), rows[3])

	model.HandleIntent(intents.CommentCollapseAll{})
	assert.Len(t, renderedRows(model, 50, 30), 30)
	assert.Contains(t, strings.Join(renderedRows(model, 50, 30), "\n"), "│ twelve")
}

func TestChecksSurviveAReloadUnlessTheirHunkChanged(t *testing.T) {
	model := hunkTestModel(t)
	model.HandleIntent(intents.CommentInvertSelection{})

	// The first hunk is gone and the last one reads differently.
	reloaded := patchFiles(parseGitPatch(`diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -9,4 +9,3 @@ func place() {
 ten
-eleven
 twelve
 thirteen
@@ -19,3 +18,3 @@ func names() {
 twenty
-old
+newer
 last`))
	assert.Equal(t, 2, model.checks.prune(reloaded))
	assert.Equal(t, 1, model.checks.hunks("a.go"), "the hunk that only moved keeps its check")
}
