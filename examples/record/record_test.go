package record_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/destiny/examples/record"
	"github.com/rm4n0s/errors"
)

func TestARecordingWritesItsTreeToAFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "game.destiny")
	rec, err := record.Open(name)
	if err != nil {
		t.Fatal(err)
	}

	rec.Tree().Grow("First")
	rec.Flush()
	if got := rec.Tree().Len(); got != 0 {
		t.Errorf("the tree holds %d leaves after a flush", got)
	}
	rec.Tree().Grow("Second")
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }() // it was only read
	loaded, err := destiny.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Len(); got != 2 || !loaded.HasRoute("TestARecordingWritesItsTreeToAFile.Second") {
		t.Errorf("the file has %d leaves:\n%s", got, loaded)
	}
}

func TestARecordingThatCannotBeMade(t *testing.T) {
	rec, err := record.Open(filepath.Join(t.TempDir(), "no-such-directory", "game.destiny"))

	e, ok := errors.FromError(err)
	if rec != nil || !ok || !e.HasRoute("Open."+record.TagRecordOpenFailed) {
		t.Errorf("Open returned %v, %v", rec, err)
	}
}

func TestNoNameIsNoRecording(t *testing.T) {
	rec, err := record.Open("")
	if rec != nil || err != nil {
		t.Fatalf("Open returned %v, %v", rec, err)
	}
	// Everything works on the nil recording, and its tree is nil: a game that is not recorded grows nothing.
	if rec.Tree() != nil {
		t.Error("no recording has a tree")
	}
	rec.Tree().Grow("Nothing")
	rec.Flush()
	if err := rec.Close(); err != nil {
		t.Error(err)
	}
}
