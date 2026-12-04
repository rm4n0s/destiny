package main

import (
	"math"
	"math/rand/v2"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/glutter/vecmath"
)

// The rules of the game, with no window and no GPU: a crypt with orcs. The player kills the orcs with a sword, which completes a
// quest, which unlocks the door a moment later; walking out of the door wins. The page feeds the world the input of a step and
// shows what it holds.
//
// Every outcome that a test may ask about is grown on the destiny tree (fate). The tree is passed down from Step as an argument,
// because parts of the game give it names (the behaviour tree of the orcs) and carry it to a later step (the event of the quest).

const (
	stepTime = 1.0 / 60 // seconds of one step

	playerSpeed   = 5.0 // metres a second
	playerRadius  = 0.4
	playerHealth  = 100
	swordReach    = 1.9
	swordDamage   = 40
	swordCooldown = 20 // steps between two swings

	orcHealth    = 80
	orcHurtBelow = 50 // an orc with less health than this flees
	orcSpeed     = 2.4
	orcSight     = 7.0
	orcReach     = 1.2
	orcDamage    = 10
	orcCooldown  = 45 // steps between two strikes
	orcRadius    = 0.45

	questKills = 3
	doorDelay  = 60 // steps from the end of the quest to the open door
	pickReach  = 0.9
	healAmount = 30
)

// State is where a game is.
type State int

const (
	Playing State = iota
	Won
	Lost
)

// Input is what the player asks for in one step: the direction to walk in (x and z, of length at most 1) and a swing of the sword
// (the press of the button, not the held button).
type Input struct {
	Move   vecmath.Vec3
	Attack bool
}

type eventKind int

const evQuestCompleted eventKind = iota

// event is something that happened in one step and is handled at the start of the next. It carries the path that led to it.
type event struct {
	kind eventKind
	fate *destiny.Tree
}

// World is the whole game.
type World struct {
	fate   *destiny.Tree // nil when the game does not record
	level  *level
	player *Player
	orcs   []*Orc
	loot   *Loot
	quest  *Quest
	door   *Door
	events []event
	rng    *rand.Rand
	state  State
	steps  int
}

// Begin is what a game starts from: with it and the inputs of its steps, the same game is played again.
type Begin struct {
	Level string
	Seed  uint64
}

// NewWorld makes the world of a level. fate may be nil. The seed decides what the orcs drop.
func NewWorld(text string, fate *destiny.Tree, seed uint64) (*World, error) {
	l, err := parseLevel(text)
	if err != nil {
		return nil, err
	}
	fate.Start(Begin{Level: text, Seed: seed}) // a take of the tape begins here
	w := &World{
		fate:   fate,
		level:  l,
		player: &Player{pos: l.player, hp: playerHealth, facing: math.Pi},
		loot:   &Loot{},
		quest:  &Quest{need: min(questKills, len(l.orcs))},
		door:   &Door{pos: l.door},
		rng:    rand.New(rand.NewPCG(seed, seed)),
	}
	brain := orcBrain()
	for i, at := range l.orcs {
		w.orcs = append(w.orcs, &Orc{id: i + 1, pos: at, hp: orcHealth, alive: true, brain: brain})
	}
	return w, nil
}

// Step plays one step of the game.
func (w *World) Step(in Input) {
	// The routes start here, whether a test, the page or the engine below the page called Step.
	fate := w.fate.Here()
	fate.Input(in) // on the tape, for whoever plays this game again
	if w.state == Playing {
		w.dispatch()
		w.player.act(fate, w, in)
		for _, o := range w.orcs {
			if o.alive && w.state == Playing {
				o.think(fate, w)
			}
		}
		w.door.update()
		w.checkEnd(fate)
	}
	w.steps++
	w.fate.Tick()
}

// dispatch handles the events of the last step.
func (w *World) dispatch() {
	events := w.events
	w.events = nil
	for _, e := range events {
		switch e.kind {
		case evQuestCompleted:
			w.door.onQuestCompleted(e)
		}
	}
}

