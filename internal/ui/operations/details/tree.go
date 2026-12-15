package details

import (
	"cmp"
	"slices"
	"strings"

	"github.com/idursun/jjui/internal/jj"
)

// buildTree groups files by directory and returns the top-level rows.
// A directory whose only entry is another directory shares a row with it.
func buildTree(files []*item) []*item {
	root := &item{}
	dirs := map[string]*item{"": root}
	for _, file := range files {
		segments := strings.Split(file.fileName.Path(), "/")
		parent, prefix := root, ""
		for _, segment := range segments[:len(segments)-1] {
			prefix += segment + "/"
			dir, ok := dirs[prefix]
			if !ok {
				dir = &item{status: Unchanged, name: prefix, label: segment, fileName: jj.NewFileName(prefix), dir: true}
				dirs[prefix] = dir
				parent.children = append(parent.children, dir)
			}
			parent = dir
		}
		file.label = segments[len(segments)-1]
		parent.children = append(parent.children, file)
	}
	finishTree(root, -1)
	return root.children
}

func finishTree(node *item, depth int) {
	node.depth = depth
	for i, child := range node.children {
		for child.dir && len(child.children) == 1 && child.children[0].dir {
			child.children[0].label = child.label + "/" + child.children[0].label
			child = child.children[0]
		}
		node.children[i] = child
		finishTree(child, depth+1)
	}
	slices.SortStableFunc(node.children, func(a, b *item) int {
		if a.dir != b.dir {
			if a.dir {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.label, b.label)
	})
}

// visibleRows lists the tree top to bottom, leaving out what collapsed directories contain.
func visibleRows(nodes []*item, collapsed map[string]bool) []*item {
	var rows []*item
	for _, node := range nodes {
		rows = append(rows, node)
		if node.dir && !collapsed[node.fileName.Path()] {
			rows = append(rows, visibleRows(node.children, collapsed)...)
		}
	}
	return rows
}

// leaves returns the files below a directory, or the file itself.
func (f *item) leaves() []*item {
	if !f.dir {
		return []*item{f}
	}
	var files []*item
	for _, child := range f.children {
		files = append(files, child.leaves()...)
	}
	return files
}
