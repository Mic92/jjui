package details

import (
	"fmt"

	"github.com/idursun/jjui/internal/jj"
)

type status uint8

const (
	Added status = iota
	Deleted
	Modified
	Renamed
	Copied
	Unchanged
)

type item struct {
	status        status
	name          string
	fileName      jj.FileName
	conflict      bool
	conflictSides int
	// renamedFrom is the display path a renamed or copied file came from.
	renamedFrom string

	// dir marks a directory row of the tree; its fileName ends in a slash so jj treats it as a recursive fileset.
	dir      bool
	children []*item
	// label is the part of the path not already shown by the parent row.
	label string
	depth int
}

func (f item) Title() string {
	return fmt.Sprintf("%s %s", f.statusChar(), f.name)
}

func (f item) statusChar() string {
	status := "M"
	switch f.status {
	case Added:
		status = "A"
	case Deleted:
		status = "D"
	case Modified:
		status = "M"
	case Renamed:
		status = "R"
	case Copied:
		status = "C"
	case Unchanged:
		status = " "
	}

	return status
}
func (f item) Description() string { return "" }
