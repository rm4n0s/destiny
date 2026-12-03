// Package record writes the destiny tree of a game to a file while the game runs, so that the game keeps only a moment of its
// tree in memory and the file can be read later (destiny.Load) to see, or to play again, what happened.
package record

import (
	"log/slog"
	"os"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/errors"
)

// The tags of the errors of a recording.
const (
	TagRecordOpenFailed  = "RecordOpenFailed"
	TagRecordCloseFailed = "RecordCloseFailed"
)

// Recording is a tree that is written to a file. A nil *Recording is valid: it has no tree (Tree returns nil, so the game grows
// nothing) and Flush and Close do nothing.
type Recording struct {
	fate *destiny.Tree
	file *os.File
}

// Open starts a recording in a file. Without a name there is no recording: the result is nil.
func Open(name string) (*Recording, error) {
	if name == "" {
		return nil, nil
	}
	file, err := os.Create(name)
	if err != nil {
		return nil, errors.NewErr(TagRecordOpenFailed, err).SetMetadata("file", name)
	}
	return &Recording{fate: destiny.NewTree(), file: file}, nil
}

// Tree is the tree of the recording, or nil.
func (r *Recording) Tree() *destiny.Tree {
	if r == nil {
		return nil
	}
	return r.fate
}

// Flush writes the leaves of the tree to the file and takes them out of the memory. A game calls it every second or so. When the
// file cannot be written, the tree keeps its leaves for the next call, and the failure is logged.
func (r *Recording) Flush() {
	if r == nil {
		return
	}
	if err := r.fate.Dump(r.file); err != nil {
		slog.Error("the tree was not written; it is kept for the next time", "err", err)
	}
}

// Close writes what is left and closes the file.
func (r *Recording) Close() error {
	if r == nil {
		return nil
	}
	r.Flush()
	if err := r.file.Close(); err != nil {
		return errors.NewErr(TagRecordCloseFailed, err).SetMetadata("file", r.file.Name())
	}
	return nil
}
