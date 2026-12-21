package finite

import "github.com/rm4n0s/destiny"

var tags = [...]string{"Opened", "Closed"}
var mutable = [...]string{"First", "Second"}

func name(i int) string {
	if i >= 0 && i < len(tags) {
		return tags[i]
	}
	return "Unknown"
}
func Event(tree *destiny.Tree, i int) { tree.Grow(name(i)) }
func Mutating(tree *destiny.Tree, i int) {
	mutable[0] = "Changed"
	tree.Grow(mutable[i])
}
