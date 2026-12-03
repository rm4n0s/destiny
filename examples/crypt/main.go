// Command crypt is a small 3D game that shows what github.com/rm4n0s/destiny is for. The player (the blue box) kills three orcs
// (the green boxes) with a sword, which completes a quest, which unlocks the door a second later; walking out of the door wins.
//
// The game is made with Glutter: a viewport3d.View for the crypt and Material widgets over it. Its rules are in world.go, with no
// window, and grow a destiny tree: tests ask the tree which paths a game took (world_test.go, game_test.go).
//
// Run it with: go run ./crypt (from the directory examples)
//
// Keys: WASD or the arrows walk, Space swings the sword, B lets the bot play, T prints the tree of the last five seconds, Enter
// plays again when the game is over.
//
// Environment: CRYPT_RECORD=<file> records the tree of the game in the file, a line every second (the game holds no more than a
// second of leaves in memory); without it the game records nothing and its tree is nil. CRYPT_DEMO=1 starts with the bot playing.
package main

import (
	"fmt"
	"log"
	"log/slog"
	"math"
	"os"
	"time"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/destiny/examples/record"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/scheduler"
	"github.com/rm4n0s/glutter/services"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
)

func main() {
	rec, err := record.Open(os.Getenv("CRYPT_RECORD"))
	if err != nil {
		slog.Error("the game is not recorded", "err", err)
	}
	err = m.RunApp(NewGameApp(GameOpts{Record: rec, Demo: os.Getenv("CRYPT_DEMO") != ""}), m.RunAppOpts{
		AppID:  "dev.destiny.crypt",
		Window: m.WindowConfig{Title: "Crypt", Size: m.Size{Width: 1100, Height: 720}},
	})
	if cerr := rec.Close(); cerr != nil {
		slog.Error("the recording did not close well", "err", cerr)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// GameOpts are the options of the game.
type GameOpts struct {
	// Fate is the tree that the game grows. Nil records nothing, unless Record is set.
	Fate *destiny.Tree
	// Record writes the tree of the game to a file; it has a tree of its own.
	Record *record.Recording
	// Demo lets the bot play.
	Demo bool
	// Level is the text of the level; the default is the crypt.
	Level string
}

// GameApp is the Material app.
type GameApp struct {
	m.StatelessWidget
	opts GameOpts
}

// NewGameApp creates the app.
func NewGameApp(opts GameOpts) *GameApp { return &GameApp{opts: opts} }

// Build makes the app with the page of the game.
func (a *GameApp) Build(bc m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Crypt",
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.DeepPurple.Primary), Brightness: m.BrightnessDark}),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewGamePage(a.opts),
	})
}

// GamePage is the page: the view of the crypt with the heads-up display over it.
type GamePage struct {
	m.StatefulWidget
	opts GameOpts
}

// NewGamePage creates the page.
func NewGamePage(opts GameOpts) *GamePage {
	return &GamePage{StatefulWidget: m.NewStatefulWidgetBase(), opts: opts}
}

// CreateState creates the state.
func (p *GamePage) CreateState() m.State { return &gameState{} }

type gameState struct {
	m.StateOf[*GamePage]
	m.SingleTickerProvider
	ticker *scheduler.Ticker
	last   time.Duration
	behind float64 // seconds of the game that are not played yet

	fate     *destiny.Tree
	rec      *record.Recording
	world    *World
	stage    *stage
	loadErr  string
	keyboard *services.HardwareKeyboard

	// pilot plays instead of the keys when it is set: the bot.
	pilot func(*World) Input
	// swingHeld is whether Space was down in the last frame, so that holding it is not another swing.
	swingHeld bool

	// What the heads-up display shows, to rebuild it when it changes and not at every frame.
	shown hud
}

// hud is what the heads-up display shows.
type hud struct {
	hp, kills, gold int
	state           State
	door            doorState
	demo            bool
}

// InitState makes the world and the stage and starts the frames.
func (s *gameState) InitState() {
	opts := s.Widget().opts
	s.fate, s.rec = opts.Fate, opts.Record
	if s.rec != nil {
		s.fate = s.rec.Tree()
	}
	if opts.Demo {
		s.pilot = bot
	}
	s.keyboard = m.WidgetsBindingOf(s.Context()).Keyboard()
	if err := s.start(); err != nil {
		slog.Error("the game did not start", "err", err)
		s.loadErr = "The game could not start: " + err.Error()
		return
	}
	s.ticker = s.CreateTicker(s.tick)
	s.ticker.Start()
}

