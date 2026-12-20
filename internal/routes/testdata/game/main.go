package main

import (
	d "github.com/rm4n0s/destiny"
	"github.com/rm4n0s/destiny/internal/routes/testdata/game/rules"
)

func main() {
	tree := d.NewTree()
	play(tree, true)
}

func play(tree *d.Tree, win bool) {
	r := rules.Round{}
	r.Step(tree, win)
	release(tree)
}

func release(tree *d.Tree)   { tree.Grow("Released") }
func unused(tree *d.Tree)    { tree.Grow("Unused") }
func read(tree *d.Tree) bool { return tree.HasRoute("play->release.Released") }
