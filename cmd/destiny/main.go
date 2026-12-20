// Command destiny checks Go event routes with "destiny routes [packages]"
// or reads a recording that Tree.Dump wrote and prints what is in it: the leaves with the ticks they grew in, or how
// often each route or each value of a metadata key grew.
//
//	destiny FILE... [ROUTE]           every leaf, or those along a route: its tick, its route and its metadata
//	destiny -counts FILE... [ROUTE]   how often each route grew, the most frequent first
//	destiny -tags FILE... [ROUTE]     how often each tag grew
//	destiny -by KEY FILE... [ROUTE]   how often each value stands under a key of the metadata
//	destiny -from ROUTE -to ROUTE -same KEY FILE...   what came of each leaf of a route
//	destiny -never TAG,TAG FILE...    which of these never grew
//
// With several files, the recordings of several games, the counts are of all of them together. Flags cut each recording
// first, as the filters of the package do (see usage). A file may be packed with gzip.
//
// The tick of a leaf is where a replay goes to: see Take.ReadInput.
package main

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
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
	"github.com/rm4n0s/destiny/internal/routes"
	"github.com/rm4n0s/errors"
)

// The tags of the errors of the command.
const (
	TagUsage       = "Usage"
	TagOpenFailed  = "OpenFailed"
	TagWriteFailed = "WriteFailed"
)

const usage = `usage: destiny [flags] FILE... [ROUTE]
       destiny routes [flags] [packages]  check event route coverage (see routes -h)

Prints every leaf of a recording, or those along ROUTE: its tick, its route and its metadata.
A FILE is what Tree.Dump wrote, plain or packed with gzip. With several files, the recordings of
several games, each is read by itself and the counts are of all of them together. The last
argument is a ROUTE when no file has that name.

In place of the leaves:
  -counts            how often each route grew, the most frequent first
  -tags              how often each tag grew, along whatever route
  -by KEY            how often each value stands under KEY in the metadata
  -from ROUTE        what came of each leaf along ROUTE: the next leaf along one of
  -to ROUTE            these routes (several times; without one: the tag of whatever came next)
  -same KEY            with the same value under KEY, such as the same thief
                     and how many ticks later it came. It does not cross the start of a take.
  -never NAME,NAME   which of these tags or routes never grew (may be given several times)

Of a part of each recording, cut in this order:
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

VALUE is read as JSON when it is JSON (8, 0.5, true, null, "8"), and as a string otherwise (tiger).
A recording that was cut has no takes any more: -from then looks on into the next game.`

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
	counts, tagCounts bool
	by                string // the key to count by
	from, same        string // what came of the leaves of a route, for the same value of a key
	to                list
	never             list   // the tags or routes to look for
	around            string // a route
	before, after     int
	route             string
	without, tags     list
	where             []condition
	during            *[2]int // the first and the last tick
	first, last       *int
}

// condition is a key of the metadata, and the value that it must have. Without a value the key alone is asked for.
type condition struct {
	key    string
	values []any
}

