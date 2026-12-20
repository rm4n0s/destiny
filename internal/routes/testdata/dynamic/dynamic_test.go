package dynamic_test

import (
	"testing"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/destiny/internal/routes/testdata/dynamic"
)

func TestVisit(t *testing.T) {
	tree := destiny.NewTree()
	dynamic.Visit(tree, "Arrived", "Gate", 0)
	if tree.Only("Gate.Stopped").Len() != 1 || !tree.Leaves()[0].HasRoute("Visit.Arrived") {
		t.Fatal(tree)
	}
}

func TestWork(t *testing.T) {
	tree := destiny.NewTree()
	dynamic.Work(tree)
	if !tree.HasRoute("Work->Work.func1.Finished") {
		t.Fatal(tree)
	}
}
