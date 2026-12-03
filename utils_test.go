package destiny

import (
	"testing"
)

func TestFrameFromFunction(t *testing.T) {
	for fn, want := range map[string]StackFrame{
		"github.com/myapp/ai.(*Enemy).decide":                {PackageName: "ai", StructName: "Enemy", FuncName: "decide"},
		"github.com/myapp/ai.Enemy.decide":                   {PackageName: "ai", FuncName: "Enemy.decide"},
		"github.com/myapp/ai.Decide":                         {PackageName: "ai", FuncName: "Decide"},
		"main.main":                                          {PackageName: "main", FuncName: "main"},
		"main.(*Game).Tick.func1":                            {PackageName: "main", StructName: "Game", FuncName: "Tick.func1"},
		"main.Run.func2.1":                                   {PackageName: "main", FuncName: "Run.func2.1"},
		"github.com/myapp/ai.Map[...]":                       {PackageName: "ai", FuncName: "Map"},
		"github.com/myapp/ai.(*List[go.shape.int]).Push":     {PackageName: "ai", StructName: "List", FuncName: "Push"},
		"github.com/a/b.Pick[go.shape.struct { X a/b.T }]":   {PackageName: "b", FuncName: "Pick"},
		"gopkg.in/yaml%2ev3.Unmarshal":                       {PackageName: "yaml%2ev3", FuncName: "Unmarshal"},
		"github.com/myapp/ai.(*Tree[go.shape.[]uint8]).Walk": {PackageName: "ai", StructName: "Tree", FuncName: "Walk"},
		"nodots": {FuncName: "nodots"},
		"github.com/myapp/ai.(*Enemy).decide.deferwrap1":       {PackageName: "ai", StructName: "Enemy", FuncName: "decide.deferwrap1"},
		"github.com/myapp/ai.init.0":                           {PackageName: "ai", FuncName: "init.0"},
		"github.com/myapp/ai.(*Enemy[go.shape.int]).run.func1": {PackageName: "ai", StructName: "Enemy", FuncName: "run.func1"},
	} {
		if got := frameFromFunction(fn); got != want {
			t.Errorf("frameFromFunction(%q) = %+v, want %+v", fn, got, want)
		}
	}
}

func TestMatchRoute(t *testing.T) {
	const route = "Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth"
	for part, want := range map[string]bool{
		route:                     true,
		"Game":                    true,
		"Tick":                    true,
		"EnemyAI.decide":          true,
		"->EnemyAI.flee.":         true,
		"EnemyAI":                 true, // found at its second place too
		"decide->EnemyAI":         true,
		"Enemy":                   false,
		"AI.decide":               false,
		"flee.LowHealthy":         false,
		"Tick->EnemyAI.flee":      false,
		route + "->More":          false,
		"":                        false,
		"->":                      true,
		"Game.Tick->EnemyAI.deci": false,
	} {
		if got := matchRoute(route, part); got != want {
			t.Errorf("matchRoute(%q) = %v, want %v", part, got, want)
		}
	}
	// A name that appears first as part of another name is still found later.
	if !matchRoute("Tickle->Tick.Done", "Tick.Done") || !matchRoute("ReTick->Tick.Done", "Tick") {
		t.Error("a later whole name was not found after an earlier part of a name")
	}
	if matchRoute("", "x") || matchRoute("x", "xx") {
		t.Error("a part longer than the route matched")
	}
}

func TestJoinTag(t *testing.T) {
	for _, c := range []struct{ route, tag, want string }{
		{"A->B", "Tag", "A->B.Tag"},
		{"", "Tag", "Tag"},
		{"A->B", "", "A->B"},
		{"", "", ""},
	} {
		if got := joinTag(c.route, c.tag); got != c.want {
			t.Errorf("joinTag(%q, %q) = %q, want %q", c.route, c.tag, got, c.want)
		}
	}
}

func TestLeafWithoutPath(t *testing.T) {
	// A leaf of a dump whose path index is out of range has only its tag.
	tree := FromJson(TreeJson{Leaves: []LeafJson{{Tag: "Lost", Path: 7}}})
	if got := tree.Routes(); len(got) != 1 || got[0] != "Lost" {
		t.Errorf("Routes() = %q", got)
	}
	if got := tree.String(); got != "[Lost]" {
		t.Errorf("String() = %q", got)
	}
	if got := tree.ToJson(); len(got.Paths) != 1 || len(got.Paths[0].StackFrames) != 0 {
		t.Errorf("ToJson() = %+v", got)
	}
}
