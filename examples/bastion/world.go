package main

import (
	"math"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/glutter/vecmath"
)

// The rules of the game, with no window and no GPU: a tower defence. Creeps walk from the spawn at the left to the base at the
// right. The player builds towers that shoot them and that they have to walk around; a tower that would close the way is taken
// back. The game is won when every wave is beaten, and lost when the base has no health left.
//
// Every outcome that a test may ask about is grown on the destiny tree (fate), which is passed down from Step as an argument.

const (
	cols, rows = 13, 7
	stepTime   = 1.0 / 60 // seconds of one step

	startGold  = 120
	towerCost  = 40
	bounty     = 12
	baseHealth = 5

	towerRange    = 2.6 // cells
	towerDamage   = 30
	towerCooldown = 30 // steps between two shots

	creepSpeed    = 1.5 // cells a second
	spawnInterval = 45  // steps between two creeps of a wave
	buildTime     = 300 // steps to build before a wave starts by itself
)

var (
	spawn = cell{0, rows / 2}
	base  = cell{cols - 1, rows / 2}
)

// Phase is what the game is doing.
type Phase int

const (
	Building Phase = iota // the player builds; the next wave starts when the time is up or when asked
	Wave                  // creeps come and the towers shoot
	Won
	Lost
)

// String is the name of the phase, which is also its name in the destiny tree.
func (p Phase) String() string { return [...]string{"Building", "Wave", "Won", "Lost"}[p] }

// Input is what the player asks for in one step: a move of the cursor by cells, a tower at the cursor, and the next wave now.
type Input struct {
	Col, Row int
	Build    bool
	Start    bool
}

// World is the whole game.
type World struct {
	fate    *destiny.Tree // nil when the game does not record
	waves   []wave
	wave    int // the wave that is built for or fought, from 0
	phase   Phase
	timer   int // steps left of the building, or until the next creep
	spawned int // creeps of this wave that have come

	cursor  cell
	blocked [rows][cols]bool
	dist    [rows][cols]int
	towers  []*Tower
	creeps  []*Creep
	nextID  int
	bank    *Bank
	base    *Base
	planner *Planner
	steps   int
}

// NewWorld makes the world of a script of waves. fate may be nil.
func NewWorld(script string, fate *destiny.Tree) (*World, error) {
	waves, err := parseWaves(script)
	if err != nil {
		return nil, err
	}
	w := &World{
		fate:    fate,
		waves:   waves,
		timer:   buildTime,
		cursor:  cell{cols / 2, rows / 2},
		bank:    &Bank{gold: startGold},
		base:    &Base{hp: baseHealth},
		planner: newPlanner(),
	}
	w.dist = distances(w.blocked)
	return w, nil
}

// Step plays one step of the game.
func (w *World) Step(in Input) {
	// The routes start here, whoever called Step.
	fate := w.fate.Here()
	if w.phase == Building || w.phase == Wave {
		w.applyPlans()
		w.build(fate, in)
		// The phases are one switch in one function. Each is a branch of the tree under its name: what happens in a wave reads
		// World.Step->Wave->..., and what happens while building reads World.Step->Building->...
		phase := fate.Branch(w.phase.String())
		switch w.phase {
		case Building:
			w.prepare(phase, in)
		case Wave:
			w.fight(phase)
		}
	}
	w.steps++
	w.fate.Tick()
}

// build moves the cursor and puts a tower at it when the player asks.
func (w *World) build(fate *destiny.Tree, in Input) {
	w.cursor.col = max(0, min(cols-1, w.cursor.col+in.Col))
	w.cursor.row = max(0, min(rows-1, w.cursor.row+in.Row))
	if !in.Build {
		return
	}
	at := w.cursor
	if at == spawn || at == base || w.blocked[at.row][at.col] || w.creepIn(at) {
		fate.Grow("Occupied", "col", at.col, "row", at.row)
		return
	}
	if !w.bank.spend(fate, towerCost) {
		return
	}
	w.place(fate, at)
}

