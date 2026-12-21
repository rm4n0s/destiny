package main

import "github.com/rm4n0s/destiny"

type callback func(*destiny.Tree)

func completed(t *destiny.Tree) { t.Here().Grow("Completed") }
func main() {
	callbacks := map[string]callback{"first": completed}
	callbacks["first"](destiny.NewTree())
}
