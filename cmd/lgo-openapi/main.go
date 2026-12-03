// Command lgo-openapi generates an OpenAPI 3.1 document for a Laravel Go
// application from its routes and source, with no annotations.
//
//	lgo-openapi generate [flags]
package main

import (
	"context"
	"encoding/json"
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

func main() {
	if len(os.Args) < 2 || os.Args[1] != "generate" {
		fmt.Fprintln(os.Stderr, "usage: lgo-openapi generate [flags]   (run with -h for flags)")
		os.Exit(2)
	}
	if err := run(context.Background(), os.Args[2:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "lgo-openapi:", err)
		os.Exit(1)
	}
}

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	app := fs.String("app", ".", "the Laravel Go application's `directory`")
	routesFile := fs.String("routes", "", "read routes from this route:list --json `file` instead of running the app")
	out := fs.String("out", "openapi.json", "write the document to this `file` (- for stdout)")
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
	if *out == "-" {
		_, err = stdout.Write(body)
	} else {
		err = os.WriteFile(*out, body, 0o644)
	}
	if err != nil {
		return err
	}

	ops := 0
	for _, item := range res.Doc.Paths {
		ops += len(item.Operations())
	}
	fmt.Fprintf(stderr, "%d paths, %d operations", len(res.Doc.Paths), ops)
	if *out != "-" {
		fmt.Fprintf(stderr, " → %s", *out)
	}
	fmt.Fprintf(stderr, " (%d notes)\n", len(res.Notes))
	if *verbose {
		for _, n := range res.Notes {
			fmt.Fprintln(stderr, "  note:", n)
		}
	}

	return nil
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
