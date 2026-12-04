package destiny

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"

	"github.com/rm4n0s/errors"
)

// The tags of the errors of the tape.
const (
	// TagTapeEncodeFailed is the tag of the error of a start value or an input
	// that JSON cannot hold. Dump returns it once, and Take.ReadStart and
	// Take.ReadInput return it for that take or tick. Its metadata has the
	// tick under "tick".
	TagTapeEncodeFailed = "TapeEncodeFailed"
	// TagTapeDecodeFailed is the tag of the error of Take.ReadStart and
	// Take.ReadInput when the value on the tape does not fit what it is read
	// into. Its metadata has the tick under "tick".
	TagTapeDecodeFailed = "TapeDecodeFailed"
)

// tape is what a deterministic game needs to play a session again: how each
// take started, and the input of every tick.
type tape struct {
	starts []tapeStart // by tick
	runs   []tapeRun   // by tick; they do not overlap
	failed []tapeFail  // inputs that JSON could not hold, by tick
}

// tapeStart is the beginning of a take.
type tapeStart struct {
	tick  int
	value []byte // JSON; nil when the take has no start value
	err   error  // why the value could not be kept
}

// tapeRun is the same input in the ticks from tick to tick+more.
type tapeRun struct {
	tick, more int
	value      []byte // JSON
}

type tapeFail struct {
	tick int
	err  error
}

func (tp *tape) empty() bool {
	return len(tp.starts) == 0 && len(tp.runs) == 0 && len(tp.failed) == 0
}

// lastTick is the last tick that the tape says something about, or -1.
func (tp *tape) lastTick() int {
	last := -1
	if n := len(tp.starts); n > 0 {
		last = max(last, tp.starts[n-1].tick)
	}
	if n := len(tp.runs); n > 0 {
		last = max(last, tp.runs[n-1].tick+tp.runs[n-1].more)
	}
	return last
}

// setStart begins a take at a tick. A take that began in the same tick is
// replaced.
func (tp *tape) setStart(s tapeStart) {
	i := sort.Search(len(tp.starts), func(i int) bool { return tp.starts[i].tick >= s.tick })
	if i < len(tp.starts) && tp.starts[i].tick == s.tick {
		tp.starts[i] = s
		return
	}
	tp.starts = slices.Insert(tp.starts, i, s)
}

// runAt returns the index of the run that holds the input of a tick.
func runAt(runs []tapeRun, tick int) (int, bool) {
	i := sort.Search(len(runs), func(i int) bool { return runs[i].tick+runs[i].more >= tick })
	return i, i < len(runs) && runs[i].tick <= tick
}

// clearInput takes the input of one tick away.
func (tp *tape) clearInput(tick int) {
	i, ok := runAt(tp.runs, tick)
	if !ok {
		return
	}
	switch r := tp.runs[i]; {
	case r.more == 0:
		tp.runs = slices.Delete(tp.runs, i, i+1)
	case tick == r.tick:
		tp.runs[i].tick, tp.runs[i].more = r.tick+1, r.more-1
	case tick == r.tick+r.more:
		tp.runs[i].more--
	default: // in the middle: two runs
		tp.runs[i].more = tick - r.tick - 1
		tp.runs = slices.Insert(tp.runs, i+1, tapeRun{tick: tick + 1, more: r.tick + r.more - tick - 1, value: r.value})
	}
}

// setInput stores the input of the ticks from tick to tick+more. What those
// ticks had before is replaced. An input that is equal to that of the tick
// before makes its run longer.
func (tp *tape) setInput(tick, more int, value []byte) {
	if n := len(tp.runs); n > 0 && tick <= tp.runs[n-1].tick+tp.runs[n-1].more {
		for at := tick; at <= tick+more; at++ {
			tp.clearInput(at)
		}
	}
	tp.failed = slices.DeleteFunc(tp.failed, func(f tapeFail) bool { return f.tick >= tick && f.tick <= tick+more })
	if n := len(tp.runs); n > 0 {
		if last := &tp.runs[n-1]; last.tick+last.more+1 == tick && bytes.Equal(last.value, value) {
			last.more += more + 1
			return
		}
	}
	i := sort.Search(len(tp.runs), func(i int) bool { return tp.runs[i].tick > tick })
	tp.runs = slices.Insert(tp.runs, i, tapeRun{tick: tick, more: more, value: value})
}

// failInput notes that the input of a tick could not be kept.
func (tp *tape) failInput(tick int, err error) {
	tp.clearInput(tick)
	tp.failed = slices.DeleteFunc(tp.failed, func(f tapeFail) bool { return f.tick == tick })
	tp.failed = append(tp.failed, tapeFail{tick: tick, err: err})
}

// join puts a tape that was recorded later behind this one.
func (tp *tape) join(later tape) {
	for _, s := range later.starts {
		tp.setStart(s)
	}
	for _, r := range later.runs {
		tp.setInput(r.tick, r.more, r.value)
	}
	for _, f := range later.failed {
		tp.failInput(f.tick, f.err)
	}
}

