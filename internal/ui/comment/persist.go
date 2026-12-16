package comment

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// commentStorePath is the file the comments of the repository at root are
// kept in between runs, or "" when there is no place for it.
func commentStorePath(root string) string {
	if root == "" {
		return ""
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		state = filepath.Join(home, ".local", "state")
	}
	digest := sha1.Sum([]byte(root))
	return filepath.Join(state, "jjui", "comments", hex.EncodeToString(digest[:8])+".json")
}

type savedComments struct {
	Repository string    `json:"repository"`
	Comments   []Comment `json:"comments"`
}

func loadComments(path string) []Comment {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var saved savedComments
	if json.Unmarshal(content, &saved) != nil {
		return nil
	}
	return saved.Comments
}

func saveComments(path, root string, comments []Comment) error {
	if len(comments) == 0 {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	content, err := json.MarshalIndent(savedComments{Repository: root, Comments: comments}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Written aside and renamed, so a crash leaves the old file.
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// rename gives the comments of the revision known as from the id to.
func (s *commentStore) rename(from, to string) {
	for index := range s.items {
		if s.items[index].ChangeID == from {
			s.items[index].ChangeID = to
			s.version++
		}
	}
}

// reanchor moves the comments of changeID to where their lines are in files
// now, and marks the ones whose lines are gone as stale.
func (s *commentStore) reanchor(changeID string, files []fileItem) {
	for index := range s.items {
		comment := &s.items[index]
		if comment.ChangeID != changeID {
			continue
		}
		before := *comment
		file := slices.IndexFunc(files, func(file fileItem) bool { return file.Path == comment.File })
		if file < 0 || files[file].Patch == nil {
			comment.Stale = hasChangedLine(comment.Snippet)
		} else {
			reanchor(files[file].Patch, comment)
		}
		if *comment != before {
			s.version++
		}
	}
}

func hasChangedLine(snippet string) bool {
	for line := range strings.SplitSeq(snippet, "\n") {
		if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
			return true
		}
	}
	return false
}

// reanchor finds the lines a comment was made on in patch. Of several places
// that read the same it takes the one nearest to where the comment was.
func reanchor(patch *patchFile, comment *Comment) {
	wanted := strings.Split(comment.Snippet, "\n")
	var lines []int
	for index, line := range patch.Lines {
		if line.commentable() {
			lines = append(lines, index)
		}
	}
	found := false
	var oldLines, newLines lineRange
	nearest := 0
	for start := 0; start+len(wanted) <= len(lines); start++ {
		matches := true
		var candidateOld, candidateNew lineRange
		for offset, raw := range wanted {
			line := patch.Lines[lines[start+offset]]
			if line.Raw != raw {
				matches = false
				break
			}
			extendRange(&candidateOld, line.OldLine)
			extendRange(&candidateNew, line.NewLine)
		}
		if !matches {
			continue
		}
		distance := abs(candidateNew.End-comment.NewLines.End) + abs(candidateOld.End-comment.OldLines.End)
		if !found || distance < nearest {
			found, nearest, oldLines, newLines = true, distance, candidateOld, candidateNew
		}
	}
	switch {
	case found:
		comment.OldLines, comment.NewLines, comment.Stale = oldLines, newLines, false
	case hasChangedLine(comment.Snippet):
		// Lines the diff does not show may still be in the file.
		comment.Stale = true
	}
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
