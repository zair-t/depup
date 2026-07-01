package gomod

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParse(t *testing.T) {
	const src = `module github.com/example/service

go 1.22

require (
	github.com/spf13/cobra v1.7.0
	golang.org/x/mod v0.17.0
)

require github.com/stretchr/testify v1.8.4 // indirect
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if m.Path != "github.com/example/service" {
		t.Errorf("module path = %q", m.Path)
	}
	if m.GoVersion != "1.22" {
		t.Errorf("go version = %q", m.GoVersion)
	}
	if len(m.Deps) != 3 {
		t.Fatalf("deps = %d, want 3", len(m.Deps))
	}

	byPath := map[string]Dependency{}
	for _, d := range m.Deps {
		byPath[d.Path] = d
	}
	if d := byPath["github.com/spf13/cobra"]; d.Version != "v1.7.0" || d.Indirect {
		t.Errorf("cobra = %+v", d)
	}
	if d := byPath["github.com/stretchr/testify"]; !d.Indirect {
		t.Errorf("testify should be indirect: %+v", d)
	}
}

func TestParseMissingFile(t *testing.T) {
	if _, err := Parse(t.TempDir()); err == nil {
		t.Fatal("expected error for missing go.mod")
	}
}
