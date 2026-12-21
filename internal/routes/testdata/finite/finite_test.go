package finite

import (
	"github.com/rm4n0s/destiny"
	"testing"
)

func TestEvent(t *testing.T) {
	tree := destiny.NewTree()
	Event(tree, 0)
	if !tree.HasRoute("Event.Opened") {
		t.Fatal(tree)
	}
	Event(tree, -1)
	if !tree.HasRoute("Event.Unknown") {
		t.Fatal(tree)
	}
}
