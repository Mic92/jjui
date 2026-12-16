package comment

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
)

// editTarget is the file an editor opens for a file of a revision.
type editTarget struct {
	Path string
	Line int
	// Copy is the directory of a read-only copy, used when the file on disk
	// is not the version the view shows. It is removed after editing.
	Copy string
}

type editFinishedMsg struct {
	target editTarget
	label  string
	err    error
}

// editLine is the new-side line an editor should open at for the cursor.
func (m *Model) editLine() int {
	file := m.currentFile()
	if m.document.presentation == filePresentation {
		return m.cursor + 1
	}
	if file == nil || file.Patch == nil {
		return 1
	}
	_, hunk := m.currentHunk()
	if hunk == nil {
		return 1
	}
	if m.hunkMode() {
		return max(hunk.EditLine, 1)
	}
	for index := min(m.cursor, len(file.Patch.Lines)-1); index > hunk.Header; index-- {
		if line := file.Patch.Lines[index].NewLine; line > 0 {
			return line
		}
	}
	return max(hunk.EditLine, 1)
}

func (m *Model) openEditor() tea.Cmd {
	file := m.currentFile()
	if file == nil || m.context == nil {
		return nil
	}
	if file.Patch != nil && file.Patch.NewPath == "" {
		return intents.Invoke(intents.AddMessage{Text: file.Path + " is deleted in this revision"})
	}
	editor := config.GetDefaultEditor()
	if editor == "" {
		return intents.Invoke(intents.AddMessage{Text: "No editor found. Set $EDITOR or $VISUAL"})
	}
	revision, path, line, root := m.changeID(), file.Path, m.editLine(), m.context.Location
	runner := m.context
	label := fmt.Sprintf("%s @ %s", path, shortRevision(revision))
	return func() tea.Msg {
		wanted, err := runner.RunCommandRaw(jj.FileShow(revision, path))
		if err != nil {
			return intents.AddMessage{Text: err.Error(), Err: err}
		}
		target, err := prepareEditTarget(root, path, line, wanted)
		if err != nil {
			return intents.AddMessage{Text: err.Error(), Err: err}
		}
		// The editor may carry arguments, so the shell splits it.
		command := exec.Command("sh", "-c", editor+` "$@"`, "sh", fmt.Sprintf("+%d", target.Line), target.Path)
		command.Dir = root
		return tea.ExecProcess(command, func(err error) tea.Msg {
			return editFinishedMsg{target: target, label: label, err: err}
		})()
	}
}

// prepareEditTarget picks the file on disk when it holds wanted, and writes a
// read-only copy otherwise, so that line is where the view says it is.
func prepareEditTarget(root, path string, line int, wanted []byte) (editTarget, error) {
	onDisk, err := os.ReadFile(filepath.Join(root, path))
	if err == nil && bytes.Equal(onDisk, wanted) {
		return editTarget{Path: path, Line: line}, nil
	}
	dir, err := os.MkdirTemp("", "jjui-view-")
	if err != nil {
		return editTarget{}, err
	}
	// Keeping the name lets the editor pick the file type.
	copyPath := filepath.Join(dir, filepath.Base(path))
	if err := os.WriteFile(copyPath, wanted, 0o400); err != nil {
		_ = os.RemoveAll(dir)
		return editTarget{}, err
	}
	return editTarget{Path: copyPath, Line: line, Copy: dir}, nil
}

func (m *Model) editFinished(msg editFinishedMsg) tea.Cmd {
	if msg.target.Copy != "" {
		_ = os.RemoveAll(msg.target.Copy)
	}
	if msg.err != nil {
		return intents.Invoke(intents.AddMessage{Text: msg.err.Error(), Err: msg.err})
	}
	if msg.target.Copy != "" {
		return intents.Invoke(intents.AddMessage{
			Text: fmt.Sprintf("Opened %s (read-only copy, the file on disk differs)", msg.label),
		})
	}
	runner := m.context
	snapshot := func() tea.Msg {
		_, _ = runner.RunCommandImmediate(jj.Snapshot())
		return nil
	}
	return tea.Sequence(snapshot, m.reload(), common.Refresh)
}
