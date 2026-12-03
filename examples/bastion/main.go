// Command bastion is a small 3D tower defence that shows what github.com/rm4n0s/destiny is for. Creeps (the red boxes) walk from
// the spawn at the left to the base at the right. The player builds towers (the blue boxes) that shoot them and that they have to
// walk around; a tower that would close the way is taken back. Three waves beaten win the game.
//
// The game is made with Glutter: a viewport3d.View for the field and Material widgets over it. Its rules are in world.go, with no
// window, and grow a destiny tree: tests ask the tree which paths a game took (world_test.go, game_test.go). The way of the creeps
// is planned on another goroutine (planner.go), and the phases of the game are a state machine (World.Step).
//
// Run it with: go run ./bastion (from the directory examples)
//
// Keys: the arrows move the cursor, Space builds a tower, Enter starts the next wave (and plays again when the game is over), B
// lets the bot play, T prints the tree of the last five seconds.
//
// Environment: BASTION_RECORD=<file> records the tree of the game in the file, a line every second; without it the game records
// nothing and its tree is nil. BASTION_DEMO=1 starts with the bot playing.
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
	"github.com/rm4n0s/glutter/viewport3d"
)

func main() {
	rec, err := record.Open(os.Getenv("BASTION_RECORD"))
	if err != nil {
		slog.Error("the game is not recorded", "err", err)
	}
	err = m.RunApp(NewGameApp(GameOpts{Record: rec, Demo: os.Getenv("BASTION_DEMO") != ""}), m.RunAppOpts{
		AppID:  "dev.destiny.bastion",
		Window: m.WindowConfig{Title: "Bastion", Size: m.Size{Width: 1100, Height: 720}},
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
	// Waves is the script of the waves; the default is three waves.
	Waves string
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
		Title:                      "Bastion",
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.Teal.Primary), Brightness: m.BrightnessDark}),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewGamePage(a.opts),
	})
}

// GamePage is the page: the view of the field with the heads-up display over it.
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

	fate    *destiny.Tree
	rec     *record.Recording
	world   *World
	stage   *stage
	loadErr string

	// asked is what the keys asked for since the last step.
	asked Input
	// pilot plays instead of the keys when it is set: the bot.
	pilot func(*World) Input

	// What the heads-up display shows, to rebuild it when it changes and not at every frame.
	shown hud
}

// hud is what the heads-up display shows.
type hud struct {
	gold, base, wave int
	phase            Phase
	seconds          int // until the next wave starts by itself
	demo             bool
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
	script := s.Widget().opts.Waves
	if script == "" {
		script = defaultWaves
	}
	w, err := NewWorld(script, s.fate)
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
	s.world, s.stage, s.behind, s.asked = w, st, 0, Input{}
	s.shown = s.hud()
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
	for s.behind >= stepTime-1e-9 {
		s.behind -= stepTime
		in := s.asked
		s.asked = Input{} // what the keys asked for is done once
		if s.pilot != nil {
			in = s.pilot(s.world)
		}
		s.world.Step(in)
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
	h := hud{gold: w.bank.gold, base: w.base.hp, wave: w.wave + 1, phase: w.phase, demo: s.pilot != nil}
	if w.phase == Building {
		h.seconds = (w.timer + 59) / 60
	}
	return h
}

// key handles the keys: the arrows move the cursor, Space builds, Enter starts the wave or the next game, B gives the game to the
// bot or takes it back, T prints the tree.
func (s *gameState) key(_ *m.FocusNode, ev services.KeyEvent) m.KeyEventResult {
	if _, ok := ev.(*services.KeyUpEvent); ok {
		return m.KeyEventResultIgnored
	}
	_, repeat := ev.(*services.KeyRepeatEvent)
	switch ev.LogicalKey() {
	case services.LogicalKeyboardKeyArrowLeft:
		s.asked.Col--
	case services.LogicalKeyboardKeyArrowRight:
		s.asked.Col++
	case services.LogicalKeyboardKeyArrowUp:
		s.asked.Row--
	case services.LogicalKeyboardKeyArrowDown:
		s.asked.Row++
	case services.LogicalKeyboardKeySpace:
		s.asked.Build = s.asked.Build || !repeat
	case services.LogicalKeyboardKeyEnter:
		if s.world.phase == Won || s.world.phase == Lost {
			s.restart()
		} else {
			s.asked.Start = s.asked.Start || !repeat
		}
	case services.LogicalKeyboardKeyKeyB:
		if repeat {
			break
		}
		if s.pilot == nil {
			s.pilot = bot
		} else {
			s.pilot = nil
		}
	case services.LogicalKeyboardKeyKeyT:
		// The last five seconds of the game, as a tree. A game that records has written most of them to its file already.
		now := s.world.steps
		fmt.Println(s.fate.During(now-300, now))
	default:
		return m.KeyEventResultIgnored
	}
	return m.KeyEventResultHandled
}

// restart starts the game again.
func (s *gameState) restart() {
	if err := s.start(); err != nil {
		slog.Error("the game did not start again", "err", err)
		return
	}
	s.SetState(func() {})
}

// Build makes the view with the heads-up display over it.
func (s *gameState) Build(bc m.BuildContext) m.Widget {
	if s.loadErr != "" {
		return m.NewScaffold(m.ScaffoldOpts{Body: m.NewCenter(m.NewPadding(m.NewEdgeInsetsAll(24), m.NewText(s.loadErr)))})
	}
	view := viewport3d.NewView(s.stage.scene, s.stage.camera, viewport3d.ViewOpts{
		NoNavigation:   true,
		Continuous:     true,
		SemanticsLabel: "Bastion: a field with towers, creeps and a base",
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

// status shows the gold, the base, the wave and what the game is doing.
func (s *gameState) status(bc m.BuildContext) m.Widget {
	h := s.shown
	doing := "The creeps are coming"
	if h.phase == Building {
		doing = fmt.Sprintf("Build! The wave comes in %d s", h.seconds)
	}
	lines := []m.Widget{
		m.NewText(fmt.Sprintf("Gold %d", h.gold), m.TextOpts{Style: m.ThemeOf(bc).TextTheme.TitleMedium}),
		m.NewText(fmt.Sprintf("Base %d", h.base)),
		m.NewText(fmt.Sprintf("Wave %d / %d", h.wave, len(s.world.waves))),
		m.NewText(doing),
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
		fmt.Sprintf("Arrows: cursor   Space: tower (%d gold)   Enter: next wave   B: bot   T: print the tree", towerCost),
		m.TextOpts{Style: m.ThemeOf(bc).TextTheme.LabelLarge})))))
}

// end is what is shown over the view when the game is over, or nil while it is played.
func (s *gameState) end(bc m.BuildContext) m.Widget {
	var title string
	switch s.shown.phase {
	case Won:
		title = "The bastion stands!"
	case Lost:
		title = "The bastion fell"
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
