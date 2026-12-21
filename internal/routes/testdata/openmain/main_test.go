package main

import (
	"github.com/rm4n0s/destiny"
	"testing"
)

func TestPaint(t *testing.T) {
	tree := destiny.NewTree()
	component{tree: tree}.action()
	if len(tree.Find("component.action.Painted")) != 2 {
		t.Fatal(tree)
	}
}