// toJson returns the starts and the inputs in a form that can be marshaled.
func (tp *tape) toJson() ([]StartJson, []InputJson) {
	var starts []StartJson
	for _, s := range tp.starts {
		starts = append(starts, StartJson{Tick: s.tick, Value: s.value})
	}
	var inputs []InputJson
	for _, r := range tp.runs {
		inputs = append(inputs, InputJson{Tick: r.tick, Repeat: r.more, Value: r.value})
	}
	return starts, inputs
}

// failure is the error of the first value that could not be kept, or nil.
func (tp *tape) failure() error {
	for _, s := range tp.starts {
		if s.err != nil {
			return s.err
		}
	}
	if len(tp.failed) > 0 {
		return tp.failed[0].err
	}
	return nil
}

// Start begins a take at the current tick: a part of a session that starts
// from nothing, such as one level or one match. v is what the game needs to
// begin it again: the level, the players, the seed of its random numbers.
//
// A take covers the ticks until the next Start. Together with the inputs of
// its ticks (Input) it lets a deterministic game play the take again, up to any
// tick. Take.ReadStart reads the value back.
//
// v is turned into JSON at once. A value that JSON cannot hold is not kept:
// the take then has no start value, Dump returns an error with the tag
// TagTapeEncodeFailed, and Take.ReadStart returns the same error.
func (t *Tree) Start(v any) {
	if t == nil {
		return
	}
	b, err := json.Marshal(v) // outside the lock: a start value may be large

	c := t.core
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		b, err = nil, errors.NewErr(TagTapeEncodeFailed, err).SetMetadata("tick", c.tick)
	}
	c.tape.setStart(tapeStart{tick: c.tick, value: b, err: err})
}

// Input stores the input of the current tick: what the rules of the game are
// given in it. Call it once in every tick, before the rules run. Called again
// in the same tick, it replaces the first. A tick without a call has no input.
//
// v is turned into JSON at once, so a game may pass a slice that it uses again
// in the next tick. Equal inputs of ticks that follow each other are stored
// once. Take.ReadInput reads the value back.
//
// A value that JSON cannot hold (a function, a NaN) is not kept: Dump returns
// an error with the tag TagTapeEncodeFailed, and Take.ReadInput of that tick
// returns the same error.
func (t *Tree) Input(v any) {
	if t == nil {
		return
	}
	b, err := json.Marshal(v)

	c := t.core
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.tape.failInput(c.tick, errors.NewErr(TagTapeEncodeFailed, err).SetMetadata("tick", c.tick))
		return
	}
	c.tape.setInput(c.tick, 0, b)
}

// Take is a part of a session that started from nothing: a start value, and
// the inputs and the leaves of its ticks. It is a copy: what the tree records
// or forgets afterwards does not change it.
//
// Every method works on a nil *Take: the reads return false and Diverged
// returns nil.
type Take struct {
	// First is the tick in which the take began. Last is the last tick of it
	// that has an input: First-1 when it has none. The tree counts the ticks
	// of the whole session, so a game that counts its steps from 0 in every
	// take is at step tick-First.
	First, Last int

	end    int // the last tick that it covers: the one before the next take, or the last that holds a leaf or an input
	start  tapeStart
	runs   []tapeRun
	failed []tapeFail
	leaves []*Leaf
}

// Takes returns the takes that the tree holds, in the order they began. Inputs
// from before the first Start are a take without a start value.
func (t *Tree) Takes() []*Take {
	if t == nil {
		return nil
	}
	c := t.core
	c.mu.Lock()
	starts := slices.Clone(c.tape.starts)
	runs := slices.Clone(c.tape.runs)
	failed := slices.Clone(c.tape.failed)
	leaves := slices.Clone(c.leaves)
	end := c.tape.lastTick()
	c.mu.Unlock()
	for _, l := range leaves { // the last take covers the ticks up to the last one that holds something
		end = max(end, l.Tick)
	}

	// What comes before the first Start is a take of its own.
	first := -1
	if len(runs) > 0 {
		first = runs[0].tick
	}
	if len(failed) > 0 && (first < 0 || failed[0].tick < first) {
		first = failed[0].tick
	}
	if first >= 0 && (len(starts) == 0 || first < starts[0].tick) {
		starts = slices.Insert(starts, 0, tapeStart{tick: first})
	}
	if len(starts) == 0 {
		return nil
	}

	takes := make([]*Take, len(starts))
	for i, s := range starts {
		k := &Take{First: s.tick, Last: s.tick - 1, end: end, start: s}
		if i+1 < len(starts) {
			k.end = starts[i+1].tick - 1
		}
		takes[i] = k
	}
	// at returns the take that a tick belongs to.
	at := func(tick int) *Take {
		i := sort.Search(len(takes), func(i int) bool { return takes[i].First > tick })
		if i == 0 {
			return nil
		}
		return takes[i-1]
	}
	for _, r := range runs {
		// A run that goes on into the next take is cut there.
		for r.more >= 0 {
			k := at(r.tick)
			part := r
			if part.tick+part.more > k.end {
				part.more = k.end - part.tick
			}
			k.runs = append(k.runs, part)
			k.Last = part.tick + part.more
			r.tick, r.more = part.tick+part.more+1, r.more-part.more-1
		}
	}
	for _, f := range failed {
		if k := at(f.tick); k != nil {
			k.failed = append(k.failed, f)
		}
	}
	for _, l := range leaves {
		if k := at(l.Tick); k != nil {
			k.leaves = append(k.leaves, l)
		}
	}
	return takes
}

