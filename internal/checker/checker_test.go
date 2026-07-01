package checker

import (
	"context"
	"errors"
	"testing"

	"github.com/zair-t/depup/internal/gomod"
)

type fakeLatester map[string]string

func (f fakeLatester) Latest(_ context.Context, modPath string) (string, error) {
	if v, ok := f[modPath]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func TestCheck(t *testing.T) {
	mod := &gomod.Module{
		Path:      "github.com/example/service",
		GoVersion: "1.22",
		Deps: []gomod.Dependency{
			{Path: "a.com/up", Version: "v1.0.0"},
			{Path: "a.com/current", Version: "v2.1.0"},
			{Path: "a.com/prerelease", Version: "v1.0.0"},
			{Path: "a.com/indirect", Version: "v1.0.0", Indirect: true},
			{Path: "a.com/replaced", Version: ""},
			{Path: "a.com/unknown", Version: "v1.0.0"},
		},
	}

	latest := fakeLatester{
		"a.com/up":         "v1.2.0",
		"a.com/current":    "v2.1.0",
		"a.com/prerelease": "v1.1.0-rc1",
		"a.com/indirect":   "v1.5.0",
	}

	rep, err := Check(context.Background(), latest, mod, Options{})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}

	if len(rep.Updates) != 1 {
		t.Fatalf("updates = %d, want 1: %+v", len(rep.Updates), rep.Updates)
	}
	u := rep.Updates[0]
	if u.Path != "a.com/up" || u.Current != "v1.0.0" || u.Latest != "v1.2.0" {
		t.Errorf("unexpected update: %+v", u)
	}

	if rep.Checked != 4 {
		t.Errorf("checked = %d, want 4", rep.Checked)
	}
	if len(rep.Warnings) != 1 || rep.Warnings[0].Path != "a.com/unknown" {
		t.Errorf("warnings = %+v, want one for a.com/unknown", rep.Warnings)
	}
}

func TestCheckIncludeIndirect(t *testing.T) {
	mod := &gomod.Module{
		Deps: []gomod.Dependency{
			{Path: "a.com/indirect", Version: "v1.0.0", Indirect: true},
		},
	}
	rep, err := Check(context.Background(), fakeLatester{"a.com/indirect": "v1.5.0"}, mod, Options{IncludeIndirect: true})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(rep.Updates) != 1 || !rep.Updates[0].Indirect {
		t.Fatalf("expected one indirect update, got %+v", rep.Updates)
	}
}

func TestCheckSortsDirectBeforeIndirect(t *testing.T) {
	mod := &gomod.Module{
		Deps: []gomod.Dependency{
			{Path: "z.com/direct", Version: "v1.0.0"},
			{Path: "a.com/indirect", Version: "v1.0.0", Indirect: true},
		},
	}
	rep, err := Check(context.Background(), fakeLatester{
		"z.com/direct":   "v1.1.0",
		"a.com/indirect": "v1.1.0",
	}, mod, Options{IncludeIndirect: true})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(rep.Updates) != 2 {
		t.Fatalf("updates = %d, want 2", len(rep.Updates))
	}
	if rep.Updates[0].Path != "z.com/direct" || rep.Updates[1].Path != "a.com/indirect" {
		t.Errorf("direct dependency should sort first: %+v", rep.Updates)
	}
}
