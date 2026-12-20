package main

import (
	"testing"

	"github.com/rm4n0s/destiny"
)

func TestOpen(t *testing.T) {
	tree := destiny.NewTree()
	Open(tree)
	leaves := tree.Find("Open->door.Opened")
	if len(leaves) != 1 || leaves[0].Metadata["key"] != 1 || !tree.HasRoute("Open.Finished") {
		t.Fatal(tree)
	}
}
