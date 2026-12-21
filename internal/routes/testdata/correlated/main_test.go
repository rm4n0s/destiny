package main

import (
	"github.com/rm4n0s/destiny"
	"testing"
)

func TestEvents(t *testing.T) {
	tree := destiny.NewTree()
	open(tree)
	closeDoor(tree)
	if !tree.HasRoute("emit.Opened") || !tree.HasRoute("emit.Closed") {
		t.Fatal(tree)
	}
}