// parse reads the arguments. It returns the names of the files.
func parse(args []string) (*options, []string, error) {
	o := &options{}
	var where list
	var during string
	var first, last int
	flags := flag.NewFlagSet("destiny", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&o.counts, "counts", false, "")
	flags.BoolVar(&o.tagCounts, "tags", false, "")
	flags.StringVar(&o.by, "by", "", "")
	flags.StringVar(&o.from, "from", "", "")
	flags.Var(&o.to, "to", "")
	flags.StringVar(&o.same, "same", "", "")
	var never list
	flags.Var(&never, "never", "")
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
		return nil, nil, errors.NewErr(TagUsage, err).SetMetadata("usage", usage)
	}
	for _, names := range never {
		for name := range strings.SplitSeq(names, ",") {
			if name != "" {
				o.never = append(o.never, name)
			}
		}
	}
	given := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { given[f.Name] = true })
	asked := 0
	for _, name := range []string{"counts", "tags", "by", "from", "never"} {
		if given[name] && (name != "counts" || o.counts) && (name != "tags" || o.tagCounts) {
			asked++
		}
	}
	switch {
	case flags.NArg() < 1:
		return nil, nil, errors.New(TagUsage, usage)
	case asked > 1:
		return nil, nil, errors.New(TagUsage, "-counts, -tags, -by, -from and -never print different things: give one of them")
	case (given["before"] || given["after"]) && o.around == "":
		return nil, nil, errors.New(TagUsage, "-before and -after belong to -around ROUTE")
	case (given["to"] || given["same"]) && !given["from"]:
		return nil, nil, errors.New(TagUsage, "-to and -same belong to -from ROUTE")
	case given["from"] && o.from == "":
		return nil, nil, errors.New(TagUsage, "-from needs a route")
	case given["never"] && len(o.never) == 0:
		return nil, nil, errors.New(TagUsage, "-never needs a tag or a route")
	}
	// The last argument is a route when no file has that name.
	files := flags.Args()
	if n := len(files); n > 1 {
		if _, err := os.Stat(files[n-1]); err != nil {
			o.route, files = files[n-1], files[:n-1]
		}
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
			return nil, nil, errors.New(TagUsage, "-where needs KEY or KEY=VALUE", "where", w)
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
			return nil, nil, errors.New(TagUsage, "-during needs a tick, or two as N-M", "during", during)
		}
		o.during = &[2]int{n, m}
	}
	return o, files, nil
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
	if len(args) > 0 && args[0] == "routes" {
		dir, err := os.Getwd()
		if err != nil {
			return errors.NewErr("RoutesWorkingDirectory", err)
		}
		return routes.Run(context.Background(), dir, args[1:], out, os.Stderr)
	}
	o, files, err := parse(args)
	if errors.Is(err, flag.ErrHelp) { // -h was asked for: it is no mistake
		if _, err := fmt.Fprintln(out, usage); err != nil {
			return errors.NewErr(TagWriteFailed, err)
		}
		return nil
	}
	if err != nil {
		return err
	}
	var (
		lines   strings.Builder
		broken  error                // of the first file with a broken line
		counts  = map[string]int{}   // of all the files together
		waits   = map[string][]int{} // the ticks until each answer of -from
		happens = map[string]bool{}  // the names of -never that grew in a file
	)
	for _, name := range files {
		tree, err := read(name)
		if tree == nil {
			return err
		}
		if broken == nil {
			broken = err // a file with a broken line is read as far as it goes
		}
		tree = o.cut(tree)
		var part map[string]int
		switch {
		case o.counts:
			part = tree.Counts()
		case o.tagCounts:
			part = tree.TagCounts()
		case o.by != "":
			part = tree.CountsBy(o.by)
		case o.from != "":
			for _, s := range tree.Sequels(o.from, o.same, o.to...) {
				counts[s.To]++
				if s.Next != nil {
					waits[s.To] = append(waits[s.To], s.Ticks())
				}
			}
		case len(o.never) > 0:
			never := tree.Never(o.never...)
			for _, n := range o.never {
				happens[n] = happens[n] || !slices.Contains(never, n)
			}
		default:
			if len(files) > 1 {
				fmt.Fprintf(&lines, "== %s\n", name)
			}
			lines.WriteString(leaves(tree))
		}
		for k, n := range part {
			counts[k] += n
		}
	}
	switch {
	case o.from != "":
		lines.WriteString(followed(counts, waits))
	case len(o.never) > 0:
		for _, n := range o.never {
			if !happens[n] {
				lines.WriteString(n + "\n")
			}
		}
	default:
		lines.WriteString(counted(counts)) // nothing, when the leaves were asked for
	}
	if _, err := io.WriteString(out, lines.String()); err != nil {
		return errors.NewErr(TagWriteFailed, err)
	}
	return broken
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

// followed is a line for each answer of -from, the most frequent first, with the ticks that passed until it came.
func followed(counts map[string]int, waits map[string][]int) string {
	names := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b))
	})
	var out strings.Builder
	for _, name := range names {
		w := waits[name]
		if len(w) == 0 {
			fmt.Fprintf(&out, "%8d  (nothing)\n", counts[name])
			continue
		}
		slices.Sort(w)
		fmt.Fprintf(&out, "%8d  %s  after %d to %d ticks, median %d\n", counts[name], name, w[0], w[len(w)-1], w[len(w)/2])
	}
	return out.String()
}
