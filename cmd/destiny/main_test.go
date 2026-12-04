package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/errors"
)

type door struct{ fate *destiny.Tree }

func (d *door) step(open bool) {
	fate := d.fate.Here()
	defer d.fate.Tick()
	if open {
		d.open(fate)
		return
	}
	fate.Grow("Shut")
}

func (d *door) open(fate *destiny.Tree) { fate.Grow("Opened", "by", "key", "after", 2) }

// recording writes a small session to a file: two dumps, as a game writes them.
func recording(t *testing.T, more string) string {
	t.Helper()
	d := &door{fate: destiny.NewTree()}
	var file bytes.Buffer
	for _, open := range []bool{false, false, true} {
		d.step(open)
	}
	if err := d.fate.Dump(&file); err != nil {
		t.Fatal(err)
	}
	d.step(false)
	if err := d.fate.Dump(&file); err != nil {
		t.Fatal(err)
	}
	file.WriteString(more)
	name := filepath.Join(t.TempDir(), "session.destiny")
	if err := os.WriteFile(name, file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestWhatTheCommandPrints(t *testing.T) {
	name := recording(t, "")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{name}, "       0  door.step.Shut\n       1  door.step.Shut\n       2  door.step->door.open.Opened after=2 by=key\n       3  door.step.Shut\n"},
		{[]string{name, "door.open"}, "       2  door.step->door.open.Opened after=2 by=key\n"},
		{[]string{"-counts", name}, "       3  door.step.Shut\n       1  door.step->door.open.Opened\n"},
		{[]string{"-counts", name, "Opened"}, "       1  door.step->door.open.Opened\n"},
		{[]string{name, "Nothing"}, ""},
	} {
		var out bytes.Buffer
		if err := run(c.args, &out); err != nil || out.String() != c.want {
			t.Errorf("%v: %v\n%s\nwant:\n%s", c.args[:len(c.args)-1], err, out.String(), c.want)
		}
	}
}

func TestWhatTheCommandRefuses(t *testing.T) {
	broken := recording(t, "{not a line of a dump\n")
	for _, c := range []struct {
		args  []string
		route string
		out   int // lines that it prints all the same
	}{
		{nil, "run." + TagUsage, 0},
		{[]string{"a", "b", "c"}, "run." + TagUsage, 0},
		{[]string{"-nothing", "a"}, "run." + TagUsage, 0},
		{[]string{filepath.Join(t.TempDir(), "none")}, "run->read." + TagOpenFailed, 0},
		{[]string{broken}, destiny.TagLoadDecodeFailed, 4}, // what could be read is printed
	} {
		var out bytes.Buffer
		err := run(c.args, &out)
		if e, ok := errors.FromError(err); !ok || !e.HasRoute(c.route) {
			t.Errorf("%v: got %v, want %s", c.args, err, c.route)
		}
		if got := bytes.Count(out.Bytes(), []byte("\n")); got != c.out {
			t.Errorf("%v printed %d lines, want %d", c.args, got, c.out)
		}
	}
}

// full is a writer that takes nothing.
type full struct{}

func (full) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestTheCommandSaysWhenItCannotWrite(t *testing.T) {
	err := run([]string{recording(t, "")}, full{})
	if e, ok := errors.FromError(err); !ok || !e.HasRoute("run."+TagWriteFailed) {
		t.Errorf("got %v", err)
	}
}
