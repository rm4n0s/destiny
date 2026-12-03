package main

import (
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
)

// TagStageMeshFailed is the tag of the error of a stage whose mesh could not be made.
const TagStageMeshFailed = "StageMeshFailed"

// cellSize is the side of a cell of the grid, in metres.
const cellSize = 1.6

// stage is what the player sees: a scene of boxes that shows what the world holds. The world is where the game is; the stage shows
// it (sync), once for each frame.
type stage struct {
	scene  *viewport3d.Scene
	camera *viewport3d.Camera
	cube   *viewport3d.Mesh

	cursor *viewport3d.Item
	towers map[cell]*viewport3d.Item
	creeps map[int]*viewport3d.Item

	tower, firing, creep, hurt viewport3d.Material
}

func color(r, g, b int) ui.Color { return ui.NewColorFromARGB(255, r, g, b) }

func phong(c ui.Color) viewport3d.Material {
	return viewport3d.NewPhongMaterial(viewport3d.PhongOpts{Color: c})
}

// newStage makes the scene of a world: the ground, the spawn, the base and the cursor. Towers and creeps are added as they come.
func newStage(w *World) (*stage, error) {
	// A cube of side 1 around the origin, with 8 shared vertices: every box of the game is this mesh, scaled.
	cube, err := viewport3d.NewMesh(viewport3d.MeshData{
		Positions: []float32{-.5, -.5, -.5, .5, -.5, -.5, .5, .5, -.5, -.5, .5, -.5, -.5, -.5, .5, .5, -.5, .5, .5, .5, .5, -.5, .5, .5},
		Indices16: []uint16{4, 5, 6, 4, 6, 7, 1, 0, 3, 1, 3, 2, 5, 1, 2, 5, 2, 6, 0, 4, 7, 0, 7, 3, 7, 6, 2, 7, 2, 3, 0, 1, 5, 0, 5, 4},
	})
	if err != nil {
		return nil, errors.NewErr(TagStageMeshFailed, err)
	}
	s := &stage{
		scene:  viewport3d.NewScene(),
		cube:   cube,
		towers: map[cell]*viewport3d.Item{},
		creeps: map[int]*viewport3d.Item{},
		tower:  phong(color(70, 110, 200)),
		firing: phong(color(250, 230, 120)),
		creep:  phong(color(200, 60, 60)),
		hurt:   phong(color(120, 40, 60)),
	}
	s.camera = viewport3d.NewCamera(viewport3d.CameraOpts{
		Distance:    23,
		FieldOfView: 0.8,
		Near:        0.1,
		Target:      vecmath.Vec3{Z: 0.8},
		// High above the near side of the field, looking down at it.
		Orientation: vecmath.NewQuatAxisAngle(vecmath.Vec3{X: 1}, -1.05),
	})
	s.scene.SetStyle(viewport3d.SceneStyle{
		Background: foundation.Some(color(20, 26, 30)),
		Lights: []viewport3d.DirectionalLight{{
			Direction: vecmath.Vec3{X: -0.4, Y: 1, Z: 0.5}, Color: color(255, 245, 230), Intensity: 1.0,
		}, {
			Direction: vecmath.Vec3{X: 0.8, Y: 0.4, Z: -0.3}, Color: color(150, 170, 220), Intensity: 0.35,
		}},
	})

	light, dark := phong(color(84, 120, 84)), phong(color(74, 108, 76))
	for row := range rows {
		for col := range cols {
			mat := light
			if (row+col)%2 == 1 {
				mat = dark
			}
			s.box(mat, at(vecmath.Vec3{X: float64(col), Z: float64(row)}, -0.1), vecmath.Vec3{X: cellSize, Y: 0.2, Z: cellSize})
		}
	}
	s.box(phong(color(150, 70, 190)), at(centre(spawn), 0.05), vecmath.Vec3{X: cellSize * 0.9, Y: 0.1, Z: cellSize * 0.9})
	s.box(phong(color(230, 190, 70)), at(centre(base), 0.7), vecmath.Vec3{X: cellSize * 0.9, Y: 1.4, Z: cellSize * 0.9})
	s.cursor = s.box(phong(color(240, 240, 240)), vecmath.Vec3{}, vecmath.Vec3{X: 1})
	s.sync(w)
	return s, nil
}

// at is the place in the scene of a point of the grid (x the column, z the row), at a height.
func at(p vecmath.Vec3, height float64) vecmath.Vec3 {
	return vecmath.Vec3{X: (p.X - float64(cols-1)/2) * cellSize, Y: height, Z: (p.Z - float64(rows-1)/2) * cellSize}
}

// box adds a box of a size around a point to the scene.
func (s *stage) box(mat viewport3d.Material, at, size vecmath.Vec3) *viewport3d.Item {
	it := viewport3d.NewItem(s.cube, mat)
	it.SetTransform(vecmath.NewMat4Translation(at).Mul(vecmath.NewMat4Scale(size)))
	s.scene.Add(it)
	return it
}

func move(it *viewport3d.Item, at, size vecmath.Vec3) {
	it.SetTransform(vecmath.NewMat4Translation(at).Mul(vecmath.NewMat4Scale(size)))
}

// sync shows the world.
func (s *stage) sync(w *World) {
	move(s.cursor, at(centre(w.cursor), 0.06), vecmath.Vec3{X: cellSize * 0.96, Y: 0.06, Z: cellSize * 0.96})

	// A tower of the world has an item, made when it is first seen. A tower that the planner took back is hidden.
	for c, it := range s.towers {
		it.SetVisible(w.blocked[c.row][c.col])
	}
	for _, t := range w.towers {
		it := s.towers[t.at]
		if it == nil {
			it = s.box(s.tower, at(centre(t.at), 0.9), vecmath.Vec3{X: cellSize * 0.6, Y: 1.8, Z: cellSize * 0.6})
			s.towers[t.at] = it
		}
		// A tower lights up for a moment when it shoots.
		if t.fired < 6 {
			it.SetMaterial(s.firing)
		} else {
			it.SetMaterial(s.tower)
		}
	}

	// A creep of the world has an item; the items of the creeps that are gone are taken out of the scene.
	alive := map[int]bool{}
	for _, c := range w.creeps {
		alive[c.id] = true
		it := s.creeps[c.id]
		if it == nil {
			it = s.box(s.creep, vecmath.Vec3{}, vecmath.Vec3{X: 1})
			s.creeps[c.id] = it
		}
		if c.hp <= towerDamage {
			it.SetMaterial(s.hurt)
		}
		move(it, at(c.pos, 0.35), vecmath.Vec3{X: cellSize * 0.45, Y: 0.7, Z: cellSize * 0.45})
	}
	for id, it := range s.creeps {
		if !alive[id] {
			s.scene.Remove(it)
			delete(s.creeps, id)
		}
	}
}

// dispose frees what the stage made.
func (s *stage) dispose() {
	s.scene.Clear()
	s.camera.Dispose()
	s.cube.Release()
}
