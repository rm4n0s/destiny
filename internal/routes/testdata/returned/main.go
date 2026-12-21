package main

import "github.com/rm4n0s/destiny"

func factory() func(*destiny.Tree) {
	return func(t *destiny.Tree) { t.Here().Grow("Completed") }
}

func main() {
	callback := factory()
	callback(destiny.NewTree())
}
