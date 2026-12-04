package main

import (
	"math"

	"github.com/rm4n0s/glutter/vecmath"
)

// bot plays the game: it walks to the nearest orc and swings, then walks out of the door. The tests play whole games with it, and
// the page lets it play when CRYPT_DEMO is set or B is pressed.
func bot(w *World) Input {
	var target *Orc
	for _, o := range w.orcs {
		if o.alive && (target == nil || distance(o.pos, w.player.pos) < distance(target.pos, w.player.pos)) {
			target = o
		}
	}
	if target == nil {
		out := vecmath.Vec3{X: w.door.pos.X, Z: w.door.pos.Z + tileSize}
		if w.door.state != doorOpen || math.Abs(w.player.pos.X-w.door.pos.X) > 0.2 {
			out.Z = w.level.maxZ - 1 // wait in front of the door
		}
		return Input{Move: towards(w.player.pos, out)}
	}
	d := distance(target.pos, w.player.pos)
	return Input{Move: towards(w.player.pos, target.pos), Attack: d <= swordReach-0.2 && w.player.cooldown == 0}
}

// towards is the direction from one point of the floor to another, or nothing when they are almost the same. It has two decimals,
// as a stick that the page rounds would have: a direction that differs in its fifteenth decimal in every step is a new entry on the
// tape in every step, and one that stays the same for a few steps is one entry.
func towards(from, to vecmath.Vec3) vecmath.Vec3 {
	d := to.Sub(from)
	if l := math.Hypot(d.X, d.Z); l > 0.05 {
		return vecmath.Vec3{X: math.Round(d.X/l*100) / 100, Z: math.Round(d.Z/l*100) / 100}
	}
	return vecmath.Vec3{}
}
