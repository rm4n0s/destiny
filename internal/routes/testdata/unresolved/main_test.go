package main

import (
	"github.com/rm4n0s/destiny"
	"testing"
)

func TestCompleted(t *testing.T) {
	tree := destiny.NewTree()
	completed(tree)
	if !tree.HasRoute("completed.Completed") {
		t.Fatal(tree)
	}
}
