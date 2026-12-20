package rules

import "github.com/rm4n0s/destiny"

type Round struct{}

const won = "Won"

func (*Round) Step(t *destiny.Tree, win bool) {
	t = t.Here()
	if win {
		t.Grow(won)
	} else {
		t.Grow("Lost")
	}
}
