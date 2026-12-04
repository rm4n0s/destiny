package destiny_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	stdErrors "errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/errors"
)

func TestTick_NumbersTheLeaves(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 50, false)

	g.Tick()        // tick 0
	g.enemy.hp = 12 // the enemy is hurt between two frames
	g.Tick()        // tick 1
	g.Tick()        // tick 2

	attacked := tree.Find("EnemyAI.attack.Attacked")
	fled := tree.Find("EnemyAI.flee.LowHealth")
	if len(attacked) != 1 || attacked[0].Tick != 0 {
		t.Errorf("attacks: %d", len(attacked))
	}
	if len(fled) != 2 || fled[0].Tick != 1 || fled[1].Tick != 2 {
		t.Errorf("flights: %d", len(fled))
	}
	if got := tree.Tick(); got != 4 {
		t.Errorf("Tick() = %d after three frames and one more call, want 4", got)
	}
}

func TestDuring_KeepsTheLeavesOfSomeTicks(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 50, false)
	g.Tick()
	g.enemy.hp = 12
	g.Tick()
	g.Tick()

	wantRoutes(t, tree.During(0, 0),
		"Game.Tick->EnemyAI.decide->EnemyAI.attack.Attacked",
		"Game.Tick->Loot.roll.CommonDrop",
	)
	late := tree.During(1, 2)
	wantRoutes(t, late,
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth",
		"Game.Tick->Loot.roll.CommonDrop",
	)
	if late.HasRoute("Attacked") {
		t.Error("the attack of tick 0 is in the ticks 1 to 2")
	}
	if got := late.Len(); got != 4 {
		t.Errorf("Len() = %d, want 4", got)
	}
	if got := tree.During(7, 9).Len(); got != 0 {
		t.Errorf("ticks that did not happen have %d leaves", got)
	}

	// The copy and the tree grow apart.
	g.Tick()
	if late.Len() != 4 || tree.Len() != 8 {
		t.Errorf("after one more frame: copy %d, tree %d", late.Len(), tree.Len())
	}
}

func TestDump_WritesTheLeavesAndForgetsThem(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 12, true)
	var file bytes.Buffer

	g.Tick()
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	if got := tree.Len(); got != 0 {
		t.Errorf("the tree holds %d leaves after a dump", got)
	}
	if got := strings.Count(file.String(), "\n"); got != 1 {
		t.Errorf("one dump wrote %d lines", got)
	}

	// A dump with nothing to write writes nothing.
	size := file.Len()
	if err := tree.Dump(&file); err != nil || file.Len() != size {
		t.Errorf("an empty dump: err %v, %d bytes more", err, file.Len()-size)
	}

	g.Tick()
	g.Tick()
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}

	loaded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	wantRoutes(t, loaded,
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth",
		"Game.Tick->Loot.roll.RareDrop",
	)
	fled := loaded.Find("EnemyAI.flee.LowHealth")
	if len(fled) != 3 {
		t.Fatalf("%d flights were loaded, want 3", len(fled))
	}
	for i, l := range fled {
		if l.Tick != i || l.Metadata["hp"] != float64(12) {
			t.Errorf("flight %d: tick %d, metadata %v", i, l.Tick, l.Metadata)
		}
	}
	want := strings.Join([]string{
		"Game.Tick",
		"├── EnemyAI.decide",
		"│   └── EnemyAI.flee",
		"│       └── [LowHealth] x3",
		"└── Loot.roll",
		"    └── [RareDrop] x3",
	}, "\n")
	if got := loaded.String(); got != want {
		t.Errorf("the loaded tree:\n%s\nwant:\n%s", got, want)
	}
}

func TestDump_ToAFileKeepsALongSessionSmall(t *testing.T) {
	name := filepath.Join(t.TempDir(), "session.destiny")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	tree := destiny.NewTree()
	g := NewGame(tree, 50, false)

	most := 0
	for frame := range 1000 {
		g.Tick()
		most = max(most, tree.Len())
		if frame%60 == 59 { // once a second
			if err := tree.Dump(file); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tree.Dump(file); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if most > 120 {
		t.Errorf("the tree held up to %d leaves, want at most the 120 of a second", most)
	}

	file, err = os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }() // it was only read
	loaded, err := destiny.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Len(); got != 2000 {
		t.Errorf("%d leaves were loaded, want 2000", got)
	}
	last := loaded.During(999, 999)
	wantRoutes(t, last,
		"Game.Tick->EnemyAI.decide->EnemyAI.attack.Attacked",
		"Game.Tick->Loot.roll.CommonDrop",
	)
}

type brokenDisk struct{ err error }

func (d brokenDisk) Write([]byte) (int, error) { return 0, d.err }

func TestDump_KeepsTheLeavesWhenTheWriterFails(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 12, true)
	g.Tick()
	full := stdErrors.New("no space left on device")

	err := tree.Dump(brokenDisk{full})

	e, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("Dump returned %T (%v), want an *errors.Error", err, err)
	}
	if e.Tag != destiny.TagDumpWriteFailed || !errors.Is(err, full) || e.Metadata["leaves"] != 2 {
		t.Errorf("tag %q, original %v, metadata %v", e.Tag, e.OriginalErr, e.Metadata)
	}
	if !e.HasRoute("Tree.Dump.DumpWriteFailed") {
		t.Errorf("the route of the error: %s", e.Route())
	}
	if got := tree.Len(); got != 2 {
		t.Fatalf("the tree holds %d leaves after a failed dump, want 2", got)
	}

	// What grew after the failure comes after what was kept, and the next dump writes all of it.
	g.Tick()
	var file bytes.Buffer
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	loaded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	ticks := []int{}
	for _, l := range loaded.Leaves() {
		ticks = append(ticks, l.Tick)
	}
	if !slices.Equal(ticks, []int{0, 0, 1, 1}) {
		t.Errorf("the ticks of the leaves: %v", ticks)
	}
}

