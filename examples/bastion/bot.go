package main

// A bot that plays the game: it builds towers along the way of the creeps and starts the waves. The tests play whole games with
// it, and the page lets it play when BASTION_DEMO is set or B is pressed.

// plan of the bot: the cells of its towers, in the order it builds them as its gold allows.
var botTowers = []cell{{4, 2}, {4, 4}, {7, 2}, {7, 4}, {10, 2}, {10, 4}, {5, 3}, {8, 3}}

// bot returns what a player who follows the plan asks for in this step.
func bot(w *World) Input {
	var want *cell
	for i := range botTowers {
		c := botTowers[i]
		if !w.blocked[c.row][c.col] {
			want = &c
			break
		}
	}
	if want == nil || w.bank.gold < towerCost {
		return Input{Start: w.phase == Building}
	}
	// Walk the cursor to the cell, one step at a time, and build there. The planner needs a step to answer.
	in := Input{Col: sign(want.col - w.cursor.col), Row: sign(want.row - w.cursor.row)}
	if w.cursor == *want && w.planner.pending == 0 {
		in.Build = true
	}
	return in
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}
