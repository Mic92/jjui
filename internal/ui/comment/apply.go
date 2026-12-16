package comment

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/hunktool"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/confirmation"
	"github.com/idursun/jjui/internal/ui/intents"
)

// staleMsg says the revision is no longer what the view shows.
type staleMsg struct{}

type actionDoneMsg struct {
	text string
}

// selection is what an action works on: the checks, or what the cursor is on
// when nothing is checked.
func (m *Model) selection() *checkStore {
	if !m.checks.empty() {
		return &m.checks
	}
	var selection checkStore
	file := m.currentFile()
	_, hunk := m.currentHunk()
	if file == nil || hunk == nil {
		return &selection
	}
	start, end := hunk.Header, hunk.End
	if !m.hunkMode() {
		start, end = m.cursor, m.cursor+1
		if m.selectionAnchor >= 0 {
			start, end = min(m.selectionAnchor, m.cursor), max(m.selectionAnchor, m.cursor)+1
		}
	}
	selection.toggle(file, start, end)
	return &selection
}

// describe names a selection for a question or a message.
func (m *Model) describe(selection *checkStore) string {
	hunks, files := selection.elsewhere("")
	if files == 1 {
		for path := range selection.files {
			return fmt.Sprintf("%d %s in %s", hunks, plural(hunks, "hunk"), path)
		}
	}
	return fmt.Sprintf("%d %s in %d files", hunks, plural(hunks, "hunk"), files)
}

// buildPlan turns a selection into what the right side of the change should
// keep: the selection itself, or everything but it when rest is set.
func buildPlan(files []fileItem, selection *checkStore, rest bool) hunktool.Plan {
	var plan hunktool.Plan
	for index := range files {
		file := &files[index]
		if file.Patch == nil {
			continue
		}
		planned := hunktool.File{OldPath: file.Patch.OldPath, NewPath: file.Patch.NewPath}
		checked, total := selection.checkedIn(file, 0, len(file.Patch.Lines))
		renamed := planned.OldPath != "" && planned.NewPath != "" && planned.OldPath != planned.NewPath
		if renamed && checked > 0 {
			// A rename cannot be taken apart, so it goes with its lines.
			checked = total
		}
		taken := checked
		if rest {
			taken = total - checked
			if checked == 0 {
				// Also keeps what has no lines to count, such as a mode.
				taken = total + 1
			}
		}
		switch {
		case taken == 0:
			continue
		case taken >= total:
			planned.Keep = true
		default:
			planned.Lines = planLines(file, selection, rest)
		}
		plan.Files = append(plan.Files, planned)
	}
	return plan
}

func planLines(file *fileItem, selection *checkStore, rest bool) []hunktool.Line {
	var lines []hunktool.Line
	before := 0
	for index, line := range file.Patch.Lines {
		take := false
		if key, ok := file.Patch.lineKey(index); ok {
			take = selection.has(file.Path, key) != rest
		}
		switch line.Kind {
		case lineHunk:
			before = oldLinesBefore(line.Raw)
		case lineContext:
			before = line.OldLine
			lines = append(lines, hunktool.Line{
				Kind: hunktool.Context, Old: line.OldLine, New: line.NewLine, Text: line.Content,
			})
		case lineRemoved:
			before = line.OldLine
			lines = append(lines, hunktool.Line{
				Kind: hunktool.Removed, Old: line.OldLine, Take: take, Text: line.Content,
			})
		case lineAdded:
			lines = append(lines, hunktool.Line{
				Kind: hunktool.Added, Old: before, New: line.NewLine, Take: take, Text: line.Content,
			})
		}
	}
	return lines
}

// oldLinesBefore is how many old lines come before a hunk. "-5,0" is an
// insertion after line 5, any other "-5,n" starts at line 5.
func oldLinesBefore(header string) int {
	fields := strings.Fields(header)
	if len(fields) < 2 {
		return 0
	}
	start, count, counted := strings.Cut(strings.TrimPrefix(fields[1], "-"), ",")
	line, err := strconv.Atoi(start)
	if err != nil {
		return 0
	}
	if counted && count == "0" {
		return line
	}
	return max(line-1, 0)
}

