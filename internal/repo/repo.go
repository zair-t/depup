package repo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type Source struct {
	Dir string

	cleanup func()
}

func (s *Source) Close() error {
	if s.cleanup != nil {
		s.cleanup()
	}
	return nil
}

func Resolve(ctx context.Context, location string) (*Source, error) {
	if isDir(location) {
		abs, err := filepath.Abs(location)
		if err != nil {
			return nil, err
		}
		return &Source{Dir: abs}, nil
	}
	return clone(ctx, location)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func clone(ctx context.Context, url string) (*Source, error) {
	tmp, err := os.MkdirTemp("", "depup-*")
	if err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, "git", "clone",
		"--depth", "1",
		"--single-branch",
		"--quiet",
		url, tmp,
	)
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")

	if err := cmd.Run(); err != nil {
		os.RemoveAll(tmp)
		return nil, fmt.Errorf("git clone %q: %w", url, err)
	}

	return &Source{
		Dir:     tmp,
		cleanup: func() { os.RemoveAll(tmp) },
	}, nil
}
