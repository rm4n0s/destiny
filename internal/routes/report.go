package routes

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rm4n0s/destiny/internal/evidence"
)

const (
	checked = "checked"
	ran     = "ran"
	missing = "not run"
)

// Route is one unique recorded path at a grow site. Main paths also retain
// their entry chain, even when Here or NewTree shortens the recorded path.
type Route struct {
	location
	Origin       string `json:"origin"`
	Entry        string `json:"entry,omitempty"`
	Route        string `json:"route"`
	Status       string `json:"status"`
	ObservedMain bool   `json:"observed_main,omitempty"`
}

type Gap struct {
	location
	Reason string `json:"reason"`
}

type Counts struct {
	Checked int `json:"checked"`
	Ran     int `json:"ran"`
	NotRun  int `json:"not_run"`
}

// TagDomain lists every statically determined tag and which tags were
// checked at the grow site. It does not claim that every caller path was run.
type TagDomain struct {
	location
	Tags    []string `json:"tags"`
	Checked []string `json:"checked"`
}
type Report struct {
	Routes     []Route     `json:"routes"`
	Gaps       []Gap       `json:"gaps"`
	TagDomains []TagDomain `json:"tag_domains,omitempty"`
	Tests      Counts      `json:"tests"`
	Main       Counts      `json:"main"`
}

func (r Report) Complete() bool {
	return r.Tests.Checked > 0 && len(r.Gaps) == 0 && r.Tests.Ran+r.Tests.NotRun+r.Main.Ran+r.Main.NotRun == 0
}

type outcome struct {
	location
	route string
}

// Observed main leaves use the same site and whole path as test evidence.
// Keep static rows, even if a particular recorded main run did not reach them.
func (in *inventory) addMainEvidence(dir string, events []evidence.Event) {
	known := map[outcome]bool{}
	in.mainObserved = map[outcome]bool{}
	for row := range in.rows {
		if row.Origin == "main" {
			known[outcome{row.location, row.Route}] = true
		}
	}
	for _, event := range events {
		if event.Checked {
			continue
		}
		site := relative(dir, event.File, event.Line)
		key := outcome{site, event.Route}
		in.mainObserved[key] = true
		if !known[key] {
			in.rows[Route{location: site, Origin: "main", Entry: "observed main", Route: event.Route}] = true
			known[key] = true
		}
	}
}

func (in *inventory) compare(dir string, events []evidence.Event) Report {
	status := map[outcome]string{}
	observed := map[location]bool{}
	checkedTags := map[location]map[string]bool{}
	for _, event := range events {
		site := relative(dir, event.File, event.Line)
		key := outcome{site, event.Route}
		if event.Checked {
			status[key] = checked
			if checkedTags[site] == nil {
				checkedTags[site] = map[string]bool{}
			}
			tag := event.Route[strings.LastIndex(event.Route, ".")+1:]
			checkedTags[site][tag] = true
		} else if status[key] == "" {
			status[key] = ran
		}
		in.rows[Route{location: site, Origin: "test", Route: event.Route}] = true
		observed[site] = true
	}
	r := Report{Routes: []Route{}, Gaps: []Gap{}}
	for row := range in.rows {
		key := outcome{row.location, row.Route}
		row.Status = status[key]
		if row.Origin == "test" {
			row.Entry = strings.Join(slices.Sorted(maps.Keys(in.possible[key])), ", ")
		}
		counts := &r.Tests
		if row.Origin == "main" {
			row.ObservedMain = in.mainObserved[key]
			counts = &r.Main
		}
		switch row.Status {
		case checked:
			counts.Checked++
		case ran:
			counts.Ran++
		default:
			row.Status = missing
			counts.NotRun++
		}
		r.Routes = append(r.Routes, row)
	}
	for gap := range in.gaps {
		if observed[gap.location] && strings.HasPrefix(gap.Reason, "no test reaches ") {
			continue
		}
		r.Gaps = append(r.Gaps, gap)
	}
	for site, tags := range in.domains {
		domain := TagDomain{location: site, Tags: tags, Checked: []string{}}
		for _, tag := range tags {
			if checkedTags[site][tag] {
				domain.Checked = append(domain.Checked, tag)
			} else {
				r.Gaps = append(r.Gaps, Gap{site, "finite event tag has no checked route: " + tag})
			}
		}
		r.TagDomains = append(r.TagDomains, domain)
		r.Gaps = append(r.Gaps, Gap{site, "finite event tags known; caller-to-tag paths require runtime evidence"})
	}
	slices.SortFunc(r.TagDomains, func(a, b TagDomain) int { return compareSite(a.location, b.location) })

	slices.SortFunc(r.Routes, func(a, b Route) int {
		return cmp.Or(cmp.Compare(b.Origin, a.Origin), cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Route, b.Route), compareSite(a.location, b.location))
	})
	slices.SortFunc(r.Gaps, func(a, b Gap) int {
		return cmp.Or(compareSite(a.location, b.location), cmp.Compare(a.Reason, b.Reason))
	})
	return r
}

func compareSite(a, b location) int {
	return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
}

func (r Report) text() string {
	var b strings.Builder
	var origin string
	for _, row := range r.Routes {
		if row.Origin != origin {
			origin = row.Origin
			fmt.Fprintln(&b, "from", origin)
		}
		fmt.Fprintf(&b, "  %-8s %s  %s:%d", row.Status, row.Route, row.File, row.Line)
		if row.Entry != "" {
			if row.Origin == "main" {
				fmt.Fprintf(&b, "  via %s", row.Entry)
			} else {
				fmt.Fprintf(&b, "  possible in %s", row.Entry)
			}
		}
		if row.ObservedMain {
			fmt.Fprint(&b, " (observed)")
		}
		b.WriteByte('\n')
	}
	for _, domain := range r.TagDomains {
		fmt.Fprintf(&b, "tags  %s:%d  %d/%d checked\n", domain.File, domain.Line, len(domain.Checked), len(domain.Tags))
	}
	for _, gap := range r.Gaps {
		fmt.Fprintf(&b, "gap  %s:%d  %s\n", gap.File, gap.Line, gap.Reason)
	}
	for i, n := range []Counts{r.Tests, r.Main} {
		fmt.Fprintf(&b, "%s: %d checked, %d ran without a check, %d not run\n", []string{"tests", "main"}[i], n.Checked, n.Ran, n.NotRun)
	}
	fmt.Fprintf(&b, "%d inventory gaps\n", len(r.Gaps))
	return b.String()
}
