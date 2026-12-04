// Command destiny reads a recording that Tree.Dump wrote and prints what is in it: the leaves with the ticks they grew in, or how
// often each route or each value of a metadata key grew.
//
//	destiny FILE [ROUTE]           every leaf, or those along a route: its tick, its route and its metadata
//	destiny -counts FILE [ROUTE]   how often each route grew, the most frequent first
//	destiny -by KEY FILE [ROUTE]   how often each value stands under a key of the metadata, the most frequent first
//
// Flags cut the recording first, as the filters of the package do (see usage). FILE may be packed with gzip.
//
// The tick of a leaf is where a replay goes to: see Take.ReadInput.
package main

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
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

const usage = `usage: destiny [flags] FILE [ROUTE]

Prints every leaf of a recording, or those along ROUTE: its tick, its route and its metadata.
FILE is what Tree.Dump wrote, plain or packed with gzip.

In place of the leaves:
  -counts            how often each route grew, the most frequent first
  -by KEY            how often each value stands under KEY in the metadata, the most frequent first

Of a part of the recording, cut in this order:
  -around ROUTE      the leaves that grew in the same ticks as ROUTE, and with
  -before N            up to N ticks before it
  -after N             up to N ticks after it
  ROUTE              the leaves along ROUTE
  -without ROUTE     not the leaves along ROUTE (may be given several times)
  -tag TAG           the leaves with TAG (several times: with one of them)
  -where KEY=VALUE   the leaves with VALUE under KEY in their metadata (several times: with all of them)
  -where KEY         the leaves with KEY in their metadata
  -during N-M        the leaves of the ticks N to M; -during N is one tick
  -first N           the first N leaves of what is left
  -last N            the last N leaves of what is left

VALUE is read as JSON when it is JSON (8, 0.5, true, null, "8"), and as a string otherwise (tiger).`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "destiny:", err)
		os.Exit(1)
	}
}

// list is a flag that may be given several times.
type list []string

func (l *list) String() string { return strings.Join(*l, ",") }

func (l *list) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// options are what the flags ask for.
type options struct {
	counts        bool
	by            string // the key to count by
	around        string // a route
	before, after int
	route         string
	without, tags list
	where         []condition
	during        *[2]int // the first and the last tick
	first, last   *int
}

// condition is a key of the metadata, and the value that it must have. Without a value the key alone is asked for.
type condition struct {
	key    string
	values []any
}

// parse reads the arguments. It returns the name of the file.
func parse(args []string) (*options, string, error) {
	o := &options{}
	var where list
	var during string
	var first, last int
	flags := flag.NewFlagSet("destiny", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&o.counts, "counts", false, "")
	flags.StringVar(&o.by, "by", "", "")
	flags.StringVar(&o.around, "around", "", "")
	flags.IntVar(&o.before, "before", 0, "")
	flags.IntVar(&o.after, "after", 0, "")
	flags.Var(&o.without, "without", "")
	flags.Var(&o.tags, "tag", "")
	flags.Var(&where, "where", "")
	flags.StringVar(&during, "during", "", "")
	flags.IntVar(&first, "first", 0, "")
	flags.IntVar(&last, "last", 0, "")
	if err := flags.Parse(args); err != nil {
		return nil, "", errors.NewErr(TagUsage, err).SetMetadata("usage", usage)
	}
	given := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { given[f.Name] = true })
	switch {
	case flags.NArg() < 1 || flags.NArg() > 2:
		return nil, "", errors.New(TagUsage, usage)
	case o.counts && given["by"]:
		return nil, "", errors.New(TagUsage, "-counts and -by print different things: give one of them")
	case (given["before"] || given["after"]) && o.around == "":
		return nil, "", errors.New(TagUsage, "-before and -after belong to -around ROUTE")
	}
	if flags.NArg() == 2 {
		o.route = flags.Arg(1)
	}
	if given["first"] {
		o.first = &first
	}
	if given["last"] {
		o.last = &last
	}
	for _, w := range where {
		key, value, has := strings.Cut(w, "=")
		if key == "" {
			return nil, "", errors.New(TagUsage, "-where needs KEY or KEY=VALUE", "where", w)
		}
		c := condition{key: key}
		if has {
			var v any
			if err := json.Unmarshal([]byte(value), &v); err != nil {
				v = value // not JSON: a string
			}
			c.values = []any{v}
		}
		o.where = append(o.where, c)
	}
	if given["during"] {
		from, to, two := strings.Cut(during, "-")
		if !two {
			to = from
		}
		n, errFrom := strconv.Atoi(from)
		m, errTo := strconv.Atoi(to)
		if errFrom != nil || errTo != nil {
			return nil, "", errors.New(TagUsage, "-during needs a tick, or two as N-M", "during", during)
		}
		o.during = &[2]int{n, m}
	}
	return o, flags.Arg(0), nil
}

