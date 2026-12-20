package dynamic

import "github.com/rm4n0s/destiny"

func Visit(t *destiny.Tree, tag, branch string, depth int) {
	t.Grow(tag)
	t.Branch(branch).Grow("Stopped")
	if depth > 0 {
		Visit(t, tag, branch, depth-1)
	}
}

func Work(tree *destiny.Tree) {
	done := make(chan bool)
	fork := tree.Fork()
	go func() {
		fork.Grow("Finished")
		done <- true
	}()
	<-done
}