// TakeAt returns the take that a tick belongs to: the one that began last at
// or before it. Give it the tick of a leaf to find the take in which the leaf
// grew. It returns nil when no take had begun.
func (t *Tree) TakeAt(tick int) *Take {
	var found *Take
	for _, k := range t.Takes() {
		if k.First > tick {
			break
		}
		found = k
	}
	return found
}

// ReadStart fills into with the start value of the take, as json.Unmarshal
// does. It returns false when the take has none.
func (k *Take) ReadStart(into any) (bool, error) {
	if k == nil {
		return false, nil
	}
	if k.start.err != nil {
		return false, k.start.err
	}
	if k.start.value == nil {
		return false, nil
	}
	if err := json.Unmarshal(k.start.value, into); err != nil {
		return false, errors.NewErr(TagTapeDecodeFailed, err).SetMetadata("tick", k.First)
	}
	return true, nil
}

// ReadInput fills into with the input of a tick of the take, as json.Unmarshal
// does. It returns false when the tick has no input or is not a tick of the
// take.
//
// Read into a new variable for every tick: json.Unmarshal leaves alone what
// the JSON does not mention, so a variable that is used again may keep a part
// of the input of the tick before.
func (k *Take) ReadInput(tick int, into any) (bool, error) {
	if k == nil || tick < k.First || tick > k.end {
		return false, nil
	}
	for _, f := range k.failed {
		if f.tick == tick {
			return false, f.err
		}
	}
	i, ok := runAt(k.runs, tick)
	if !ok {
		return false, nil
	}
	if err := json.Unmarshal(k.runs[i].value, into); err != nil {
		return false, errors.NewErr(TagTapeDecodeFailed, err).SetMetadata("tick", tick)
	}
	return true, nil
}

// Divergence is the first tick in which a replay did something else than the
// recording.
type Divergence struct {
	// Tick is the tick of the recording. The replay is at tick Tick-First of
	// the take.
	Tick int
	// Missing are the routes that the recording has in that tick and the
	// replay does not, and Extra those that the replay has and the recording
	// does not, both sorted. A route that grew more often on one side is
	// there once for every time.
	Missing, Extra []string
}

// Diverged compares the take with the tree of a game that played it again, and
// returns the first tick in which they differ, or nil when they do not.
//
// The replay is a tree that started with the take: its tick 0 is the tick
// First of the recording. Tick by tick, the routes of the leaves that grew in
// the recording are compared with those of the replay, for the ticks that the
// replay has ended (Tree.Tick) and the take covers. Within a tick the order of
// the leaves does not count; how often a route grew does. Metadata is not
// compared.
//
// It is the check that a replay is the session that was recorded: a game whose
// rules are not deterministic, or have changed since, learns in which tick it
// left the recording.
func (k *Take) Diverged(replay *Tree) *Divergence {
	if k == nil || replay == nil {
		return nil
	}
	c := replay.core
	c.mu.Lock()
	again := slices.Clone(c.leaves)
	ticks := min(c.tick, k.end-k.First+1) // how many ticks are compared
	c.mu.Unlock()

	// The routes of each tick, counted: above zero the recording has more.
	type key struct {
		tick  int
		route string
	}
	count := make(map[key]int)
	for _, l := range k.leaves {
		if n := l.Tick - k.First; n < ticks {
			count[key{n, l.Route()}]++
		}
	}
	for _, l := range again {
		if l.Tick < ticks {
			count[key{l.Tick, l.Route()}]--
		}
	}
	first := -1
	for at, n := range count {
		if n != 0 && (first < 0 || at.tick < first) {
			first = at.tick
		}
	}
	if first < 0 {
		return nil
	}
	d := &Divergence{Tick: k.First + first}
	for at, n := range count {
		if at.tick != first {
			continue
		}
		for ; n > 0; n-- {
			d.Missing = append(d.Missing, at.route)
		}
		for ; n < 0; n++ {
			d.Extra = append(d.Extra, at.route)
		}
	}
	slices.Sort(d.Missing)
	slices.Sort(d.Extra)
	return d
}
