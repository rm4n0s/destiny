package main

import (
	"math"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
)

// TagStageMeshFailed is the tag of the error of a stage whose mesh could not be made.
const TagStageMeshFailed = "StageMeshFailed"

// stage is what the player sees: a scene of boxes that shows what the world holds, and the camera above the player. The world
// is where the game is; the stage shows it (sync), once for each frame.
type stage struct {
	scene  *viewport3d.Scene
	camera *viewport3d.Camera
	cube   *viewport3d.Mesh

	player, sword, door *viewport3d.Item
	orcs                []*viewport3d.Item
	loot                []*viewport3d.Item

	orc, orcHurt, gold, potion viewport3d.Material
}

func color(r, g, b int) ui.Color { return ui.NewColorFromARGB(255, r, g, b) }

func phong(c ui.Color) viewport3d.Material {
	return viewport3d.NewPhongMaterial(viewport3d.PhongOpts{Color: c})
}

// newStage makes the scene of a world: the floor, the walls, the door, the player and the orcs.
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
		scene:   viewport3d.NewScene(),
		cube:    cube,
		orc:     phong(color(70, 140, 60)),
		orcHurt: phong(color(170, 90, 50)),
		gold:    phong(color(240, 200, 40)),
		potion:  phong(color(220, 60, 160)),
	}
	s.camera = viewport3d.NewCamera(viewport3d.CameraOpts{
		Distance:    25,
		FieldOfView: 0.8,
		Near:        0.1,
		// High above the door side of the room, looking down at the floor.
		Orientation: vecmath.NewQuatAxisAngle(vecmath.Vec3{X: 1}, -1.1),
	})
	s.scene.SetStyle(viewport3d.SceneStyle{
		Background: foundation.Some(color(24, 22, 30)),
		Lights: []viewport3d.DirectionalLight{{
			Direction: vecmath.Vec3{X: -0.4, Y: 1, Z: 0.5}, Color: color(255, 240, 220), Intensity: 1.0,
		}, {
			Direction: vecmath.Vec3{X: 0.8, Y: 0.4, Z: -0.3}, Color: color(150, 160, 220), Intensity: 0.35,
		}},
	})

	l := w.level
	floor := vecmath.Vec3{X: l.maxX - l.minX + 2*tileSize, Y: 0.2, Z: l.maxZ - l.minZ + 2*tileSize}
	s.box(phong(color(88, 84, 96)), vecmath.Vec3{Y: -0.1}, floor)
	wall := phong(color(104, 98, 120))
	for _, at := range l.walls {
		s.box(wall, at.Add(vecmath.Vec3{Y: 1.25}), vecmath.Vec3{X: tileSize, Y: 2.5, Z: tileSize})
	}
	s.door = s.box(phong(color(150, 100, 50)), vecmath.Vec3{}, vecmath.Vec3{X: 1})
	s.player = s.box(phong(color(60, 110, 220)), vecmath.Vec3{}, vecmath.Vec3{X: 1})
	s.sword = s.box(phong(color(220, 220, 230)), vecmath.Vec3{}, vecmath.Vec3{X: 1})
	for range w.orcs {
		s.orcs = append(s.orcs, s.box(s.orc, vecmath.Vec3{}, vecmath.Vec3{X: 1}))
	}
	s.sync(w)
	return s, nil
}

// box adds a box of a size around a point to the scene.
func (s *stage) box(mat viewport3d.Material, at, size vecmath.Vec3) *viewport3d.Item {
	it := viewport3d.NewItem(s.cube, mat)
	it.SetTransform(place(at, 0, size))
	s.scene.Add(it)
	return it
}

// place is the transform of a box of a size around a point, turned about y.
func place(at vecmath.Vec3, yaw float64, size vecmath.Vec3) vecmath.Mat4 {
	return vecmath.NewMat4Translation(at).Mul(vecmath.NewMat4RotationY(yaw)).Mul(vecmath.NewMat4Scale(size))
}

// sync shows the world.
func (s *stage) sync(w *World) {
	p := w.player
	s.player.SetTransform(place(p.pos.Add(vecmath.Vec3{Y: 0.9}), p.facing, vecmath.Vec3{X: 0.7, Y: 1.8, Z: 0.5}))
	// The sword shows for the first steps of a swing, in front of the player, sweeping from one side to the other.
	swinging := p.swing < 9
	s.sword.SetVisible(swinging)
	if swinging {
		sweep := p.facing + (float64(p.swing)/8-0.5)*1.6
		tip := p.pos.Add(vecmath.Vec3{X: math.Sin(sweep), Y: 1.1, Z: math.Cos(sweep)})
		s.sword.SetTransform(place(tip, sweep, vecmath.Vec3{X: 0.12, Y: 0.12, Z: 1.5}))
	}

	for i, o := range w.orcs {
		it := s.orcs[i]
		it.SetVisible(o.alive)
		if !o.alive {
			continue
		}
		if o.hp < orcHurtBelow {
			it.SetMaterial(s.orcHurt)
		} else {
			it.SetMaterial(s.orc)
		}
		it.SetTransform(place(o.pos.Add(vecmath.Vec3{Y: 0.8}), 0, vecmath.Vec3{X: 0.9, Y: 1.6, Z: 0.9}))
	}

	// What lies on the floor: an item of the scene for each item of the world, made when it is dropped.
	for i, item := range w.loot.items {
		if i == len(s.loot) {
			mat := s.gold
			if item.rare {
				mat = s.potion
			}
			s.loot = append(s.loot, s.box(mat, item.pos.Add(vecmath.Vec3{Y: 0.25}), vecmath.Vec3{X: 0.4, Y: 0.4, Z: 0.4}))
		}
		s.loot[i].SetVisible(!item.taken)
	}

	// The door sinks into the floor while its mechanism runs.
	sunk := 0.0
	switch w.door.state {
	case doorUnlocking:
		sunk = 1 - float64(w.door.timer)/doorDelay
	case doorOpen:
		sunk = 1
	}
	s.door.SetTransform(place(w.door.pos.Add(vecmath.Vec3{Y: 1.25 - 2.6*sunk}), 0, vecmath.Vec3{X: tileSize, Y: 2.5, Z: tileSize * 0.5}))

	// The camera follows the player a little, so that the whole room stays in the picture.
	s.camera.SetTarget(vecmath.Vec3{X: p.pos.X * 0.25, Z: p.pos.Z*0.25 + 1})
}

// dispose frees what the stage made.
func (s *stage) dispose() {
	s.scene.Clear()
	s.camera.Dispose()
	s.cube.Release()
}