// checkEnd ends the game when the player walked out of the open door.
func (w *World) checkEnd(fate *destiny.Tree) {
	if w.door.state == doorOpen && w.player.pos.Z > w.door.pos.Z {
		w.state = Won
		fate.Grow("Escaped", "steps", w.steps)
	}
}

// Player is the character that the player moves.
type Player struct {
	pos      vecmath.Vec3
	facing   float64 // the angle about y that the player looks along: 0 is +z
	hp       int
	gold     int
	cooldown int // steps until the sword swings again
	swing    int // steps since the last swing, for the picture
}

func (p *Player) act(fate *destiny.Tree, w *World, in Input) {
	p.walk(w, in.Move)
	if p.cooldown > 0 {
		p.cooldown--
	}
	p.swing++
	if in.Attack {
		p.swingSword(fate, w)
	}
	p.pickUp(fate, w)
}

// walk moves the player, inside the walls. The open door is a gap in the wall.
func (p *Player) walk(w *World, move vecmath.Vec3) {
	if l := math.Hypot(move.X, move.Z); l > 1 {
		move = move.Scale(1 / l)
	} else if l == 0 {
		return
	}
	p.facing = math.Atan2(move.X, move.Z)
	p.pos = p.pos.Add(vecmath.Vec3{X: move.X, Z: move.Z}.Scale(playerSpeed * stepTime))
	l := w.level
	p.pos.X = math.Max(l.minX+playerRadius, math.Min(l.maxX-playerRadius, p.pos.X))
	maxZ := l.maxZ - playerRadius
	if w.door.state == doorOpen && math.Abs(p.pos.X-w.door.pos.X) < tileSize/2-playerRadius {
		maxZ = w.door.pos.Z + tileSize
	}
	p.pos.Z = math.Max(l.minZ+playerRadius, math.Min(maxZ, p.pos.Z))
}

// swingSword hurts every orc in reach.
func (p *Player) swingSword(fate *destiny.Tree, w *World) {
	if p.cooldown > 0 {
		fate.Grow("NotReady", "wait", p.cooldown)
		return
	}
	p.cooldown, p.swing = swordCooldown, 0
	hit := false
	for _, o := range w.orcs {
		if o.alive && distance(o.pos, p.pos) <= swordReach {
			o.hurt(fate, w, swordDamage)
			hit = true
		}
	}
	if !hit {
		fate.Grow("Missed")
	}
}

// pickUp takes what lies at the player's feet: gold, or a potion that heals.
func (p *Player) pickUp(fate *destiny.Tree, w *World) {
	for _, it := range w.loot.items {
		if it.taken || distance(it.pos, p.pos) > pickReach {
			continue
		}
		it.taken = true
		if it.rare {
			p.hp = min(playerHealth, p.hp+healAmount)
			fate.Grow("Healed", "hp", p.hp)
		} else {
			p.gold++
			fate.Grow("PickedUp", "gold", p.gold)
		}
	}
}

// hurt takes health from the player. Without health the game is lost.
func (p *Player) hurt(fate *destiny.Tree, w *World, damage int) {
	p.hp -= damage
	fate.Grow("Damaged", "hp", p.hp)
	if p.hp <= 0 {
		w.state = Lost
		fate.Grow("Died")
	}
}

// Orc is an enemy.
type Orc struct {
	id       int
	pos      vecmath.Vec3
	hp       int
	alive    bool
	cooldown int // steps until it strikes again
	brain    *node
}

// think runs the behaviour tree of the orc.
func (o *Orc) think(fate *destiny.Tree, w *World) {
	if o.cooldown > 0 {
		o.cooldown--
	}
	run(fate, o.brain, o, w)
}

// The actions of the behaviour tree.

func (o *Orc) isHurt(*destiny.Tree, *World) bool { return o.hp < orcHurtBelow }

func (o *Orc) runAway(_ *destiny.Tree, w *World) bool {
	o.step(w, o.pos.Sub(w.player.pos))
	return true
}

func (o *Orc) playerInReach(_ *destiny.Tree, w *World) bool {
	return distance(o.pos, w.player.pos) <= orcReach
}

