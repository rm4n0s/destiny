package main

import (
	"bytes"
	"compress/gzip"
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
	const (
		shut0  = "       0  door.step.Shut\n"
		shut1  = "       1  door.step.Shut\n"
		opened = "       2  door.step->door.open.Opened after=2 by=key\n"
		shut3  = "       3  door.step.Shut\n"
	)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{name}, shut0 + shut1 + opened + shut3},
		{[]string{name, "door.open"}, opened},
		{[]string{"-counts", name}, "       3  door.step.Shut\n       1  door.step->door.open.Opened\n"},
		{[]string{"-counts", name, "Opened"}, "       1  door.step->door.open.Opened\n"},
		{[]string{name, "Nothing"}, ""},

		{[]string{"-where", "by=key", name}, opened},
		{[]string{"-where", "after=2", name}, opened}, // a number
		{[]string{"-where", `after="2"`, name}, ""},   // and not the string
		{[]string{"-where", "by", name}, opened},      // the key alone
		{[]string{"-where", "by=key", "-where", "after=3", name}, ""},
		{[]string{"-where", "by=a=b", name}, ""}, // the value is all that follows the first =
		{[]string{"-tag", "Opened", name}, opened},
		{[]string{"-tag", "Opened", "-tag", "Shut", "-first", "2", name}, shut0 + shut1},
		{[]string{"-without", "Shut", name}, opened},
		{[]string{"-without", "Shut", "-without", "door.open", name}, ""},
		{[]string{"-during", "1-2", name}, shut1 + opened},
		{[]string{"-during", "3", name}, shut3},
		{[]string{"-around", "Opened", name}, opened},
		{[]string{"-around", "Opened", "-before", "1", name}, shut1 + opened},
		{[]string{"-around", "Opened", "-after", "1", name, "Shut"}, shut3}, // the route cuts what -around left
		{[]string{"-first", "1", name}, shut0},
		{[]string{"-first", "0", name}, ""},
		{[]string{"-last", "2", name}, opened + shut3},
		{[]string{"-last", "1", name, "Shut"}, shut3},
		{[]string{"-first", "3", "-last", "1", name}, opened},

		{[]string{"-by", "by", name}, "       1  key\n"},
		{[]string{"-by", "after", name}, "       1  2\n"},
		{[]string{"-by", "nothing", name}, ""},
		{[]string{"-counts", "-during", "0-1", name}, "       2  door.step.Shut\n"},

		{[]string{"-tags", name}, "       3  Shut\n       1  Opened\n"},
		{[]string{"-tags", "-last", "2", name}, "       1  Opened\n       1  Shut\n"},

		// What came of each leaf of a route.
		{[]string{"-from", "Opened", "-to", "Shut", name}, "       1  Shut  after 1 to 1 ticks, median 1\n"},
		{[]string{"-from", "Shut", "-to", "door.open", name}, "       2  door.open  after 1 to 2 ticks, median 2\n       1  (nothing)\n"},
		{[]string{"-from", "Shut", "-to", "Opened", "-to", "Shut", name}, "       1  (nothing)\n       1  Opened  after 1 to 1 ticks, median 1\n       1  Shut  after 1 to 1 ticks, median 1\n"},
		{[]string{"-from", "Shut", name}, "       1  (nothing)\n       1  Opened  after 1 to 1 ticks, median 1\n       1  Shut  after 1 to 1 ticks, median 1\n"},
		{[]string{"-from", "Opened", "-same", "by", name}, "       1  (nothing)\n"}, // no other leaf has that key
		{[]string{"-from", "Opened", "-same", "seat", name}, ""},                    // and none has this one
		{[]string{"-from", "Shut", "-to", "Opened", "-first", "2", name}, "       2  (nothing)\n"},

		// What never grew.
		{[]string{"-never", "Opened,Vanished", "-never", "Shut", "-never", "door.shut,", name}, "Vanished\ndoor.shut\n"},
		{[]string{"-never", "Opened", name}, ""},
		{[]string{"-never", "Opened,Shut", "-tag", "Shut", name}, "Opened\n"},

		// Several recordings: each is read by itself, and the counts are of all of them.
		{[]string{name, name}, "== " + name + "\n" + shut0 + shut1 + opened + shut3 + "== " + name + "\n" + shut0 + shut1 + opened + shut3},
		{[]string{name, name, "door.open"}, "== " + name + "\n" + opened + "== " + name + "\n" + opened},
		{[]string{"-counts", name, name}, "       6  door.step.Shut\n       2  door.step->door.open.Opened\n"},
		{[]string{"-tags", name, name, "Shut"}, "       6  Shut\n"},
		{[]string{"-by", "by", name, name, name}, "       3  key\n"},
		{[]string{"-from", "Shut", "-to", "Opened", name, name}, "       4  Opened  after 1 to 2 ticks, median 2\n       2  (nothing)\n"},
		{[]string{"-never", "Opened,Vanished", name, name}, "Vanished\n"},
	} {
		var out bytes.Buffer
		if err := run(c.args, &out); err != nil || out.String() != c.want {
			t.Errorf("%v: %v\n%s\nwant:\n%s", c.args, err, out.String(), c.want)
		}
	}
}

