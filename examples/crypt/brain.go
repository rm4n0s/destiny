package main

import "github.com/rm4n0s/destiny"

// The mind of an orc is a behaviour tree: data, walked by one function. The call stack of that function says nothing about which
// node runs, so each node is a branch of the destiny tree under its own name.

type nodeKind int

const (
	selector nodeKind = iota // runs its children until one succeeds
	sequence                 // runs its children until one fails
	action                   // does something, or checks something
)

type node struct {
	name     string
	kind     nodeKind
	children []*node
	do       func(o *Orc, fate *destiny.Tree, w *World) bool
}

// orcBrain is what every orc thinks: flee when hurt, fight what is in reach, chase what it sees, or stand.
func orcBrain() *node {
	act := func(name string, do func(o *Orc, fate *destiny.Tree, w *World) bool) *node {
		return &node{name: name, kind: action, do: do}
	}
	return &node{name: "Root", kind: selector, children: []*node{
		{name: "Flee", kind: sequence, children: []*node{act("IsHurt", (*Orc).isHurt), act("RunAway", (*Orc).runAway)}},
		{name: "Fight", kind: sequence, children: []*node{act("PlayerInReach", (*Orc).playerInReach), act("Strike", (*Orc).strike)}},
		{name: "Chase", kind: sequence, children: []*node{act("SeesPlayer", (*Orc).seesPlayer), act("Approach", (*Orc).approach)}},
		act("Idle", (*Orc).idle),
	}}
}

// run runs a node for an orc and reports whether it succeeded. It grows the result of every action.
func run(fate *destiny.Tree, n *node, o *Orc, w *World) bool {
	fate = fate.Branch(n.name)
	switch n.kind {
	case selector:
		for _, c := range n.children {
			if run(fate, c, o, w) {
				return true
			}
		}
		return false
	case sequence:
		for _, c := range n.children {
			if !run(fate, c, o, w) {
				return false
			}
		}
		return true
	}
	if !n.do(o, fate, w) {
		fate.Grow("Failed", "orc", o.id)
		return false
	}
	fate.Grow("Succeeded", "orc", o.id)
	return true
}
