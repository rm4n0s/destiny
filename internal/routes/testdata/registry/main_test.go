package main

import (
	"github.com/rm4n0s/destiny"
	"testing"
)

func TestScenes(t *testing.T) {
	tree := destiny.NewTree()
	for _, name := range []string{"first", "second"} {
		f, ok := find(name)
		if !ok {
			t.Fatal(name)
		}
		f(tree)
	}
	if !tree.HasRoute("completed.Completed") || !tree.HasRoute("factory.func1.Closed") {
		t.Fatal(tree)
	}
}
