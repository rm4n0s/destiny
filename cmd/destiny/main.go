// Command destiny reads a recording that Tree.Dump wrote and prints what is in it: the leaves with the ticks they grew in, or how
// often each route grew.
//
//	destiny FILE [ROUTE]           every leaf, or those along a route: its tick, its route and its metadata
//	destiny -counts FILE [ROUTE]   how often each route grew, the most frequent first
//
// The tick of a leaf is where a replay goes to: see Take.ReadInput.
package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/errors"
)

// The tags of the errors of the command.
const (
	TagUsage       = "Usage"
	TagOpenFailed  = "OpenFailed"
	TagWriteFailed = "WriteFailed"
)

const usage = "usage: destiny [-counts] FILE [ROUTE]"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "destiny:", err)
		os.Exit(1)
	}
}

// run prints what the arguments ask for.
func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("destiny", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	counts := flags.Bool("counts", false, "print how often each route grew")
	if err := flags.Parse(args); err != nil {
		return errors.NewErr(TagUsage, err).SetMetadata("usage", usage)
	}
	if flags.NArg() < 1 || flags.NArg() > 2 {
		return errors.New(TagUsage, usage)
	}
	tree, broken := read(flags.Arg(0))
	if tree == nil {
		return broken
	}
	if flags.NArg() == 2 {
		tree = tree.Only(flags.Arg(1))
	}
	lines := leaves(tree)
	if *counts {
		lines = counted(tree)
	}
	if _, err := io.WriteString(out, lines); err != nil {
		return errors.NewErr(TagWriteFailed, err)
	}
	return broken // a file with a broken line is printed as far as it could be read
}

// read is the tree of a file. A file with a broken line gives the tree of the other lines and the error of destiny.Load.
func read(name string) (*destiny.Tree, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, errors.NewErr(TagOpenFailed, err).SetMetadata("name", name)
	}
	defer func() { _ = f.Close() }() // it was only read
	return destiny.Load(f)
}

// leaves is a line for each leaf, in the order they grew.
func leaves(tree *destiny.Tree) string {
	var out strings.Builder
	for _, l := range tree.Leaves() {
		fmt.Fprintf(&out, "%8d  %s", l.Tick, l.Route())
		for _, key := range slices.Sorted(maps.Keys(l.Metadata)) {
			fmt.Fprintf(&out, " %s=%v", key, l.Metadata[key])
		}
		out.WriteByte('\n')
	}
	return out.String()
}

// counted is a line for each route, the one that grew most often first.
func counted(tree *destiny.Tree) string {
	counts := tree.Counts()
	routes := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b))
	})
	var out strings.Builder
	for _, r := range routes {
		fmt.Fprintf(&out, "%8d  %s\n", counts[r], r)
	}
	return out.String()
}
