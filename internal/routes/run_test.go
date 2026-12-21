package routes

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

func expectError(t *testing.T, err error, tag string) {
	t.Helper()
	if tag == "" && err == nil {
		return
	}
	e, ok := errors.FromError(err)
	if !ok || tag == "" || !e.HasRoute("."+tag) {
		t.Fatalf("want %q, got %v", tag, err)
	}
}

// These tests run real go test processes. They exercise the graph, build tag,
// evidence and CLI together, including the distinction between two callers.
func TestRun(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, args, tag string
		want, absent    []string
	}{
		{"gaps", "-check ./testdata/game", "RoutesIncomplete", []string{
			"checked  Round.Step.Won", "not run  Round.Step.Lost", "ran      play->release.Released",
			"checked  release.Released", "possible in TestPlay", "via main->play->release", "no test reaches unused.Unused",
			"tests: 2 checked, 1 ran without a check, 1 not run", "main: 1 checked, 1 ran without a check, 1 not run",
		}, nil},
		{"covered", "-check ./testdata/covered", "", []string{"checked  Open->door.Opened", "main: 2 checked", "0 inventory gaps"}, nil},
		{"missing", "-missing -json ./testdata/game", "", []string{"Round.Step.Lost", "play->release.Released"}, []string{"Round.Step.Won"}},
		{"dynamic", "-check ./testdata/dynamic", "RoutesIncomplete", []string{
			"dynamic Grow tag", "dynamic Branch name", "recursive path through Visit", "checked  Gate.Stopped",
			"checked  Visit.Arrived", "checked  Work->Work.func1.Finished",
		}, nil},
		{"open main", "-check ./testdata/openmain", "RoutesIncomplete", []string{"interface call can hide event paths from main", "multiple Grow sites on one line", "checked  component.action.Painted"}, nil},
		{"finite", "-check ./testdata/finite", "RoutesIncomplete", []string{"2/3 checked", "finite event tag has no checked route: Closed", "dynamic Grow tag"}, nil},
		{"unrelated main", "-check ./testdata/covered ./testdata/nodestiny", "", []string{"main: 2 checked", "0 inventory gaps"}, []string{"nodestiny"}},
		{"returned", "-check ./testdata/returned", "", []string{"checked  factory.func1.Completed", "0 inventory gaps"}, nil},
		{"correlated", "-check ./testdata/correlated", "RoutesIncomplete", []string{"2/2 checked", "2/3 correlated source calls checked", "finite event caller has no checked route: Opened"}, nil},
		{"registry", "-check ./testdata/registry", "", []string{"checked  completed.Completed", "checked  factory.func1.Closed", "0 inventory gaps"}, nil},
		{"correlated covered", "-check ./testdata/correlatedcovered", "", []string{"3/3 correlated source calls checked", "0 inventory gaps"}, nil},
		{"unresolved named function", "-check ./testdata/unresolved", "RoutesIncomplete", []string{"indirect call can hide event paths from main"}, nil},
		{"bounded", "-limit 1 -check ./testdata/covered", "RoutesIncomplete", []string{"search limit reached"}, nil},
		{"failed tests", "./testdata/broken", "RoutesTestsFailed", nil, []string{"checked", "Example"}},
		{"bad limit", "-limit 0", "RoutesLimit", nil, nil},
		{"unknown flag", "-oops", "RoutesUsage", nil, nil},
		{"flag after package", ". -oops", "RoutesPattern", nil, nil},
		{"missing package", "./testdata/absent", "RoutesListFailed", nil, nil},
		{"no dependency", "../evidence", "RoutesNoDestiny", nil, nil},
		{"help", "-h", "", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			err := Run(t.Context(), dir, strings.Fields(tc.args), &out, &diagnostics)
			t.Log(diagnostics.String())
			expectError(t, err, tc.tag)
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("want %q in %s", want, out.String())
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(out.String(), absent) {
					t.Errorf("unexpected %q in %s", absent, out.String())
				}
			}
			switch tc.name {
			case "missing":
				var report Report
				if err := json.Unmarshal(out.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				if len(report.Routes) != 4 || report.Tests != (Counts{2, 1, 1}) || report.Main != (Counts{1, 1, 1}) || report.Routes[0].File == "" {
					t.Fatalf("bad report: %+v", report)
				}
			case "failed tests":
				if !strings.Contains(diagnostics.String(), "deliberate failure") {
					t.Fatal("lost diagnostics")
				}
			case "help":
				if !strings.Contains(diagnostics.String(), "destiny routes") {
					t.Fatal("no help")
				}
			}
		})
	}
}

func TestMainEvidence(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	evidenceDir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), "go", "run", buildTag, "./testdata/openmain")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "DESTINY_ROUTES_DIR="+evidenceDir)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	var out, diagnostics bytes.Buffer
	if err := Run(t.Context(), dir, []string{"-json", "-main-evidence", evidenceDir, "./testdata/openmain"}, &out, &diagnostics); err != nil {
		t.Fatal(err)
	}
	var report Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Main.NotRun != 1 {
		t.Fatalf("main evidence missing: %s", out.String())
	}
	for _, row := range report.Routes {
		if row.Origin == "main" && row.Route == "dispatch->component.action.Painted" && row.ObservedMain && row.Status == missing {
			return
		}
	}
	t.Fatalf("no observed main route: %s", out.String())
}
