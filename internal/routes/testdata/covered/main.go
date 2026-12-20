package main

import "github.com/rm4n0s/destiny"

func main() {
	tree := destiny.NewTree()
	Open(tree)
}

func Open(t *destiny.Tree) {
	door(t)
	t.Grow("Finished")
}

func door(t *destiny.Tree) {
	t.Grow("Opened", "key", 1)
}
