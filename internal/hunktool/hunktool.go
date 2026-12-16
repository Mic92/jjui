// Package hunktool applies a choice of changed lines when jj runs jjui as its
// diff editor.
//
// jj has no command that takes hunks. Its interactive commands hand a diff
// editor the two sides of a change as directories and keep what the editor
// leaves in the right one. jjui writes down which lines it wants as a Plan and
// names itself as the editor.
package hunktool

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Flag is the command-line flag that makes jjui apply a plan and exit.
const Flag = "--apply-hunks"

// instructions is the file jj puts into the right directory for people.
const instructions = "JJ-INSTRUCTIONS"

// Plan says what the right side should hold: the left side plus the changes
// of Files. A changed file that is not listed ends up as it is on the left.
type Plan struct {
	Files []File `json:"files"`
}

type File struct {
	// OldPath and NewPath are empty for an added and a deleted file.
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
	// Keep takes the whole change of the file. Otherwise Lines says which
	// of its lines to take.
	Keep  bool   `json:"keep,omitempty"`
	Lines []Line `json:"lines,omitempty"`
}

type LineKind string

const (
	Context LineKind = "context"
	Added   LineKind = "added"
	Removed LineKind = "removed"
)

// Line is a line of a diff, in the order of the diff.
type Line struct {
	Kind LineKind `json:"kind"`
	// Old is the line on the left for a context or removed line. For an
	// added line it is the last left line before it.
	Old int `json:"old"`
	// New is the line on the right for a context or added line.
	New int `json:"new,omitempty"`
	// Take applies the change of an added or removed line.
	Take bool `json:"take,omitempty"`
	// Text is the line as the diff showed it. Applying fails when the files
	// say something else, which means they changed since.
	Text string `json:"text"`
}

// Compose returns left with the taken lines applied. right provides the
// added lines, so their bytes are exactly the ones of the change.
func Compose(left, right []byte, lines []Line) ([]byte, error) {
	leftLines, rightLines := splitLines(left), splitLines(right)
	var out [][]byte
	emit := func(line []byte) {
		if last := len(out) - 1; last >= 0 && !bytes.HasSuffix(out[last], []byte("\n")) {
			out[last] = append(bytes.Clone(out[last]), '\n')
		}
		out = append(out, line)
	}
	position := 0
	copyUntil := func(end int) error {
		if end < position || end > len(leftLines) {
			return fmt.Errorf("the diff refers to line %d of a file with %d lines", end, len(leftLines))
		}
		for ; position < end; position++ {
			emit(leftLines[position])
		}
		return nil
	}
	for _, line := range lines {
		switch line.Kind {
		case Context, Removed:
			if err := copyUntil(line.Old - 1); err != nil {
				return nil, err
			}
			if line.Old > len(leftLines) || text(leftLines[line.Old-1]) != line.Text {
				return nil, fmt.Errorf("line %d is not the one the diff showed", line.Old)
			}
			if line.Kind == Context || !line.Take {
				emit(leftLines[position])
			}
			position++
		case Added:
			if err := copyUntil(line.Old); err != nil {
				return nil, err
			}
			if line.New < 1 || line.New > len(rightLines) || text(rightLines[line.New-1]) != line.Text {
				return nil, fmt.Errorf("new line %d is not the one the diff showed", line.New)
			}
			if line.Take {
				emit(rightLines[line.New-1])
			}
		default:
			return nil, fmt.Errorf("unknown kind of line %q", line.Kind)
		}
	}
	if err := copyUntil(len(leftLines)); err != nil {
		return nil, err
	}
	return bytes.Join(out, nil), nil
}

// splitLines splits after each newline and keeps the newlines.
func splitLines(content []byte) [][]byte {
	lines := bytes.SplitAfter(content, []byte("\n"))
	if last := len(lines) - 1; len(lines[last]) == 0 {
		lines = lines[:last]
	}
	return lines
}

// text is a line as a diff shows it: no line ending and no carriage returns.
func text(line []byte) string {
	return string(bytes.ReplaceAll(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"), nil))
}

// Run applies the plan in planPath to the directories jj passed.
func Run(planPath, left, right string) error {
	content, err := os.ReadFile(planPath)
	if err != nil {
		return err
	}
	var plan Plan
	if err := json.Unmarshal(content, &plan); err != nil {
		return err
	}
	return Apply(plan, left, right)
}

// entry is a file of the right side as jj wrote it.
type entry struct {
	data []byte
	mode fs.FileMode
	link string
}

// Apply makes right hold left plus the changes of plan.
func Apply(plan Plan, left, right string) error {
	changed := make(map[string]entry)
	err := filepath.WalkDir(right, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		relative, err := filepath.Rel(right, path)
		if err != nil || relative == instructions {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		item := entry{mode: info.Mode()}
		if info.Mode()&fs.ModeSymlink != 0 {
			item.link, err = os.Readlink(path)
		} else {
			item.data, err = os.ReadFile(path)
		}
		changed[relative] = item
		return err
	})
	if err != nil {
		return err
	}
	for path := range changed {
		if err := os.Remove(filepath.Join(right, path)); err != nil {
			return err
		}
	}
	if err := os.CopyFS(right, os.DirFS(left)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	for _, file := range plan.Files {
		kept, isChanged := changed[file.NewPath]
		if file.NewPath != "" && !isChanged {
			return fmt.Errorf("%s is not among the changed files anymore", file.NewPath)
		}
		if file.Keep {
			if file.OldPath != "" && file.OldPath != file.NewPath {
				if err := os.Remove(filepath.Join(right, file.OldPath)); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
			if file.NewPath != "" {
				if err := write(filepath.Join(right, file.NewPath), kept); err != nil {
					return err
				}
			}
			continue
		}
		if file.OldPath != "" && file.NewPath != "" && file.OldPath != file.NewPath {
			return fmt.Errorf("%s: lines of a renamed file cannot be taken on their own", file.NewPath)
		}
		if kept.link != "" {
			return fmt.Errorf("%s is a symlink", file.NewPath)
		}
		target := file.NewPath
		base := entry{mode: kept.mode}
		if file.OldPath != "" {
			target = file.OldPath
			path := filepath.Join(left, file.OldPath)
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if base.data, err = os.ReadFile(path); err != nil {
				return err
			}
			if file.NewPath == "" {
				base.mode = info.Mode()
			}
		}
		if file.NewPath != "" {
			target = file.NewPath
		}
		content, err := Compose(base.data, kept.data, file.Lines)
		if err != nil {
			return fmt.Errorf("%s: %w", target, err)
		}
		// Nothing left of a file that one side does not have means it is
		// not there, rather than there and empty.
		if len(content) == 0 && (file.OldPath == "" || file.NewPath == "") {
			if err := os.Remove(filepath.Join(right, target)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			continue
		}
		if err := write(filepath.Join(right, target), entry{data: content, mode: base.mode}); err != nil {
			return err
		}
	}
	return nil
}

func write(path string, item entry) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if item.link != "" {
		return os.Symlink(item.link, path)
	}
	// jj only looks at the executable bit; the left side is read-only.
	mode := fs.FileMode(0o644)
	if item.mode&0o100 != 0 {
		mode = 0o755
	}
	return os.WriteFile(path, item.data, mode)
}