// packed writes a recording through gzip, flushed after each dump as a game does. An unfinished one has no end: the game was killed.
func packed(t *testing.T, finished bool, cut int) string {
	t.Helper()
	plain, err := os.ReadFile(recording(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	zip := gzip.NewWriter(&file)
	for _, line := range bytes.SplitAfter(plain, []byte("\n")) {
		if _, err := zip.Write(line); err != nil {
			t.Fatal(err)
		}
		if err := zip.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	if finished {
		if err := zip.Close(); err != nil {
			t.Fatal(err)
		}
	}
	name := filepath.Join(t.TempDir(), "session.destiny.gz")
	if err := os.WriteFile(name, file.Bytes()[:file.Len()-cut], 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestTheCommandReadsAPackedRecording(t *testing.T) {
	var want bytes.Buffer
	if err := run([]string{recording(t, "")}, &want); err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{"finished": packed(t, true, 0), "of a game that was killed": packed(t, false, 0)} {
		var out bytes.Buffer
		if err := run([]string{file}, &out); err != nil || out.String() != want.String() {
			t.Errorf("%s: %v\n%s", name, err, out.String())
		}
	}
	// One that is cut anywhere else says so, and prints what could be read.
	var out bytes.Buffer
	err := run([]string{packed(t, false, 30)}, &out)
	if e, ok := errors.FromError(err); !ok || !e.HasRoute(destiny.TagLoadDecodeFailed) || bytes.Count(out.Bytes(), []byte("\n")) != 3 {
		t.Errorf("a packed file that is cut: %v\n%s", err, out.String())
	}
}

func TestTheCommandHelps(t *testing.T) {
	for _, arg := range []string{"-h", "-help", "--help"} {
		var out bytes.Buffer
		if err := run([]string{arg}, &out); err != nil || out.String() != usage+"\n" {
			t.Errorf("%s: %v\n%s", arg, err, out.String())
		}
	}
	if e, ok := errors.FromError(run([]string{"-h"}, full{})); !ok || !e.HasRoute("run."+TagWriteFailed) {
		t.Errorf("got %v", e)
	}
}

func TestWhatTheCommandRefuses(t *testing.T) {
	broken := recording(t, "{not a line of a dump\n")
	whole := recording(t, "")
	notPacked := filepath.Join(t.TempDir(), "odd")
	if err := os.WriteFile(notPacked, []byte{0x1f, 0x8b, 'x', 'y'}, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args  []string
		route string
		out   int // lines that it prints all the same
	}{
		{nil, "parse." + TagUsage, 0},
		{[]string{"a", "b", "c"}, "read." + TagOpenFailed, 0},          // files that are not there
		{[]string{broken, "none", "Shut"}, "read." + TagOpenFailed, 0}, // only the last may be a route
		{[]string{"-counts", "-tags", "a"}, "parse." + TagUsage, 0},
		{[]string{"-tags", "-never", "x", "a"}, "parse." + TagUsage, 0},
		{[]string{"-by", "x", "-from", "y", "a"}, "parse." + TagUsage, 0},
		{[]string{"-to", "x", "a"}, "parse." + TagUsage, 0},
		{[]string{"-same", "x", "a"}, "parse." + TagUsage, 0},
		{[]string{"-from", "", "a"}, "parse." + TagUsage, 0},
		{[]string{"-never", ",", "a"}, "parse." + TagUsage, 0},
		{[]string{"-nothing", "a"}, "parse." + TagUsage, 0},
		{[]string{"-counts", "-by", "x", "a"}, "parse." + TagUsage, 0},
		{[]string{"-before", "3", "a"}, "parse." + TagUsage, 0},
		{[]string{"-after", "3", "a"}, "parse." + TagUsage, 0},
		{[]string{"-where", "=3", "a"}, "parse." + TagUsage, 0},
		{[]string{"-during", "soon", "a"}, "parse." + TagUsage, 0},
		{[]string{"-during", "1-", "a"}, "parse." + TagUsage, 0},
		{[]string{"-first", "many", "a"}, "parse." + TagUsage, 0},
		{[]string{filepath.Join(t.TempDir(), "none")}, "read." + TagOpenFailed, 0},
		{[]string{notPacked}, "read." + TagOpenFailed, 0},
		{[]string{broken}, destiny.TagLoadDecodeFailed, 4},                 // what could be read is printed
		{[]string{"-tags", broken, whole}, destiny.TagLoadDecodeFailed, 2}, // and the files after it are read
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
