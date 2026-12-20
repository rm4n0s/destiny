package broken

import (
	"testing"

	"github.com/rm4n0s/destiny"
)

func TestBroken(t *testing.T) {
	tree := destiny.NewTree()
	tree.Grow("Example")
	t.Fatal("deliberate failure")
}
