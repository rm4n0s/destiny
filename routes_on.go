//go:build destiny_routes

package destiny

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/rm4n0s/destiny/internal/evidence"
)

// The command gives each run its own directory. Each test process writes its
// own stream so parallel packages can never interleave JSON records.
var proof = struct {
	sync.Mutex
	dir  string
	out  *json.Encoder
	seen map[observation]bool
}{dir: os.Getenv(evidence.Directory), seen: make(map[observation]bool)}

type observation struct {
	pc, callerPC uintptr
	path, tag    string
	checked      bool
}

func routeGrew(l *Leaf) {
	if proof.dir != "" {
		observe(l, false)
	}
}

func routesSelected(t *Tree, query string) {
	if proof.dir == "" {
		return
	}
	for _, l := range t.Leaves() {
		routeAsked(l, query)
	}
}

// A match inside Without, Around or a game function isn't a test asking for
// this route. Follow just the supported public queries out to their caller.
func routeAsked(l *Leaf, query string) {
	if proof.dir == "" || l.path == nil || l.path.kind != kindLeaf || query != l.Route() {
		return
	}
	var buf [stackBuf]uintptr
	frames := runtime.CallersFrames(callers(&buf, 1))
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.File, "_test.go") {
			observe(l, true)
			return
		}
		fn, ok := strings.CutPrefix(f.Function, "github.com/rm4n0s/destiny.")
		if !more || !ok {
			return
		}
		switch fn {
		case "(*Leaf).HasRoute", "(*Tree).HasRoute", "(*Tree).Find", "(*Tree).Only", "routesSelected":
		default:
			return
		}
	}
}

// Cache by the grow instruction and route, without retaining paths or leaves.
func observe(l *Leaf, checked bool) {
	p := l.path
	p.resolve()
	frames := runtime.CallersFrames(p.pcs)
	frame, more := frames.Next()
	var caller runtime.Frame
	if more {
		caller, _ = frames.Next()
	}
	key := observation{p.pcs[0], caller.PC, p.route, l.Tag, checked}
	proof.Lock()
	defer proof.Unlock()
	if proof.seen[key] {
		return
	}
	proof.seen[key] = true
	if proof.out == nil {
		file, err := os.CreateTemp(proof.dir, "events-")
		if err != nil {
			panic(err)
		}
		proof.out = json.NewEncoder(file)
	}
	if err := proof.out.Encode(evidence.Event{File: frame.File, Line: frame.Line, Route: l.Route(), Checked: checked, Test: testing.Testing(), CallerFile: caller.File, CallerLine: caller.Line}); err != nil {
		panic(err)
	}
}