// cut is the part of a recording that the flags ask for.
func (o *options) cut(tree *destiny.Tree) *destiny.Tree {
	if o.around != "" {
		tree = tree.Around(o.around, o.before, o.after)
	}
	if o.route != "" {
		tree = tree.Only(o.route)
	}
	for _, route := range o.without {
		tree = tree.Without(route)
	}
	if len(o.tags) > 0 {
		tree = tree.Tagged(o.tags...)
	}
	for _, c := range o.where {
		tree = tree.Where(c.key, c.values...)
	}
	if o.during != nil {
		tree = tree.During(o.during[0], o.during[1])
	}
	if o.first != nil {
		tree = tree.First(*o.first)
	}
	if o.last != nil {
		tree = tree.Last(*o.last)
	}
	return tree
}

// run prints what the arguments ask for.
func run(args []string, out io.Writer) error {
	o, name, err := parse(args)
	if errors.Is(err, flag.ErrHelp) { // -h was asked for: it is no mistake
		if _, err := fmt.Fprintln(out, usage); err != nil {
			return errors.NewErr(TagWriteFailed, err)
		}
		return nil
	}
	if err != nil {
		return err
	}
	tree, broken := read(name)
	if tree == nil {
		return broken
	}
	tree = o.cut(tree)
	lines := leaves(tree)
	switch {
	case o.counts:
		lines = counted(tree.Counts())
	case o.by != "":
		lines = counted(tree.CountsBy(o.by))
	}
	if _, err := io.WriteString(out, lines); err != nil {
		return errors.NewErr(TagWriteFailed, err)
	}
	return broken // a file with a broken line is printed as far as it could be read
}

// read is the tree of a file, which may be packed with gzip. A file with a broken line gives the tree of the other lines and the
// error of destiny.Load.
func read(name string) (*destiny.Tree, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, errors.NewErr(TagOpenFailed, err).SetMetadata("name", name)
	}
	defer func() { _ = f.Close() }() // it was only read
	file := &ending{r: f}
	in := bufio.NewReader(file)
	if magic, _ := in.Peek(2); len(magic) < 2 || magic[0] != 0x1f || magic[1] != 0x8b {
		return destiny.Load(in)
	}
	packed, err := gzip.NewReader(in)
	if err != nil {
		return nil, errors.NewErr(TagOpenFailed, err).SetMetadata("name", name)
	}
	return destiny.Load(unfinished{packed, file})
}

// ending reads a file and remembers its last four bytes.
type ending struct {
	r    io.Reader
	last [4]byte
}

func (e *ending) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if n >= len(e.last) {
		copy(e.last[:], p[n-len(e.last):n])
	} else {
		copy(e.last[:], e.last[n:])
		copy(e.last[len(e.last)-n:], p[:n])
	}
	return n, err
}

// flushed is what gzip writes at the end of a Flush.
var flushed = [4]byte{0x00, 0x00, 0xff, 0xff}

// unfinished reads a packed file that was flushed and never closed as if it had an end: the file of a game that was killed, or
// that still runs. Every line that was flushed is read. A file that is cut anywhere else stays an error, after what could be read.
type unfinished struct {
	r    io.Reader
	file *ending
}

func (u unfinished) Read(p []byte) (int, error) {
	n, err := u.r.Read(p)
	if err == io.ErrUnexpectedEOF && u.file.last == flushed {
		err = io.EOF
	}
	return n, err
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

// counted is a line for each thing that was counted, the most frequent first.
func counted(counts map[string]int) string {
	names := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b))
	})
	var out strings.Builder
	for _, name := range names {
		fmt.Fprintf(&out, "%8d  %s\n", counts[name], name)
	}
	return out.String()
}
