package main

import (
	"github.com/rm4n0s/destiny"
	"testing"
)

func TestEvents(t *testing.T) {
	tree := destiny.NewTree()
	open(tree)
	closeDoor(tree)
	otherOpen(tree)
	if len(tree.Find("emit.Opened")) != 2 || len(tree.Find("emit.Closed")) != 1 {
		t.Fatal(tree)
	}
}
