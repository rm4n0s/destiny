package destiny

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
)

// The tags of the errors of this package.
const (
	// TagDumpEncodeFailed is the tag of the error of Dump when the leaves
	// could not be turned into JSON.
	TagDumpEncodeFailed = "DumpEncodeFailed"
	// TagDumpWriteFailed is the tag of the error of Dump when the writer
	// failed. Its OriginalErr is the error of the writer.
	TagDumpWriteFailed = "DumpWriteFailed"
	// TagLoadDecodeFailed is the tag of the error of Load when the reader
	// failed or what it read is not a dump. Its metadata has the number of
	// the line under "line".
	TagLoadDecodeFailed = "LoadDecodeFailed"
)

// PathJson is one path of a tree: the steps that several leaves share.
type PathJson struct {
	// Route is the steps as text, for whoever reads the log. FromJson and
	// Load ignore it and use StackFrames.
	Route       string       `json:",omitempty"`
	StackFrames []StackFrame // from the root of the tree to the leaf
}

// LeafJson is a Leaf in a form that can be marshaled.
type LeafJson struct {
	Tag      string
	Path     int            // an index into TreeJson.Paths
	Tick     int            `json:",omitempty"`
	Metadata map[string]any `json:",omitempty"`
}

// TreeJson is a Tree in a form that can be marshaled: the different paths, and
// the leaves in the order they grew.
type TreeJson struct {
	Paths  []PathJson
	Leaves []LeafJson
}

// ToJson returns the leaves that the tree holds in a form that can be
// marshaled. The tree keeps them.
func (t *Tree) ToJson() *TreeJson {
	return toJson(t.Leaves())
}

func toJson(leaves []*Leaf) *TreeJson {
	tj := &TreeJson{Paths: []PathJson{}, Leaves: make([]LeafJson, len(leaves))}
	index := make(map[*path]int)
	for i, l := range leaves {
		at, ok := index[l.path]
		if !ok {
			at = len(tj.Paths)
			index[l.path] = at
			pj := PathJson{StackFrames: l.StackFrames()}
			pj.Route = joinSteps(pj.StackFrames)
			tj.Paths = append(tj.Paths, pj)
		}
		tj.Leaves[i] = LeafJson{Tag: l.Tag, Path: at, Tick: l.Tick, Metadata: maps.Clone(l.Metadata)}
	}
	return tj
}

// FromJson rebuilds a tree, for example one that was logged by a running game,
// so that a test can compare it with the tree of its own run. The root of the
// leaves grown on it afterwards is the function that called FromJson.
//
// Numbers in the metadata of a tree that went through JSON are float64.
func FromJson(tj TreeJson) *Tree {
	var buf [stackBuf]uintptr
	t := newTree(callers(&buf, 1))
	t.core.add(tj, make(map[string]*path))
	return t
}

// add puts the leaves of tj on the tree. loaded holds the paths that were made
// by earlier calls, so that the same path of two dumps is stored once. The tree
// is not shared yet.
func (c *core) add(tj TreeJson, loaded map[string]*path) {
	paths := make([]*path, len(tj.Paths))
	for i, pj := range tj.Paths {
		var sb strings.Builder
		for _, f := range pj.StackFrames {
			fmt.Fprintf(&sb, "%s\x00%s\x00%s\x00", f.PackageName, f.StructName, f.FuncName)
		}
		key := sb.String()
		p := loaded[key]
		if p == nil {
			p = &path{kind: kindLoaded, steps: slices.Clone(pj.StackFrames)}
			loaded[key] = p
		}
		paths[i] = p
	}
	for _, lj := range tj.Leaves {
		l := &Leaf{Tag: lj.Tag, Tick: lj.Tick, Metadata: maps.Clone(lj.Metadata)}
		if lj.Path >= 0 && lj.Path < len(paths) {
			l.path = paths[lj.Path]
		}
		c.leaves = append(c.leaves, l)
		c.tick = max(c.tick, lj.Tick)
	}
}

// LogValue implements slog.LogValuer. The keys match the fields of TreeJson, so
// a logged tree can be unmarshaled into TreeJson and rebuilt with FromJson.
func (t *Tree) LogValue() slog.Value {
	tj := t.ToJson()
	return slog.GroupValue(slog.Any("Paths", tj.Paths), slog.Any("Leaves", tj.Leaves))
}

// Dump writes the leaves that the tree holds to w and then forgets them, so
// that a tree that records a long session does not grow without end. Call it
// from time to time: every tick, every few seconds, or when Len passes a limit.
//
// Each call writes one line of JSON, a TreeJson, that can be read on its own:
// the output can be cut into files between two calls. A tree without leaves
// writes nothing. Load reads the lines back.
//
// When writing fails, Dump returns an error with the tag TagDumpWriteFailed and
// the tree keeps its leaves. A metadata value that JSON cannot hold (a channel,
// a function, a NaN) is written as its text.
//
// Dump may be called from another goroutine than the one that grows the tree.
// Growing does not wait for the writer.
func (t *Tree) Dump(w io.Writer) error {
	if t == nil {
		return nil
	}
	c := t.core
	c.dumpMu.Lock()
	defer c.dumpMu.Unlock()

	c.mu.Lock()
	leaves := c.leaves
	c.leaves, c.spare = c.spare[:0], nil
	c.mu.Unlock()
	if len(leaves) == 0 {
		c.mu.Lock()
		c.spare = leaves[:0]
		c.mu.Unlock()
		return nil
	}
	// keep gives the leaves back to the tree, in front of what grew meanwhile.
	keep := func() {
		c.mu.Lock()
		c.leaves = append(leaves, c.leaves...)
		c.mu.Unlock()
	}

	tj := toJson(leaves)
	line, err := json.Marshal(tj)
	if err != nil {
		// Some metadata does not fit in JSON: write those values as text.
		for i := range tj.Leaves {
			for k, v := range tj.Leaves[i].Metadata {
				if _, err := json.Marshal(v); err != nil {
					tj.Leaves[i].Metadata[k] = fmt.Sprint(v)
				}
			}
		}
		line, err = json.Marshal(tj)
	}
	if err != nil {
		keep()
		return errors.NewErr(TagDumpEncodeFailed, err).SetMetadata("leaves", len(leaves))
	}
	if _, err := w.Write(append(line, '\n')); err != nil {
		keep()
		return errors.NewErr(TagDumpWriteFailed, err).SetMetadata("leaves", len(leaves))
	}

	// The slice is free again for the leaves to come.
	clear(leaves)
	c.mu.Lock()
	c.spare = leaves[:0]
	c.mu.Unlock()
	return nil
}

// Load reads what Dump wrote, any number of lines, into one tree. The root of
// the leaves grown on it afterwards is the function that called Load.
//
// When the reader fails or a line is not a dump (the last line of a game that
// crashed while writing, for example), Load returns the tree of the lines
// before it together with an error with the tag TagLoadDecodeFailed.
//
// Numbers in the metadata of a loaded tree are float64.
func Load(r io.Reader) (*Tree, error) {
	var buf [stackBuf]uintptr
	t := newTree(callers(&buf, 1))
	loaded := make(map[string]*path)
	dec := json.NewDecoder(r)
	for line := 1; ; line++ {
		var tj TreeJson
		err := dec.Decode(&tj)
		if err == io.EOF {
			return t, nil
		}
		if err != nil {
			return t, errors.NewErr(TagLoadDecodeFailed, err).SetMetadata("line", line)
		}
		t.core.add(tj, loaded)
	}
}
