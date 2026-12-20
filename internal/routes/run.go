package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rm4n0s/destiny/internal/evidence"
	"github.com/rm4n0s/errors"
)

const usage = `usage: destiny routes [flags] [packages]  (default ./...)

Inventory event paths from tests and main, then run Go tests with Destiny evidence.
  -missing    hide checked routes, keeping totals
  -check      require checked routes, no unchecked routes and no gaps
  -json       write JSON to stdout instead of text
  -limit N    maximum function visits per entry point (default 10000)
`

// Run executes the routes subcommand from dir. Test output goes to stderr.
func Run(ctx context.Context, dir string, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("routes", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var usageErr error
	fs.Usage = func() { _, usageErr = fmt.Fprint(stderr, usage) }
	missingOnly := fs.Bool("missing", false, "")
	check := fs.Bool("check", false, "")
	asJSON := fs.Bool("json", false, "")
	limit := fs.Int("limit", 10000, "")
	if err := fs.Parse(args); err != nil {
		if usageErr != nil {
			return errors.NewErr("RoutesHelpFailed", usageErr)
		}
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return errors.NewErr("RoutesUsage", err)
	}
	if *limit <= 0 {
		return errors.New("RoutesLimit", "-limit must be positive")
	}
	patterns := fs.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	for _, p := range patterns {
		if strings.HasPrefix(p, "-") {
			return errors.New("RoutesPattern", "flags must precede package patterns")
		}
	}
	g, err := load(ctx, dir, patterns, stderr)
	if err != nil {
		return err
	}
	in := g.inventory(*limit)
	events, err := runTests(ctx, dir, patterns, stderr)
	if err != nil {
		return err
	}
	r := in.compare(dir, events)
	if *missingOnly {
		r.Routes = slices.DeleteFunc(r.Routes, func(row Route) bool { return row.Status == checked })
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		err = enc.Encode(r)
	} else {
		_, err = io.WriteString(stdout, r.text())
	}
	if err != nil {
		return errors.NewErr("RoutesWriteFailed", err)
	}
	if *check && !r.Complete() {
		return errors.New("RoutesIncomplete", "event route coverage is incomplete")
	}
	return nil
}

func runTests(ctx context.Context, dir string, patterns []string, stderr io.Writer) (events []evidence.Event, err error) {
	tmp, err := os.MkdirTemp("", "destiny-routes-")
	if err != nil {
		return nil, errors.NewErr("RoutesTempFailed", err)
	}
	defer func() {
		if e := os.RemoveAll(tmp); e != nil && err == nil {
			err = errors.NewErr("RoutesCleanupFailed", e)
		}
	}()
	cmd := exec.CommandContext(ctx, "go", append([]string{"test", buildTag, "-count=1"}, patterns...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, stderr, stderr
	cmd.Env = append(cmd.Environ(), evidence.Directory+"="+tmp)
	if err := cmd.Run(); err != nil {
		return nil, errors.NewErr("RoutesTestsFailed", err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return nil, errors.NewErr("RoutesReadFailed", err)
	}
	for _, entry := range entries {
		b, err := os.ReadFile(filepath.Join(tmp, entry.Name()))
		if err != nil {
			return nil, errors.NewErr("RoutesEvidenceFailed", err)
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		for dec.More() {
			var event evidence.Event
			if err := dec.Decode(&event); err != nil {
				return nil, errors.NewErr("RoutesEvidenceInvalid", err)
			}
			events = append(events, event)
		}
	}
	return events, nil
}
