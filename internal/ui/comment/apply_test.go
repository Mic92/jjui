package comment

import (
	"testing"

	"github.com/idursun/jjui/internal/hunktool"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A diff without context lines: an insertion, a replacement and a removal.
const (
	planLeft  = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"
	planRight = "one\nADDED\ntwo\nthree\nfour\nfive\nsix\nseven\nEIGHT\nnine\n"
	planPatch = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,0 +2 @@
+ADDED
@@ -8 +9 @@
-eight
+EIGHT
@@ -10 +10,0 @@
-ten
diff --git a/old.txt b/new.txt
rename from old.txt
rename to new.txt
--- a/old.txt
+++ b/new.txt
@@ -1 +1 @@
-x
+y
diff --git a/mode.sh b/mode.sh
old mode 100644
new mode 100755`
)

func planTestModel() *Model {
	files := patchFiles(parseGitPatch(planPatch))
	model := &Model{document: reviewDocument{revision: "commit", files: files}, selectionAnchor: -1}
	model.resetPosition()
	return model
}

func composed(t *testing.T, plan hunktool.Plan) string {
	t.Helper()
	require.NotEmpty(t, plan.Files)
	require.Equal(t, "a.txt", plan.Files[0].NewPath)
	require.False(t, plan.Files[0].Keep)
	content, err := hunktool.Compose([]byte(planLeft), []byte(planRight), plan.Files[0].Lines)
	require.NoError(t, err)
	return string(content)
}

func TestPlanTakesTheSelectionOrEverythingElse(t *testing.T) {
	model := planTestModel()
	model.goToHunk(1)
	selection := model.selection()
	assert.Equal(t, "1 hunk in a.txt", model.describe(selection))

	taken := buildPlan(model.document.files, selection, false)
	assert.Len(t, taken.Files, 1, "files without a check are left alone")
	assert.Equal(t, "one\ntwo\nthree\nfour\nfive\nsix\nseven\nEIGHT\nnine\nten\n", composed(t, taken))

	rest := buildPlan(model.document.files, selection, true)
	assert.Equal(t, "one\nADDED\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\n", composed(t, rest))
	assert.Equal(t, []hunktool.File{
		{OldPath: "old.txt", NewPath: "new.txt", Keep: true},
		{OldPath: "mode.sh", NewPath: "mode.sh", Keep: true},
	}, rest.Files[1:], "restoring one hunk keeps every other change")
}

func TestPlanForOneLineOfAReplacement(t *testing.T) {
	model := planTestModel()
	model.goToHunk(1)
	model.HandleIntent(intents.CommentToggleLineMode{})

	// The cursor is on the removed line of the replacement.
	rest := buildPlan(model.document.files, model.selection(), true)
	assert.Equal(t, "one\nADDED\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nEIGHT\nnine\n", composed(t, rest))
}

func TestPlanTakesARenamedFileWhole(t *testing.T) {
	model := planTestModel()
	model.HandleIntent(intents.CommentFileNavigate{Delta: 1})
	model.HandleIntent(intents.CommentToggleLineMode{})
	selection := model.selection()

	taken := buildPlan(model.document.files, selection, false)
	assert.Equal(t, []hunktool.File{{OldPath: "old.txt", NewPath: "new.txt", Keep: true}}, taken.Files)

	rest := buildPlan(model.document.files, selection, true)
	for _, file := range rest.Files {
		assert.NotEqual(t, "new.txt", file.NewPath, "restoring a line of it restores the rename")
	}
}

func TestPlanKeepsAFileWhoseLinesAreAllTaken(t *testing.T) {
	model := planTestModel()
	model.HandleIntent(intents.CommentInvertSelection{})

	taken := buildPlan(model.document.files, model.selection(), false)
	assert.Equal(t, []hunktool.File{{OldPath: "a.txt", NewPath: "a.txt", Keep: true}}, taken.Files)
}

func TestOldLinesBeforeAHunk(t *testing.T) {
	assert.Equal(t, 1, oldLinesBefore("@@ -1,0 +2 @@"))
	assert.Equal(t, 7, oldLinesBefore("@@ -8 +9 @@"))
	assert.Equal(t, 9, oldLinesBefore("@@ -10,3 +10,0 @@ func x() {"))
	assert.Equal(t, 0, oldLinesBefore("@@ -0,0 +1,2 @@"))
}

func TestNothingIsAppliedToARevisionThatChanged(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	t.Cleanup(runner.Verify)
	runner.Expect(jj.Snapshot())
	runner.Expect(jj.CommentDiff("commit")).SetOutput([]byte("a newer diff"))

	model := planTestModel()
	model.context = test.NewTestContext(runner)
	model.document.diff = planPatch

	cmd := model.runPlan(hunktool.Plan{}, "done", false, func(string, string) jj.CommandArgs {
		t.Fatal("the command must not be built")
		return nil
	})
	assert.Equal(t, staleMsg{}, cmd())
}