// start makes a new world and its stage.
func (s *gameState) start() error {
	text := s.Widget().opts.Level
	if text == "" {
		text = levelOne
	}
	w, err := NewWorld(text, s.fate, uint64(time.Now().UnixNano()))
	if err != nil {
		return err
	}
	st, err := newStage(w)
	if err != nil {
		return err
	}
	if s.stage != nil {
		s.stage.dispose()
	}
	s.world, s.stage, s.behind = w, st, 0
	return nil
}

// Dispose stops the frames, writes what is left of the recording and frees the stage.
func (s *gameState) Dispose() {
	if s.ticker != nil {
		s.ticker.Dispose()
	}
	s.rec.Flush()
	if s.stage != nil {
		s.stage.dispose()
	}
}

// tick is the frame of the page: it plays the steps of the world that the time since the last frame asks for, and shows the world.
func (s *gameState) tick(elapsed time.Duration) {
	dt := (elapsed - s.last).Seconds()
	s.last = elapsed
	if dt <= 0 {
		return
	}
	// A window that was dragged or a long pause does not make the game jump.
	s.behind += math.Min(dt, 0.1)
	in := s.readInput()
	for s.behind >= stepTime-1e-9 {
		s.behind -= stepTime
		if s.pilot != nil {
			in = s.pilot(s.world)
		}
		s.world.Step(in)
		in.Attack = false // a press is one swing
		// A game that records writes its tree out every second, and so keeps no more than a second of it.
		if s.world.steps%60 == 0 {
			s.rec.Flush()
		}
	}
	s.stage.sync(s.world)
	if now := s.hud(); now != s.shown {
		s.SetState(func() { s.shown = now })
	}
}

func (s *gameState) hud() hud {
	w := s.world
	return hud{hp: w.player.hp, kills: w.quest.kills, gold: w.player.gold, state: w.state, door: w.door.state, demo: s.pilot != nil}
}

// readInput gathers what the player asks for in this frame from the keys that are down.
func (s *gameState) readInput() Input {
	down := s.keyboard.IsLogicalKeyPressed
	axis := func(neg, pos, neg2, pos2 services.LogicalKeyboardKey) float64 {
		v := 0.0
		if down(neg) || down(neg2) {
			v--
		}
		if down(pos) || down(pos2) {
			v++
		}
		return v
	}
	// The camera looks along -z: forward is -z, and right is +x.
	move := vecmath.Vec3{
		X: axis(services.LogicalKeyboardKeyKeyA, services.LogicalKeyboardKeyKeyD, services.LogicalKeyboardKeyArrowLeft, services.LogicalKeyboardKeyArrowRight),
		Z: axis(services.LogicalKeyboardKeyKeyW, services.LogicalKeyboardKeyKeyS, services.LogicalKeyboardKeyArrowUp, services.LogicalKeyboardKeyArrowDown),
	}
	swing := down(services.LogicalKeyboardKeySpace)
	press := swing && !s.swingHeld
	s.swingHeld = swing
	return Input{Move: move, Attack: press}
}

// key handles the keys that are not held: B gives the game to the bot or takes it back, T prints the tree, Enter plays again.
func (s *gameState) key(_ *m.FocusNode, ev services.KeyEvent) m.KeyEventResult {
	if _, ok := ev.(*services.KeyDownEvent); !ok {
		return m.KeyEventResultIgnored
	}
	switch ev.LogicalKey() {
	case services.LogicalKeyboardKeyKeyB:
		if s.pilot == nil {
			s.pilot = bot
		} else {
			s.pilot = nil
		}
		return m.KeyEventResultHandled
	case services.LogicalKeyboardKeyKeyT:
		// The last five seconds of the game, as a tree. A game that records has written most of them to its file already.
		now := s.world.steps
		fmt.Println(s.fate.During(now-300, now))
		return m.KeyEventResultHandled
	case services.LogicalKeyboardKeyEnter:
		if s.world.state != Playing {
			s.restart()
			return m.KeyEventResultHandled
		}
	}
	return m.KeyEventResultIgnored
}

