package main

import "github.com/rm4n0s/destiny"

type event struct{ Kind int }

var names = [...]string{"Opened", "Closed"}

func emit(t *destiny.Tree, e event) { t.Here().Grow(names[e.Kind]) }
func open(t *destiny.Tree)          { emit(t, event{Kind: 0}) }
func closeDoor(t *destiny.Tree)     { emit(t, event{Kind: 1}) }
func otherOpen(t *destiny.Tree)     { emit(t, event{Kind: 0}) }
func main() {
	open(destiny.NewTree())
	closeDoor(destiny.NewTree())
	otherOpen(destiny.NewTree())
}
