package main

import (
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/vecmath"
)

// The tags of the errors of a level that cannot be played.
const (
	TagLevelEmpty       = "LevelEmpty"
	TagLevelRagged      = "LevelRagged"
	TagLevelUnknownTile = "LevelUnknownTile"
	TagLevelNoPlayer    = "LevelNoPlayer"
	TagLevelTwoPlayers  = "LevelTwoPlayers"
	TagLevelNoDoor      = "LevelNoDoor"
)

// tileSize is the side of a tile of the level, in metres.
const tileSize = 2.0

// levelOne is the crypt: # is a wall, D the door, p the player, o an orc and . the floor.
const levelOne = `
#############
#..o.....o..#
#...........#
#......o....#
#...........#
#...........#
#...........#
#.....p.....#
######D######
`

// level is a level that was read: where everything is, in the world.
type level struct {
	cols, rows int
	walls      []vecmath.Vec3 // the middle of each wall tile
	orcs       []vecmath.Vec3
	player     vecmath.Vec3
	door       vecmath.Vec3
	// The floor that can be walked on: the rectangle inside the outer walls.
	minX, maxX, minZ, maxZ float64
}

// parseLevel reads the text of a level. A row is a line; every row has as many tiles as the first.
func parseLevel(text string) (*level, error) {
	rows := strings.Split(strings.TrimSpace(text), "\n")
	if len(rows) == 0 || rows[0] == "" {
		return nil, errors.New(TagLevelEmpty, "the level has no tiles")
	}
	l := &level{cols: len(rows[0]), rows: len(rows)}
	players, doors := 0, 0
	for r, row := range rows {
		if len(row) != l.cols {
			return nil, errors.New(TagLevelRagged, "a row of the level is not as long as the first", "row", r, "length", len(row), "want", l.cols)
		}
		for c, tile := range row {
			at := l.at(c, r)
			switch tile {
			case '#':
				l.walls = append(l.walls, at)
			case 'D':
				l.door = at
				doors++
			case 'p':
				l.player = at
				players++
			case 'o':
				l.orcs = append(l.orcs, at)
			case '.':
			default:
				return nil, errors.New(TagLevelUnknownTile, "the level has a tile that the game does not know", "row", r, "col", c, "tile", string(tile))
			}
		}
	}
	switch {
	case players == 0:
		return nil, errors.New(TagLevelNoPlayer, "the level has no player")
	case players > 1:
		return nil, errors.New(TagLevelTwoPlayers, "the level has more than one player", "players", players)
	case doors != 1:
		return nil, errors.New(TagLevelNoDoor, "the level needs one door", "doors", doors)
	}
	half := tileSize / 2
	l.minX, l.minZ = l.at(1, 1).X-half, l.at(1, 1).Z-half
	l.maxX, l.maxZ = l.at(l.cols-2, l.rows-2).X+half, l.at(l.cols-2, l.rows-2).Z+half
	return l, nil
}

// at is the middle of the tile of a column and a row: the level is centred on the origin, with its rows along +z.
func (l *level) at(col, row int) vecmath.Vec3 {
	return vecmath.Vec3{
		X: (float64(col) - float64(l.cols-1)/2) * tileSize,
		Z: (float64(row) - float64(l.rows-1)/2) * tileSize,
	}
}
