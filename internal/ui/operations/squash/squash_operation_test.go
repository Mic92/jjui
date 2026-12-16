package squash

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHunksAreSquashedByTheViewThatPickedThem(t *testing.T) {
	from := &jj.Commit{ChangeId: "from"}
	target := &jj.Commit{ChangeId: "target"}
	var into string
	var forced, cancelled bool
	hunks := &intents.HunkSquash{
		Label: "2 hunks in a.go",
		Apply: func(revision string, ignoreImmutable bool) tea.Cmd {
			into, forced = revision, ignoreImmutable
			return nil
		},
		Cancel: func() tea.Msg { cancelled = true; return nil },
	}
	// No command is expected: the view runs its own.
	runner := test.NewTestCommandRunner(t)
	t.Cleanup(runner.Verify)
	op := NewOperation(test.NewTestContext(runner), jj.NewSelectedRevisions(from), target, WithHunks(hunks))

	display := render.NewDisplayContext()
	builder := display.Text(0, 0, 0)
	op.RenderInline(builder, from, operations.AnchorBeforeChangeId)
	builder.Done()
	assert.Contains(t, test.RenderDisplay(display, 40, 1), "<< from: 2 hunks in a.go >>")

	cmd, handled := op.HandleIntent(intents.Apply{Force: true})
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Equal(t, "target", into)
	assert.True(t, forced)

	cmd, _ = op.HandleIntent(intents.Cancel{})
	test.SimulateModel(op, cmd)
	assert.True(t, cancelled)
}
