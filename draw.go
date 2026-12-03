package destiny

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// String draws the tree, one step or leaf per line, in the order they first
// grew. A leaf is written as its tag in brackets followed by its metadata.
// Leaves with the same tag at the same place are drawn once, with how many
// there are instead of their metadata:
//
//	Game.Tick
//	├── EnemyAI.decide
//	│   └── EnemyAI.flee
//	│       └── [LowHealth] hp=12
//	└── Physics.step
//	    └── [Grounded] x120
func (t *Tree) String() string {
	leaves := t.Leaves()
	if len(leaves) == 0 {
		return "(empty tree)"
	}

	type node struct {
		step     StackFrame
		leaf     *Leaf // the first leaf of the line; nil for a step
		count    int
		children []*node
	}
	top := &node{}
	lines := make(map[leafKey]*node) // the line of the leaves that were seen
	for _, l := range leaves {
		k := l.key()
		if n := lines[k]; n != nil {
			n.count++
			continue
		}
		at := top
		for _, step := range l.StackFrames() {
			i := slices.IndexFunc(at.children, func(c *node) bool {
				return c.leaf == nil && c.step == step
			})
			if i < 0 {
				at.children = append(at.children, &node{step: step})
				i = len(at.children) - 1
			}
			at = at.children[i]
		}
		// Two call sites in one function grow leaves at the same place.
		i := slices.IndexFunc(at.children, func(c *node) bool {
			return c.leaf != nil && c.leaf.Tag == l.Tag
		})
		if i >= 0 {
			at.children[i].count++
			lines[k] = at.children[i]
			continue
		}
		n := &node{leaf: l, count: 1}
		at.children = append(at.children, n)
		lines[k] = n
	}

	var sb strings.Builder
	var draw func(n *node, branch, indent string)
	draw = func(n *node, branch, indent string) {
		sb.WriteString(branch)
		switch {
		case n.leaf == nil:
			sb.WriteString(n.step.qualifiedName())
		case n.count > 1:
			fmt.Fprintf(&sb, "[%s] x%d", n.leaf.Tag, n.count)
		default:
			fmt.Fprintf(&sb, "[%s]", n.leaf.Tag)
			for _, k := range slices.Sorted(maps.Keys(n.leaf.Metadata)) {
				fmt.Fprintf(&sb, " %s=%v", k, n.leaf.Metadata[k])
			}
		}
		sb.WriteByte('\n')
		for i, c := range n.children {
			if i == len(n.children)-1 {
				draw(c, indent+"└── ", indent+"    ")
			} else {
				draw(c, indent+"├── ", indent+"│   ")
			}
		}
	}
	for _, c := range top.children {
		draw(c, "", "")
	}
	return strings.TrimSuffix(sb.String(), "\n")
}