// restart starts the game again.
func (s *gameState) restart() {
	if err := s.start(); err != nil {
		slog.Error("the game did not start again", "err", err)
		return
	}
	s.SetState(func() { s.shown = s.hud() })
}

// Build makes the view with the heads-up display over it.
func (s *gameState) Build(bc m.BuildContext) m.Widget {
	if s.loadErr != "" {
		return m.NewScaffold(m.ScaffoldOpts{Body: m.NewCenter(m.NewPadding(m.NewEdgeInsetsAll(24), m.NewText(s.loadErr)))})
	}
	view := viewport3d.NewView(s.stage.scene, s.stage.camera, viewport3d.ViewOpts{
		NoNavigation:   true,
		Continuous:     true,
		SemanticsLabel: "Crypt: a room with a player, orcs and a door",
		Fallback: m.NewCenter(m.NewPadding(m.NewEdgeInsetsAll(24), m.NewText(
			"This game needs a GPU renderer: Vulkan, Direct3D 12, Metal, WebGPU or WebGL 2.", m.TextOpts{TextAlign: m.TextAlignCenter}))),
	})
	children := []m.Widget{
		m.NewFocus(view, m.FocusOpts{Autofocus: true, OnKeyEvent: s.key}),
		m.NewPositioned(s.status(bc), m.PositionedOpts{Left: m.Some(16.0), Top: m.Some(16.0)}),
		m.NewPositioned(s.hint(bc), m.PositionedOpts{Left: m.Some(0.0), Right: m.Some(0.0), Bottom: m.Some(12.0)}),
	}
	if end := s.end(bc); end != nil {
		children = append(children, m.NewPositionedFill(end))
	}
	return m.NewScaffold(m.ScaffoldOpts{Body: m.NewStack(children, m.StackOpts{Fit: m.StackFitExpand})})
}

// status shows the health, the quest, the gold and the door.
func (s *gameState) status(bc m.BuildContext) m.Widget {
	h := s.shown
	door := "The door is locked"
	switch h.door {
	case doorUnlocking:
		door = "The door is opening"
	case doorOpen:
		door = "The door is open"
	}
	lines := []m.Widget{
		m.NewText(fmt.Sprintf("Health %d", h.hp), m.TextOpts{Style: m.ThemeOf(bc).TextTheme.TitleMedium}),
		m.NewText(fmt.Sprintf("Orcs %d / %d", h.kills, s.world.quest.need)),
		m.NewText(fmt.Sprintf("Gold %d", h.gold)),
		m.NewText(door),
	}
	if s.rec != nil {
		lines = append(lines, m.NewText("Recording", m.TextOpts{Style: m.NewTextStyle(m.TextStyleOpts{Color: m.Some(m.Colors.Red.Shade300())})}))
	}
	if h.demo {
		lines = append(lines, m.NewText("The bot plays"))
	}
	return m.NewCard(m.NewPadding(m.NewEdgeInsetsSymmetric(14, 10),
		m.NewColumn(lines, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin, CrossAxisAlignment: m.CrossAxisAlignmentStart})))
}

// hint tells what the keys are, at the bottom of the view.
func (s *gameState) hint(bc m.BuildContext) m.Widget {
	return m.NewIgnorePointer(m.NewCenter(m.NewCard(m.NewPadding(m.NewEdgeInsetsSymmetric(14, 6), m.NewText(
		"WASD or arrows: walk   Space: sword   B: bot   T: print the tree",
		m.TextOpts{Style: m.ThemeOf(bc).TextTheme.LabelLarge})))))
}

// end is what is shown over the view when the game is over, or nil while it is played.
func (s *gameState) end(bc m.BuildContext) m.Widget {
	var title string
	switch s.shown.state {
	case Won:
		title = "You escaped!"
	case Lost:
		title = "You died"
	default:
		return nil
	}
	card := m.NewCard(m.NewPadding(m.NewEdgeInsetsAll(24), m.NewColumn([]m.Widget{
		m.NewText(title, m.TextOpts{Style: m.ThemeOf(bc).TextTheme.HeadlineMedium}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)}),
		m.NewFilledButton(s.restart, m.NewText("Play again")),
	}, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin})))
	return m.NewColoredBox(ui.NewColorFromARGB(120, 0, 0, 0), m.NewCenter(card))
}
