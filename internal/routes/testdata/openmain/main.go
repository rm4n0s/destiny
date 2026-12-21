package main

import "github.com/rm4n0s/destiny"

type component struct{ tree *destiny.Tree }

func (c component) action() { c.tree.Grow("Painted"); c.tree.Grow("Painted") }

type callback interface{ action() }

func dispatch(c callback) { c.action() }

func main() {
	c := component{tree: destiny.NewTree()}
	dispatch(c)
}