func TestDump_WritesWhatJSONCannotHoldAsText(t *testing.T) {
	tree := destiny.NewTree()
	tree.Grow("Odd", "speed", math.NaN(), "callback", func() {}, "hp", 12)
	var file bytes.Buffer

	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	loaded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	m := loaded.Leaves()[0].Metadata
	if m["speed"] != "NaN" || m["hp"] != float64(12) {
		t.Errorf("metadata: %v", m)
	}
	if s, ok := m["callback"].(string); !ok || !strings.HasPrefix(s, "0x") {
		t.Errorf("the function was written as %v", m["callback"])
	}
}

func TestLoad_ReturnsWhatItReadBeforeABrokenLine(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 12, true)
	var file bytes.Buffer
	g.Tick()
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	g.Tick()
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	// The game crashed in the middle of the second line.
	cut := file.Bytes()[:file.Len()-40]

	loaded, err := destiny.Load(bytes.NewReader(cut))

	e, ok := errors.FromError(err)
	if !ok || e.Tag != destiny.TagLoadDecodeFailed || e.Metadata["line"] != 2 {
		t.Fatalf("Load returned %v", err)
	}
	if !e.HasRoute("Load.LoadDecodeFailed") {
		t.Errorf("the route of the error: %s", e.Route())
	}
	if got := loaded.Len(); got != 2 {
		t.Errorf("%d leaves of the first line were loaded, want 2", got)
	}
}

func TestLoad_AnEmptyFileIsAnEmptyTree(t *testing.T) {
	loaded, err := destiny.Load(strings.NewReader(""))
	if err != nil || loaded.Len() != 0 {
		t.Errorf("Load: %v, %d leaves", err, loaded.Len())
	}
	// A loaded tree grows like any other, from the function that loaded it.
	loaded.Grow("After")
	wantRoutes(t, loaded, "TestLoad_AnEmptyFileIsAnEmptyTree.After")
}

func TestToJson_KeepsBranchesForksAndTicks(t *testing.T) {
	tree := destiny.NewTree()
	scene().update(tree)
	tree.Tick()
	w := &World{fate: tree}
	w.step()

	tj := tree.ToJson()
	if got := tree.Len(); got != 4 {
		t.Errorf("ToJson took leaves away: %d left", got)
	}
	raw, err := json.Marshal(tj)
	if err != nil {
		t.Fatal(err)
	}
	var back destiny.TreeJson
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	rebuilt := destiny.FromJson(back)

	if !slices.Equal(rebuilt.Routes(), tree.Routes()) {
		t.Errorf("routes:\n  got  %q\n  want %q", rebuilt.Routes(), tree.Routes())
	}
	if rebuilt.String() != tree.String() {
		t.Errorf("the rebuilt tree:\n%s\nwant:\n%s", rebuilt, tree)
	}
	if got := rebuilt.During(1, 1).Len(); got != 2 {
		t.Errorf("%d leaves in tick 1, want 2", got)
	}
	if tj.Paths[0].Route != "World->Level1->Door3" {
		t.Errorf("the readable route of the first path: %q", tj.Paths[0].Route)
	}
}

func TestSlog_ALoggedTreeIsRebuilt(t *testing.T) {
	tree := destiny.NewTree()
	NewGame(tree, 12, true).Tick()
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))

	logger.Info("frame", "tree", tree)

	var entry struct {
		Tree destiny.TreeJson `json:"tree"`
	}
	if err := json.Unmarshal(log.Bytes(), &entry); err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	logged := destiny.FromJson(entry.Tree)
	wantRoutes(t, logged,
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth",
		"Game.Tick->Loot.roll.RareDrop",
	)

	// Replay: run the game again with what the log says and compare the trees.
	hp := int(logged.Find("LowHealth")[0].Metadata["hp"].(float64))
	replay := destiny.NewTree()
	NewGame(replay, hp, true).Tick()
	if !slices.Equal(replay.Routes(), logged.Routes()) {
		t.Errorf("the replay took other paths:\n%s\nlogged:\n%s", replay, logged)
	}
}

// A recording compresses well, and Dump and Load take any writer and reader.
func TestDump_ThroughGzip(t *testing.T) {
	tree := destiny.NewTree()
	var file bytes.Buffer
	zip := gzip.NewWriter(&file)
	g := NewGame(tree, 12, true)
	for second := range 3 {
		for range 60 {
			g.Tick()
		}
		if err := tree.Dump(zip); err != nil {
			t.Fatal(err)
		}
		if err := zip.Flush(); err != nil { // what was dumped is in the file, also when the game crashes later
			t.Fatal(err)
		}
		// Each second can be read from what the file holds so far.
		soFar, err := gzip.NewReader(bytes.NewReader(file.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if part, _ := destiny.Load(soFar); part.Len() != (second+1)*120 {
			t.Errorf("after %d dumps the file holds %d leaves", second+1, part.Len())
		}
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	unzip, err := gzip.NewReader(&file)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := destiny.Load(unzip)
	if err != nil || loaded.Len() != 360 || loaded.TagCounts()["LowHealth"] != 180 {
		t.Errorf("%v: %d leaves, %v", err, loaded.Len(), loaded.TagCounts())
	}
}