// place puts a tower on a cell and asks the planner whether the creeps still have a way. Until the answer comes the creeps walk
// by the old map, in which the cell of the tower is closed.
func (w *World) place(fate *destiny.Tree, at cell) {
	w.towers = append(w.towers, &Tower{at: at})
	w.blocked[at.row][at.col] = true
	w.dist[at.row][at.col] = -1
	fate.Grow("Placed", "col", at.col, "row", at.row)
	creeps := make([]cell, len(w.creeps))
	for i, c := range w.creeps {
		creeps[i] = c.cell()
	}
	w.planner.request(fate, at, w.blocked, creeps)
}

// applyPlans takes the answers of the planner to the towers of the last step.
func (w *World) applyPlans() {
	for _, r := range w.planner.take() {
		w.applyPlan(r)
	}
}

// applyPlan uses the new map, or takes back the tower that closed the way.
func (w *World) applyPlan(r plan) {
	// The path of the search, then this function: the route says which tower, placed where in the code, led here.
	fate := r.fate.Here()
	if r.ok {
		w.dist = r.dist
		fate.Grow("Rerouted", "steps", r.dist[spawn.row][spawn.col])
		return
	}
	for i, t := range w.towers {
		if t.at == r.tower {
			w.towers = append(w.towers[:i], w.towers[i+1:]...)
			break
		}
	}
	w.blocked[r.tower.row][r.tower.col] = false
	w.dist = distances(w.blocked)
	fate.Grow("Blocked", "col", r.tower.col, "row", r.tower.row)
	w.bank.refund(fate, towerCost)
}

// prepare counts down to the next wave.
func (w *World) prepare(fate *destiny.Tree, in Input) {
	w.timer--
	if w.timer > 0 && !in.Start {
		return
	}
	w.phase, w.spawned, w.timer = Wave, 0, 0
	fate.Grow("WaveStarted", "wave", w.wave+1, "creeps", w.waves[w.wave].count, "asked", in.Start)
}

// fight plays a step of a wave: creeps come, walk and are shot.
func (w *World) fight(fate *destiny.Tree) {
	now := w.waves[w.wave]
	if w.spawned < now.count {
		if w.timer--; w.timer <= 0 {
			w.spawn(fate, now)
		}
	}
	for _, c := range w.creeps {
		c.advance(fate, w)
		if w.phase == Lost {
			return
		}
	}
	for _, t := range w.towers {
		t.update(fate, w)
	}
	// Take away the creeps that died or arrived.
	alive := w.creeps[:0]
	for _, c := range w.creeps {
		if !c.gone {
			alive = append(alive, c)
		}
	}
	w.creeps = alive

	if w.spawned == now.count && len(w.creeps) == 0 {
		if w.wave == len(w.waves)-1 {
			w.phase = Won
			fate.Grow("Victory", "waves", len(w.waves), "base", w.base.hp)
			return
		}
		w.wave++
		w.phase, w.timer = Building, buildTime
		fate.Grow("Cleared", "wave", w.wave)
	}
}

// spawn lets the next creep of the wave in.
func (w *World) spawn(fate *destiny.Tree, now wave) {
	w.nextID++
	w.creeps = append(w.creeps, &Creep{id: w.nextID, pos: centre(spawn), to: spawn, hp: now.health})
	w.spawned++
	w.timer = spawnInterval
	fate.Grow("Spawned", "creep", w.nextID, "hp", now.health)
}

// creepIn says whether a creep stands on a cell or walks to it.
func (w *World) creepIn(at cell) bool {
	for _, c := range w.creeps {
		if c.cell() == at || c.to == at {
			return true
		}
	}
	return false
}

// Bank holds the gold of the player.
type Bank struct{ gold int }

// spend takes gold for something, and reports whether there was enough.
func (b *Bank) spend(fate *destiny.Tree, cost int) bool {
	if b.gold < cost {
		fate.Grow("TooPoor", "gold", b.gold, "cost", cost)
		return false
	}
	b.gold -= cost
	fate.Grow("Paid", "gold", b.gold)
	return true
}

// refund gives the gold of a tower back.
func (b *Bank) refund(fate *destiny.Tree, cost int) {
	b.gold += cost
	fate.Grow("Refunded", "gold", b.gold)
}

