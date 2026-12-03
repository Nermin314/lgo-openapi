// Command lgo-openapi generates an OpenAPI 3.1 document for a Laravel Go
// application from its routes and source, with no annotations.
//
//	lgo-openapi generate [flags]   write the document
//	lgo-openapi check [flags]      fail if the written document is out of date
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nermin314/lgo-openapi/internal/generate"
	"github.com/Nermin314/lgo-openapi/internal/routes"
	"github.com/Nermin314/lgo-openapi/internal/source"
)

const usage = `usage:
  lgo-openapi generate [flags]   write the OpenAPI document
  lgo-openapi check [flags]      exit 1 if the document is out of date (for CI)

Run "lgo-openapi generate -h" for flags.`

// errStale is returned by check when the document needs regenerating.
var errStale = errors.New("document is out of date")

func main() {
	if len(os.Args) < 2 || (os.Args[1] != "generate" && os.Args[1] != "check") {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	err := run(context.Background(), os.Args[1], os.Args[2:], os.Stdout, os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "lgo-openapi:", err)
		os.Exit(1)
	}
}

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

func run(ctx context.Context, cmd string, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	app := fs.String("app", ".", "the Laravel Go application's `directory`")
	routesFile := fs.String("routes", "", "read routes from this route:list --json `file` instead of running the app")
	out := fs.String("out", "openapi.json", "the document `file` (- for stdout)")
	overrides := fs.String("overrides", "", "a JSON `file` mapping type names (\"app/models.Money\") to schemas")
	var opts generate.Options
	fs.StringVar(&opts.Title, "title", "API", "the document's title")
	fs.StringVar(&opts.Version, "version", "0.1.0", "the API's version")
	fs.StringVar(&opts.Description, "description", "", "the document's description (Markdown); default credits lgo-openapi")
	var servers, include, exclude list
	fs.Var(&servers, "server", "a server `URL` (repeatable)")
	fs.Var(&include, "include", "document paths matching this `glob` (repeatable; default /api/*)")
	fs.Var(&exclude, "exclude", "leave out paths matching this `glob` (repeatable)")
	verbose := fs.Bool("v", false, "list what couldn't be resolved")
	if err := fs.Parse(args); err != nil {
		return err
	}
	opts.Servers, opts.Include, opts.Exclude = servers, include, exclude
	if *overrides != "" {
		raw, err := os.ReadFile(*overrides)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &opts.Overrides); err != nil {
			return fmt.Errorf("%s: %w", *overrides, err)
		}
	}
	if cmd == "check" && *out == "-" {
		return errors.New("check needs -out to name the committed document")
	}

	// An app that embeds the document doesn't compile until the file exists,
	// and listing its routes needs it compiled: write a placeholder first.
	if cmd == "generate" && *out != "-" {
		if _, err := os.Stat(*out); errors.Is(err, os.ErrNotExist) {
			stub := `{"openapi":"3.1.0","info":{"title":"API","version":"0.0.0"},"paths":{}}` + "\n"
			if err := os.WriteFile(*out, []byte(stub), 0o644); err != nil {
				return err
			}
		}
	}

	table, err := loadRoutes(ctx, *app, *routesFile)
	if err != nil {
		return err
	}
	prog, err := source.Load(*app)
	if err != nil {
		return err
	}
	res := generate.Build(table, prog, opts)
	body, err := json.MarshalIndent(res.Doc, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')

	if cmd == "check" {
		current, err := os.ReadFile(*out)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, body) {
			fmt.Fprintf(stderr, "%s is out of date: run lgo-openapi generate\n", *out)
			return errStale
		}
		fmt.Fprintf(stderr, "%s is up to date\n", *out)
		return nil
	}

	if *out == "-" {
		_, err = stdout.Write(body)
	} else {
		err = os.WriteFile(*out, body, 0o644)
	}
	if err != nil {
		return err
	}
	report(stderr, res, *out, *verbose)

	return nil
}

func report(w io.Writer, res generate.Result, out string, verbose bool) {
	ops := 0
	for _, item := range res.Doc.Paths {
		ops += len(item.Operations())
	}
	fmt.Fprintf(w, "%d paths, %d operations", len(res.Doc.Paths), ops)
	if out != "-" {
		fmt.Fprintf(w, " → %s", out)
	}
	fmt.Fprintf(w, " (%d notes)\n", len(res.Notes))
	if verbose {
		for _, n := range res.Notes {
			fmt.Fprintln(w, "  note:", n)
		}
	}
}

func loadRoutes(ctx context.Context, app, file string) ([]routes.Route, error) {
	if file == "" {
		return routes.Load(ctx, app)
	}
	f, err := os.Open(filepath.Clean(file))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return routes.Parse(f)
}
