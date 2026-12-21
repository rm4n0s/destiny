package main

import (
	"github.com/rm4n0s/destiny"
	"testing"
)

func TestCallback(t *testing.T) {
	tree := destiny.NewTree()
	callback := factory()
	callback(tree)
	if !tree.HasRoute("factory.func1.Completed") {
		t.Fatal(tree)
	}
}