// earn adds the bounty of a creep.
func (b *Bank) earn(fate *destiny.Tree, amount int) {
	b.gold += amount
	fate.Grow("Bounty", "gold", b.gold)
}

// Base is what the creeps walk to.
type Base struct{ hp int }

// hit takes a point of health for a creep that arrived. Without health the game is lost.
func (b *Base) hit(fate *destiny.Tree, w *World, c *Creep) {
	b.hp--
	fate.Grow("Damaged", "creep", c.id, "base", b.hp)
	if b.hp <= 0 {
		w.phase = Lost
		fate.Grow("Destroyed")
	}
}

// Creep is an enemy that walks to the base.
type Creep struct {
	id   int
	pos  vecmath.Vec3 // in cells: x is the column and z the row
	to   cell         // the cell it walks to
	hp   int
	gone bool
}

// cell is the cell that the creep stands on.
func (c *Creep) cell() cell { return cell{int(math.Round(c.pos.X)), int(math.Round(c.pos.Z))} }

// advance walks the creep towards the base, downhill on the map of distances.
func (c *Creep) advance(fate *destiny.Tree, w *World) {
	if c.gone {
		return
	}
	target := centre(c.to)
	d := target.Sub(c.pos)
	step := creepSpeed * stepTime
	if l := math.Hypot(d.X, d.Z); l > step {
		c.pos = c.pos.Add(d.Scale(step / l))
		return
	}
	c.pos = target
	if c.to == base {
		c.gone = true
		w.base.hit(fate, w, c)
		return
	}
	// The next cell is the neighbour that is nearest to the base.
	best, bestDist := c.to, w.dist[c.to.row][c.to.col]
	for _, n := range [4]cell{{1, 0}, {0, 1}, {0, -1}, {-1, 0}} {
		at := cell{c.to.col + n.col, c.to.row + n.row}
		if at.col < 0 || at.col >= cols || at.row < 0 || at.row >= rows {
			continue
		}
		if dist := w.dist[at.row][at.col]; dist >= 0 && (bestDist < 0 || dist < bestDist) {
			best, bestDist = at, dist
		}
	}
	c.to = best
}

// hurt takes health from the creep. Without health it dies.
func (c *Creep) hurt(fate *destiny.Tree, w *World, damage int) {
	c.hp -= damage
	fate.Grow("Damaged", "creep", c.id, "hp", c.hp)
	if c.hp <= 0 {
		c.die(fate, w)
	}
}

// die removes the creep and pays its bounty.
func (c *Creep) die(fate *destiny.Tree, w *World) {
	c.gone = true
	fate.Grow("Killed", "creep", c.id)
	w.bank.earn(fate, bounty)
}

// Tower shoots the creeps in its range.
type Tower struct {
	at       cell
	cooldown int // steps until it shoots again
	fired    int // steps since its last shot, for the picture
}

// update shoots the creep in range that is nearest to the base, when the tower is ready.
func (t *Tower) update(fate *destiny.Tree, w *World) {
	t.fired++
	if t.cooldown > 0 {
		t.cooldown--
		return
	}
	var target *Creep
	for _, c := range w.creeps {
		if c.gone || distance(c.pos, centre(t.at)) > towerRange {
			continue
		}
		if target == nil || w.dist[c.to.row][c.to.col] < w.dist[target.to.row][target.to.col] {
			target = c
		}
	}
	if target == nil {
		return
	}
	t.fire(fate, w, target)
}

// fire shoots a creep.
func (t *Tower) fire(fate *destiny.Tree, w *World, target *Creep) {
	t.cooldown, t.fired = towerCooldown, 0
	target.hurt(fate, w, towerDamage)
}

// centre is the middle of a cell.
func centre(c cell) vecmath.Vec3 { return vecmath.Vec3{X: float64(c.col), Z: float64(c.row)} }

// distance is the distance of two points on the ground, in cells.
func distance(a, b vecmath.Vec3) float64 { return math.Hypot(a.X-b.X, a.Z-b.Z) }