func (o *Orc) strike(fate *destiny.Tree, w *World) bool {
	if o.cooldown > 0 {
		return false
	}
	o.cooldown = orcCooldown
	w.player.hurt(fate, w, orcDamage)
	return true
}

func (o *Orc) seesPlayer(_ *destiny.Tree, w *World) bool {
	return distance(o.pos, w.player.pos) <= orcSight
}

func (o *Orc) approach(_ *destiny.Tree, w *World) bool {
	o.step(w, w.player.pos.Sub(o.pos))
	return true
}

func (o *Orc) idle(*destiny.Tree, *World) bool { return true }

// step moves the orc along a direction, inside the walls.
func (o *Orc) step(w *World, dir vecmath.Vec3) {
	l := math.Hypot(dir.X, dir.Z)
	if l == 0 {
		return
	}
	o.pos = o.pos.Add(vecmath.Vec3{X: dir.X / l, Z: dir.Z / l}.Scale(orcSpeed * stepTime))
	lv := w.level
	o.pos.X = math.Max(lv.minX+orcRadius, math.Min(lv.maxX-orcRadius, o.pos.X))
	o.pos.Z = math.Max(lv.minZ+orcRadius, math.Min(lv.maxZ-orcRadius, o.pos.Z))
}

// hurt takes health from the orc. Without health it dies.
func (o *Orc) hurt(fate *destiny.Tree, w *World, damage int) {
	o.hp -= damage
	fate.Grow("Damaged", "orc", o.id, "hp", o.hp)
	if o.hp <= 0 {
		o.die(fate, w)
	}
}

// die removes the orc. It drops something, and the quest counts it.
func (o *Orc) die(fate *destiny.Tree, w *World) {
	o.alive = false
	fate.Grow("Died", "orc", o.id)
	w.loot.drop(fate, w, o)
	w.quest.onKill(fate, w)
}

// Loot is what lies on the floor.
type Loot struct{ items []*Item }

// Item is one thing on the floor: gold, or (rare) a potion.
type Item struct {
	pos   vecmath.Vec3
	rare  bool
	taken bool
}

// drop leaves something where an orc died: one time in four, a potion.
func (l *Loot) drop(fate *destiny.Tree, w *World, o *Orc) {
	it := &Item{pos: o.pos, rare: w.rng.IntN(4) == 0}
	l.items = append(l.items, it)
	if it.rare {
		fate.Grow("RareDrop", "orc", o.id)
		return
	}
	fate.Grow("CommonDrop", "orc", o.id)
}

// Quest is the task of the level: kill the orcs.
type Quest struct {
	kills, need int
	done        bool
}

// onKill counts a dead orc. The last one completes the quest, which the door hears of in the next step.
func (q *Quest) onKill(fate *destiny.Tree, w *World) {
	q.kills++
	if q.kills < q.need {
		fate.Grow("Advanced", "kills", q.kills, "need", q.need)
		return
	}
	q.done = true
	fate.Grow("Completed", "kills", q.kills)
	// The event is handled later, when this function has returned: the fork keeps the path that led here.
	w.events = append(w.events, event{kind: evQuestCompleted, fate: fate.Fork()})
}

type doorState int

const (
	doorLocked doorState = iota
	doorUnlocking
	doorOpen
)

// Door is the way out.
type Door struct {
	pos   vecmath.Vec3
	state doorState
	timer int
	// cause is the path that unlocked the door, kept for the step in which it opens.
	cause *destiny.Tree
}

// onQuestCompleted starts the mechanism of the door.
func (d *Door) onQuestCompleted(e event) {
	d.state, d.timer = doorUnlocking, doorDelay
	fate := e.fate.Here()
	fate.Grow("Unlocking", "steps", doorDelay)
	d.cause = fate
}

// update opens the door when its mechanism has run.
func (d *Door) update() {
	if d.state != doorUnlocking {
		return
	}
	if d.timer--; d.timer > 0 {
		return
	}
	d.state = doorOpen
	d.cause.Here().Grow("Opened")
}

// distance is the distance of two points on the floor.
func distance(a, b vecmath.Vec3) float64 { return math.Hypot(a.X-b.X, a.Z-b.Z) }
