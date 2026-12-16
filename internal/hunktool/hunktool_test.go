package hunktool

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The change used throughout: b becomes B, and e is added after d.
const (
	left  = "a\nb\nc\nd\n"
	right = "a\nB\nc\nd\ne\n"
)

func lines(takeReplace, takeAdd bool) []Line {
	return []Line{
		{Kind: Context, Old: 1, New: 1, Text: "a"},
		{Kind: Removed, Old: 2, Take: takeReplace, Text: "b"},
		{Kind: Added, Old: 2, New: 2, Take: takeReplace, Text: "B"},
		{Kind: Context, Old: 3, New: 3, Text: "c"},
		{Kind: Context, Old: 4, New: 4, Text: "d"},
		{Kind: Added, Old: 4, New: 5, Take: takeAdd, Text: "e"},
	}
}

func TestComposeTakesOnlyTheChosenLines(t *testing.T) {
	tests := []struct {
		name        string
		left, right string
		lines       []Line
		want        string
	}{
		{"nothing taken is the left side", left, right, lines(false, false), left},
		{"everything taken is the right side", left, right, lines(true, true), right},
		{"first change only", left, right, lines(true, false), "a\nB\nc\nd\n"},
		{"second change only", left, right, lines(false, true), "a\nb\nc\nd\ne\n"},
		{
			"removal without its replacement", left, right,
			[]Line{{Kind: Removed, Old: 2, Take: true, Text: "b"}, {Kind: Added, Old: 2, New: 2, Text: "B"}},
			"a\nc\nd\n",
		},
		{
			"replacement without the removal keeps both", left, right,
			[]Line{{Kind: Removed, Old: 2, Text: "b"}, {Kind: Added, Old: 2, New: 2, Take: true, Text: "B"}},
			"a\nb\nB\nc\nd\n",
		},
		{
			"insertion at the top of the file", "b\n", "a\nb\n",
			[]Line{{Kind: Added, Old: 0, New: 1, Take: true, Text: "a"}},
			"a\nb\n",
		},
		{
			"line endings come from the files", "a\r\nb\r\n", "a\r\nB\r\n",
			[]Line{{Kind: Removed, Old: 2, Take: true, Text: "b"}, {Kind: Added, Old: 2, New: 2, Take: true, Text: "B"}},
			"a\r\nB\r\n",
		},
		{
			"a kept last line without newline gets one when a line follows", "a\nb", "a\nb\nc\n",
			[]Line{{Kind: Removed, Old: 2, Text: "b"}, {Kind: Added, Old: 2, New: 2, Text: "b"}, {Kind: Added, Old: 2, New: 3, Take: true, Text: "c"}},
			"a\nb\nc\n",
		},
		{
			"a taken last line keeps its missing newline", "a\n", "a\nb",
			[]Line{{Kind: Added, Old: 1, New: 2, Take: true, Text: "b"}},
			"a\nb",
		},
		{
			"new file", "", "a\nb\n",
			[]Line{{Kind: Added, Old: 0, New: 1, Text: "a"}, {Kind: Added, Old: 0, New: 2, Take: true, Text: "b"}},
			"b\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Compose([]byte(test.left), []byte(test.right), test.lines)
			require.NoError(t, err)
			assert.Equal(t, test.want, string(got))
		})
	}
}

func TestComposeRefusesFilesThatChangedSinceTheDiff(t *testing.T) {
	_, err := Compose([]byte("a\nx\nc\nd\n"), []byte(right), lines(true, true))
	assert.ErrorContains(t, err, "line 2 is not the one the diff showed")

	_, err = Compose([]byte(left), []byte("a\nB\nc\nd\nother\n"), lines(true, true))
	assert.ErrorContains(t, err, "new line 5")

	_, err = Compose([]byte("a\n"), []byte(right), lines(true, true))
	assert.Error(t, err)
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	require.NoError(t, filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		relative, _ := filepath.Rel(root, path)
		files[relative] = string(content)
		return err
	}))
	return files
}

func TestApplyLeavesTheLeftSidePlusThePlan(t *testing.T) {
	leftDir, rightDir := t.TempDir(), t.TempDir()
	writeTree(t, leftDir, map[string]string{
		"partial.txt":   left,
		"untouched.txt": "old\n",
		"kept.txt":      "old\n",
		"old/name.txt":  "same\n",
		"deleted.txt":   "one\ntwo\n",
		"gone.txt":      "bye\n",
	})
	require.NoError(t, os.Chmod(filepath.Join(leftDir, "partial.txt"), 0o444))
	writeTree(t, rightDir, map[string]string{
		"partial.txt":     right,
		"untouched.txt":   "new\n",
		"kept.txt":        "new\n",
		"new/name.txt":    "same\n",
		"added.txt":       "x\ny\n",
		"unwanted.txt":    "x\n",
		"JJ-INSTRUCTIONS": "for people\n",
	})
	require.NoError(t, os.Chmod(filepath.Join(rightDir, "added.txt"), 0o755))

	plan := Plan{Files: []File{
		{OldPath: "partial.txt", NewPath: "partial.txt", Lines: lines(false, true)},
		{OldPath: "kept.txt", NewPath: "kept.txt", Keep: true},
		{OldPath: "old/name.txt", NewPath: "new/name.txt", Keep: true},
		{NewPath: "added.txt", Lines: []Line{
			{Kind: Added, Old: 0, New: 1, Take: true, Text: "x"},
			{Kind: Added, Old: 0, New: 2, Text: "y"},
		}},
		{NewPath: "unwanted.txt", Lines: []Line{{Kind: Added, Old: 0, New: 1, Text: "x"}}},
		{OldPath: "deleted.txt", Lines: []Line{
			{Kind: Removed, Old: 1, Take: true, Text: "one"},
			{Kind: Removed, Old: 2, Text: "two"},
		}},
		{OldPath: "gone.txt", Keep: true},
	}}
	require.NoError(t, Apply(plan, leftDir, rightDir))

	assert.Equal(t, map[string]string{
		"partial.txt":     "a\nb\nc\nd\ne\n",
		"untouched.txt":   "old\n",
		"kept.txt":        "new\n",
		"new/name.txt":    "same\n",
		"added.txt":       "x\n",
		"deleted.txt":     "two\n",
		"JJ-INSTRUCTIONS": "for people\n",
	}, readTree(t, rightDir))

	info, err := os.Stat(filepath.Join(rightDir, "added.txt"))
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&0o100, "a new file keeps its executable bit")
}

func TestApplyRefusesAPlanForAFileThatIsNoLongerChanged(t *testing.T) {
	leftDir, rightDir := t.TempDir(), t.TempDir()
	writeTree(t, leftDir, map[string]string{"a.txt": left})
	err := Apply(Plan{Files: []File{{OldPath: "a.txt", NewPath: "a.txt", Lines: lines(true, true)}}}, leftDir, rightDir)
	assert.ErrorContains(t, err, "not among the changed files")
}
