package main

import "github.com/rm4n0s/destiny"

type callback func(*destiny.Tree)

type entry struct {
	name string
	run  callback
}

func completed(t *destiny.Tree) { t.Here().Grow("Completed") }
func factory() callback {
	return func(t *destiny.Tree) { t.Here().Grow("Closed") }
}
func table() []entry {
	return []entry{{"first", completed}, {name: "second", run: factory()}}
}
func find(name string) (callback, bool) {
	for _, e := range table() {
		if e.name == name {
			return e.run, true
		}
	}
	return nil, false
}
func run(callback func(*destiny.Tree), t *destiny.Tree) { callback(t) }
func main() {
	first, _ := find("first")
	first(destiny.NewTree())
	run(completed, destiny.NewTree())
}
