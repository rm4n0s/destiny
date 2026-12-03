package main

import "github.com/rm4n0s/destiny"

// The creeps walk downhill on a map of distances to the base. A tower changes the map, and making a new one looks at every cell,
// so it is made on another goroutine while the frame goes on; the world takes the result at the start of its next step.

// cell is a place of the grid.
type cell struct{ col, row int }

// plan is the answer of the planner to one tower.
type plan struct {
	tower cell
	// dist is the number of steps from each cell to the base, or -1 for a cell that cannot reach it.
	dist [rows][cols]int
	// ok is whether the spawn and every creep can still reach the base.
	ok bool
	// fate is the path of the search, for what the world does with the answer.
	fate *destiny.Tree
}

// Planner makes the maps.
type Planner struct {
	results chan plan
	pending int
}

func newPlanner() *Planner { return &Planner{results: make(chan plan, 16)} }

// request asks for the map of a grid with one more tower. blocked and creeps are copies: the search reads them on its own goroutine.
func (p *Planner) request(fate *destiny.Tree, tower cell, blocked [rows][cols]bool, creeps []cell) {
	p.pending++
	// Fork runs here, in the goroutine that asks: the search continues this path.
	go p.search(fate.Fork(), tower, blocked, creeps)
}

// search makes the map and sends it back. It runs on its own goroutine.
func (p *Planner) search(fate *destiny.Tree, tower cell, blocked [rows][cols]bool, creeps []cell) {
	r := plan{tower: tower, dist: distances(blocked)}
	r.ok = r.dist[spawn.row][spawn.col] >= 0
	for _, c := range creeps {
		r.ok = r.ok && r.dist[c.row][c.col] >= 0
	}
	if r.ok {
		fate.Grow("Found", "steps", r.dist[spawn.row][spawn.col])
	} else {
		fate.Grow("NoWay", "col", tower.col, "row", tower.row)
	}
	// The world reads the answer later, on its own goroutine: the fork takes the path of the search there.
	r.fate = fate.Fork()
	p.results <- r
}

// take returns the answers to every request that was made, waiting for those that are not ready.
func (p *Planner) take() []plan {
	var plans []plan
	for ; p.pending > 0; p.pending-- {
		plans = append(plans, <-p.results)
	}
	return plans
}

// distances is the map of a grid: the number of steps from each free cell to the base, by a search from the base outwards.
func distances(blocked [rows][cols]bool) [rows][cols]int {
	var dist [rows][cols]int
	for r := range dist {
		for c := range dist[r] {
			dist[r][c] = -1
		}
	}
	dist[base.row][base.col] = 0
	queue := []cell{base}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, d := range [4]cell{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := cell{at.col + d.col, at.row + d.row}
			if n.col < 0 || n.col >= cols || n.row < 0 || n.row >= rows || blocked[n.row][n.col] || dist[n.row][n.col] >= 0 {
				continue
			}
			dist[n.row][n.col] = dist[at.row][at.col] + 1
			queue = append(queue, n)
		}
	}
	return dist
}