func (m *Model) confirmRestore() tea.Cmd {
	selection := m.selection()
	if selection.empty() || m.context == nil {
		return nil
	}
	what := m.describe(selection)
	plan := buildPlan(m.document.files, selection, true)
	apply := func(ignoreImmutable bool) tea.Cmd {
		return tea.Batch(confirmation.Close, m.runPlan(plan, "Restored "+what, false, func(program, planPath string) jj.CommandArgs {
			return jj.RestoreHunks(m.changeID(), program, planPath, ignoreImmutable)
		}))
	}
	m.confirmation = confirmation.New(
		[]string{fmt.Sprintf("Restore %s?", what)},
		confirmation.WithStyleScope("comment"),
		confirmation.WithZIndex(10),
		confirmation.WithAltOption("Yes", apply(false), apply(true),
			key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes"))),
		confirmation.WithOption("No", confirmation.Close,
			key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n/esc", "no"))),
	)
	return m.confirmation.Init()
}

// confirmSplit asks before splitting the selection off. jj keeps the selected
// part in the revision and moves the rest into a new one after it, as it does
// for files in the details view.
func (m *Model) confirmSplit() tea.Cmd {
	selection := m.selection()
	if selection.empty() || m.context == nil {
		return nil
	}
	what := m.describe(selection)
	plan := buildPlan(m.document.files, selection, false)
	revision := m.changeID()
	// jj asks for the description of the part that stays, so it needs the terminal.
	apply := tea.Batch(confirmation.Close, m.runPlan(plan, "Split "+what+" from the rest", true,
		func(program, planPath string) jj.CommandArgs {
			return jj.SplitHunks(revision, program, planPath)
		}))
	m.confirmation = confirmation.New(
		[]string{fmt.Sprintf("Split %s? They stay in %s, the rest moves to a new revision.", what, shortRevision(revision))},
		confirmation.WithStyleScope("comment"),
		confirmation.WithZIndex(10),
		confirmation.WithOption("Yes", apply,
			key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes"))),
		confirmation.WithOption("No", confirmation.Close,
			key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n/esc", "no"))),
	)
	return m.confirmation.Init()
}

// startSquash lets the revisions view pick where the selection goes. The view
// steps aside for that and comes back when the squash is done or given up.
func (m *Model) startSquash() tea.Cmd {
	selection := m.selection()
	if selection.empty() || m.context == nil {
		return nil
	}
	what := m.describe(selection)
	plan := buildPlan(m.document.files, selection, false)
	revision := m.changeID()
	resume := func() tea.Msg { return common.ResumeScreenMsg{Model: m} }
	return tea.Sequence(common.CloseApplied, intents.Invoke(intents.OpenSquash{
		Selected: jj.NewSelectedRevisions(&jj.Commit{ChangeId: revision}),
		Hunks: &intents.HunkSquash{
			Label: what,
			Apply: func(into string, ignoreImmutable bool) tea.Cmd {
				// A squash that empties the revision asks for a description.
				return tea.Sequence(resume, m.runPlan(plan, fmt.Sprintf("Squashed %s into %s", what, into), true,
					func(program, planPath string) jj.CommandArgs {
						return jj.SquashHunks(revision, into, program, planPath, ignoreImmutable)
					}))
			},
			Cancel: resume,
		},
	}))
}

// runPlan runs the jj command that command builds around plan, unless the
// revision changed since the view loaded it. interactive gives jj the
// terminal, for commands that may open an editor.
func (m *Model) runPlan(
	plan hunktool.Plan,
	done string,
	interactive bool,
	command func(program, planPath string) jj.CommandArgs,
) tea.Cmd {
	runner, revision, shown := m.context, m.changeID(), m.document.diff
	return func() tea.Msg {
		// Files edited on disk belong to the revision before jj looks at it.
		_, _ = runner.RunCommandImmediate(jj.Snapshot())
		current, err := runner.RunCommandImmediate(jj.CommentDiff(revision))
		if err != nil || string(current) != shown {
			return staleMsg{}
		}
		program, err := os.Executable()
		if err != nil {
			return intents.AddMessage{Text: err.Error(), Err: err}
		}
		planPath, err := writePlan(plan)
		if err != nil {
			return intents.AddMessage{Text: err.Error(), Err: err}
		}
		finished := func() tea.Msg {
			_ = os.Remove(planPath)
			return actionDoneMsg{text: done + " · u undo"}
		}
		if interactive {
			return runner.RunInteractiveCommand(command(program, planPath), finished)()
		}
		return runner.RunCommand(command(program, planPath), finished)()
	}
}

// lastPlan is the plan of the previous command. A command that fails never
// gets to remove its plan, so the next one does.
var lastPlan string

func writePlan(plan hunktool.Plan) (string, error) {
	if lastPlan != "" {
		_ = os.Remove(lastPlan)
	}
	file, err := os.CreateTemp("", "jjui-plan-*.json")
	if err != nil {
		return "", err
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(plan); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	lastPlan = file.Name()
	return lastPlan, nil
}
