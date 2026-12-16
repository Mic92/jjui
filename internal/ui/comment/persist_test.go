package comment

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommentsAreKeptBetweenRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "comments.json")
	first := hunkTestModel(t)
	first.restoreComments(path)
	first.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 2, End: 2}, Snippet: "+added", Text: "why?"})
	require.Nil(t, first.persist())

	second := hunkTestModel(t)
	second.restoreComments(path)
	require.Len(t, second.comments.All(), 1)
	assert.Equal(t, "why?", second.comments.All()[0].Text)
	_, canClose := second.RequestClose()
	assert.True(t, canClose, "nothing is lost by closing, so nothing to ask")

	second.comments.Clear()
	require.Nil(t, second.persist())
	assert.Empty(t, loadComments(path))
	assert.NoFileExists(t, path)
}

func TestCommentsFollowTheirLinesWhenTheRevisionChanges(t *testing.T) {
	files := patchFiles(parseGitPatch(threeHunkPatch))
	var store commentStore
	moved := store.Add(Comment{
		ChangeID: "commit", File: "a.go",
		OldLines: lineRange{Start: 3, End: 3}, NewLines: lineRange{Start: 4, End: 4},
		Snippet: "-old\n+new",
	})
	gone := store.Add(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 2, End: 2}, Snippet: "+not there anymore"})
	unchanged := store.Add(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 90, End: 90}, Snippet: " a line the diff does not show"})
	elsewhere := store.Add(Comment{ChangeID: "other", File: "a.go", NewLines: lineRange{Start: 2, End: 2}, Snippet: "+not there anymore"})
	lost := store.Add(Comment{ChangeID: "commit", File: "removed.go", NewLines: lineRange{Start: 1, End: 1}, Snippet: "+x"})

	store.reanchor("commit", files)

	comment, _ := store.Find(moved.ID)
	assert.Equal(t, lineRange{Start: 21, End: 21}, comment.OldLines)
	assert.Equal(t, lineRange{Start: 21, End: 21}, comment.NewLines)
	assert.False(t, comment.Stale)

	comment, _ = store.Find(gone.ID)
	assert.True(t, comment.Stale)
	comment, _ = store.Find(unchanged.ID)
	assert.False(t, comment.Stale, "lines outside the diff may well still be there")
	comment, _ = store.Find(elsewhere.ID)
	assert.False(t, comment.Stale, "other revisions are not looked at")
	comment, _ = store.Find(lost.ID)
	assert.True(t, comment.Stale)
}

func TestStaleCommentIsShownAboveTheDiffAndCanBeDeletedThere(t *testing.T) {
	model := hunkTestModel(t)
	stale := model.addComment(Comment{ChangeID: "commit", File: "a.go", Snippet: "+gone", Text: "still needed?", Stale: true})

	rows := renderedRows(model, 60, 6)
	assert.Contains(t, rows[1], "outdated comment: still needed?")
	assert.Contains(t, formatCommentsMarkdown(model.comments.All()), "outdated")

	model.lineMode = true
	model.moveBoundary(false)
	assert.Equal(t, []Comment{stale}, model.commentAtCursor())
}

func TestRevisionIsKnownByItsFullChangeId(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	t.Cleanup(runner.Verify)
	runner.Expect(jj.GetDescription("u")).SetOutput([]byte("subject"))
	runner.Expect(jj.CommentDiff("u")).SetOutput([]byte(threeHunkPatch))
	runner.Expect(jj.FullChangeID("u")).SetOutput([]byte("uvwxyzuvwxyz\n"))

	model := New(test.NewTestContext(runner), "u")
	model.restoreComments(filepath.Join(t.TempDir(), "comments.json"))
	model.addComment(Comment{ChangeID: "u", File: "a.go", NewLines: lineRange{Start: 2, End: 2}, Snippet: "+added", Text: "x"})
	test.SimulateModel(model, model.Init())

	assert.Equal(t, "uvwxyzuvwxyz", model.changeID())
	assert.Equal(t, "uvwxyzuvwxyz", model.comments.All()[0].ChangeID, "a prefix would mean another revision later")
	assert.True(t, strings.HasSuffix(model.storePath, "comments.json"))
	assert.Equal(t, "uvwxyzuvwxyz", loadComments(model.storePath)[0].ChangeID)
}
