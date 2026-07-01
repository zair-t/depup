package checker

import (
	"context"
	"sort"
	"sync"

	"golang.org/x/mod/semver"

	"github.com/zair-t/depup/internal/gomod"
)

type Latester interface {
	Latest(ctx context.Context, modPath string) (string, error)
}

type Update struct {
	Path     string `json:"path"`
	Current  string `json:"current"`
	Latest   string `json:"latest"`
	Indirect bool   `json:"indirect"`
}

type Warning struct {
	Path string `json:"path"`
	Err  string `json:"error"`
}

type Report struct {
	Module    string    `json:"module"`
	GoVersion string    `json:"goVersion"`
	Checked   int       `json:"checked"`
	Updates   []Update  `json:"updates"`
	Warnings  []Warning `json:"warnings,omitempty"`
}

type Options struct {
	IncludeIndirect bool
	Concurrency int
}

func Check(ctx context.Context, l Latester, m *gomod.Module, opts Options) (*Report, error) {
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 8
	}

	report := &Report{Module: m.Path, GoVersion: m.GoVersion}

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, concurrency)
	)

	for _, d := range m.Deps {
		if d.Indirect && !opts.IncludeIndirect {
			continue
		}
		if !semver.IsValid(d.Version) {
			continue
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(d gomod.Dependency) {
			defer wg.Done()
			defer func() { <-sem }()

			latest, err := l.Latest(ctx, d.Path)

			mu.Lock()
			defer mu.Unlock()
			report.Checked++

			if err != nil {
				report.Warnings = append(report.Warnings, Warning{Path: d.Path, Err: err.Error()})
				return
			}
			if !semver.IsValid(latest) {
				return
			}
			if semver.Compare(latest, d.Version) <= 0 {
				return
			}
			if semver.Prerelease(latest) != "" && semver.Prerelease(d.Version) == "" {
				return
			}

			report.Updates = append(report.Updates, Update{
				Path:     d.Path,
				Current:  d.Version,
				Latest:   latest,
				Indirect: d.Indirect,
			})
		}(d)
	}
	wg.Wait()

	sort.Slice(report.Updates, func(i, j int) bool {
		if report.Updates[i].Indirect != report.Updates[j].Indirect {
			return !report.Updates[i].Indirect
		}
		return report.Updates[i].Path < report.Updates[j].Path
	})
	sort.Slice(report.Warnings, func(i, j int) bool {
		return report.Warnings[i].Path < report.Warnings[j].Path
	})

	return report, nil
}
