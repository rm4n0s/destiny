package main

import (
	"bytes"
	"testing"

	"github.com/rm4n0s/destiny"
)

func TestPlay(t *testing.T) {
	tree := destiny.NewTree()
	play(tree, true)
	if !tree.HasRoute("Round.Step.Won") || !tree.HasRoute("Released") || !read(tree) {
		t.Fatal(tree)
	}
	if tree.Without("play->release.Released").Len() != 1 {
		t.Fatal("filter failed")
	}
	// An unrelated tree cannot supply the check.
	if destiny.NewTree().HasRoute("play->release.Released") {
		t.Fatal("empty tree")
	}
	var buf bytes.Buffer
	if err := tree.Dump(&buf); err != nil {
		t.Fatal(err)
	}
	loaded, err := destiny.Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.HasRoute("play->release.Released") {
		t.Fatal(loaded)
	}
}

func TestDirect(t *testing.T) {
	tree := destiny.NewTree()
	release(tree)
	if len(tree.Find("release.Released")) != 1 {
		t.Fatal(tree)
	}
}
