package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/zair-t/depup/internal/checker"
	"github.com/zair-t/depup/internal/gomod"
	"github.com/zair-t/depup/internal/proxy"
	"github.com/zair-t/depup/internal/repo"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "depup: "+err.Error())
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	var (
		asJSON      bool
		indirect    bool
		proxyURL    string
		timeout     time.Duration
		concurrency int
	)

	fs := flag.NewFlagSet("depup", flag.ContinueOnError)
	fs.BoolVar(&asJSON, "json", false, "output the report as JSON")
	fs.BoolVar(&indirect, "indirect", false, "also check indirect (// indirect) dependencies")
	fs.StringVar(&proxyURL, "proxy", "", "module proxy base URL (default: $GOPROXY, else "+proxy.DefaultBaseURL+")")
	fs.DurationVar(&timeout, "timeout", 60*time.Second, "overall timeout for cloning and all lookups")
	fs.IntVar(&concurrency, "concurrency", 8, "maximum concurrent proxy lookups")
	fs.Usage = func() {
		out := fs.Output()
		fmt.Fprintln(out, "depup lists the dependencies of a Go repository that can be updated.")
		fmt.Fprintln(out, "\nUsage:")
		fmt.Fprintln(out, "  depup [flags] <git-url-or-local-path>")
		fmt.Fprintln(out, "\nFlags:")
		fs.PrintDefaults()
		fmt.Fprintln(out, "\nExamples:")
		fmt.Fprintln(out, "  depup https://github.com/spf13/cobra")
		fmt.Fprintln(out, "  depup --json --indirect ./my-service")
	}

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("expected exactly one repository argument, got %d", fs.NArg())
	}
	location := fs.Arg(0)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	src, err := repo.Resolve(ctx, location)
	if err != nil {
		return err
	}
	defer src.Close()

	mod, err := gomod.Parse(src.Dir)
	if err != nil {
		return fmt.Errorf("%w (expected a go.mod at the repository root)", err)
	}

	client := proxy.New(resolveProxy(proxyURL), nil)
	report, err := checker.Check(ctx, client, mod, checker.Options{
		IncludeIndirect: indirect,
		Concurrency:     concurrency,
	})
	if err != nil {
		return err
	}

	if asJSON {
		return writeJSON(stdout, report)
	}
	writeText(stdout, report)
	return nil
}

func resolveProxy(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	for _, entry := range strings.FieldsFunc(os.Getenv("GOPROXY"), func(r rune) bool {
		return r == ',' || r == '|'
	}) {
		entry = strings.TrimSpace(entry)
		if entry == "" || entry == "direct" || entry == "off" {
			continue
		}
		return entry
	}
	return proxy.DefaultBaseURL
}

func writeJSON(w io.Writer, r *checker.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func writeText(w io.Writer, r *checker.Report) {
	fmt.Fprintf(w, "Module:     %s\n", orNA(r.Module))
	fmt.Fprintf(w, "Go version: %s\n", orNA(r.GoVersion))
	fmt.Fprintf(w, "Checked:    %d dependencies\n\n", r.Checked)

	if len(r.Updates) == 0 {
		fmt.Fprintln(w, "All checked dependencies are up to date.")
	} else {
		fmt.Fprintf(w, "%d update(s) available:\n\n", len(r.Updates))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "DEPENDENCY\tCURRENT\tLATEST\tTYPE")
		for _, u := range r.Updates {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", u.Path, u.Current, u.Latest, kind(u.Indirect))
		}
		tw.Flush()
	}

	if len(r.Warnings) > 0 {
		fmt.Fprintf(w, "\n%d dependency(ies) could not be checked:\n", len(r.Warnings))
		for _, warn := range r.Warnings {
			fmt.Fprintf(w, "  - %s: %s\n", warn.Path, warn.Err)
		}
	}
}

func kind(indirect bool) string {
	if indirect {
		return "indirect"
	}
	return "direct"
}

func orNA(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}
