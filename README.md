# lgo-openapi

[![Go Reference](https://pkg.go.dev/badge/github.com/Nermin314/lgo-openapi.svg)](https://pkg.go.dev/github.com/Nermin314/lgo-openapi)
[![CI](https://github.com/Nermin314/lgo-openapi/actions/workflows/ci.yml/badge.svg)](https://github.com/Nermin314/lgo-openapi/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

OpenAPI 3.1 docs for [Laravel Go](https://github.com/laravel/go) apps, with no annotations.

`lgo-openapi` reads your routes and handler code and writes an OpenAPI document.
A small Laravel package then serves an interactive reference at `/docs`, from
inside your app's binary.

![The /docs page of an example app](.github/screenshot.png)

It reads the code you already write:

| You write | The docs get |
| --- | --- |
| `route.Patch("/posts/{post}", posts.Update).Name("posts.update")` | the path, method and `operationId` |
| `// Update changes the fields the request sends.` | the summary (the Go name is dropped) |
| `r.Validate[EditPost]()` | the request body, plus 400 and 422 responses |
| `r.ValidateInto(&form, rule.Field(&form.Name, rule.Required))` | the same, with the inline rules applied to that operation's body |
| `rule.Field(&f.Title, rule.Required, rule.Between(3, 255))` | `required`, `minLength: 3`, `maxLength: 255` |
| `validation.Sometimes[*string]` | an optional, nullable field |
| `model.FromRoute[models.Post](r)` or `(r, "post")` | `{post}` typed as the model's ID, plus a 404 response |
| `.Where("comment", routing.Number)` | an integer path parameter |
| `r.Query[PostFilters]()`, `r.Page(15)` | query parameters, including `page` |
| `return web.JSON(post)` / `web.Created(post)` / `web.NoContent()` | 200 / 201 / 204 with the `Post` schema |
| `web.Abort(http.StatusForbidden)` | a 403 response |
| `auth.Via(apitokens.User)` whose guard calls `r.BearerToken()` | a bearer security scheme and 401 responses |
| `.Or(guard)`, `.OrSession()`, `.Optional()` on `auth.Via` | alternative schemes, the session cookie, and `{}` (guests allowed, no 401) |
| `query.Paginate(r, r.Page(15))` | the paginator envelope (`PostPaginator`) |

## Quick start

Requires Go 1.27+ and Laravel Go 0.2 or later (tested on 0.4).

```sh
go get github.com/Nermin314/lgo-openapi
go get -tool github.com/Nermin314/lgo-openapi/cmd/lgo-openapi
```

Make a `docs` package that generates and embeds the document:

```go
// docs/docs.go
package docs

import _ "embed"

//go:generate go tool lgo-openapi generate -app .. -out openapi.json -title "My API"

//go:embed openapi.json
var OpenAPI []byte
```

```sh
go generate ./docs
```

The first run writes a placeholder before it reads your app. An app that embeds the file
doesn't compile until the file exists, and reading the routes needs the app compiled.

Install the package in `bootstrap/app.go`:

```go
import (
	openapi "github.com/Nermin314/lgo-openapi"

	"app/docs"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{openapi.New(openapi.Options{Spec: docs.OpenAPI})},
		// ...
	}
}
```

Open `http://localhost:8000/docs`. The raw document is at `/docs/openapi.json`.

Run `go generate ./docs` again whenever your routes, handlers or forms change, and commit
`openapi.json` with the code. To try it without wiring anything up, print the document for
an existing app:

```sh
go run github.com/Nermin314/lgo-openapi/cmd/lgo-openapi@latest generate -out - -v
```

By default only routes under `/api/` are documented. Pass `-include "/*"` to see everything.

## Options

```go
openapi.New(openapi.Options{
	Spec:       docs.OpenAPI,              // or leave nil to read File on every request
	File:       "docs/openapi.json",       // used when Spec is nil (handy in development)
	Path:       "/reference",              // default "/docs"
	Title:      "Shop API",                // default: the document's info.title
	Public:     true,                      // also serve when APP_ENV=production (off by default)
	Middleware: []web.Middleware{auth.Authenticate{}},
	Scalar:     map[string]any{"layout": "classic"}, // extra Scalar settings
})
```

## The command

```
lgo-openapi generate [flags]   write the document
lgo-openapi check [flags]      exit 1 if the document is out of date (use it in CI)

  -app dir          the application directory (default ".")
  -out file         where to write (default "openapi.json", "-" for stdout)
  -title string     the document's title (default "API")
  -version string   the API's version (default "0.1.0")
  -description md   the document's description (Markdown)
  -server URL       a server URL (repeatable)
  -include glob     paths to document (default "/api/*"; repeatable)
  -exclude glob     paths to leave out (repeatable)
  -overrides file   JSON map of type name to schema, for types with custom MarshalJSON
  -routes file      use a saved `route:list --json` instead of running the app
  -v                list everything it couldn't work out
```

Overrides look like this:

```json
{ "app/models.Money": { "type": "string", "examples": ["12.50 EUR"] } }
```

## Keep the docs in sync in CI

`check` regenerates the document in memory and fails if the committed file differs. Use the
same flags as your `go:generate` line:

```yaml
# .github/workflows/docs.yml
name: API docs
on: [push, pull_request]
jobs:
  openapi:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: go tool lgo-openapi check -app . -out docs/openapi.json -title "My API"
```

## When something is missing

The generator never fails on code it doesn't understand. It falls back to a plain
`200` response and records a note. Run with `-v` to see every note:

```sh
go tool lgo-openapi generate -app . -out - -v > /dev/null
```

Common fixes:

- **A response has no schema.** Return the response directly (`return web.JSON(x)`)
  rather than storing it in a variable first.
- **A type shows up as `{}`.** It has a custom `MarshalJSON`. Describe it with `-overrides`.
- **A route is missing.** It is outside `/api/`, it renders an Inertia page, or it is a
  fallback route. Use `-include` to widen the filter.

## How it works

1. **Routes.** It runs `go run . route:list --json` in your app. Laravel Go doesn't give
   packages the router, and this way the generator never runs inside your app.
2. **Handlers.** It loads your packages with full type information (`golang.org/x/tools/go/packages`).
   It finds each handler by name and reads its body: request reads, route model bindings,
   returned responses, `auth.Authorize`. Helpers that return `*web.Response` are followed.
3. **Types.** Go types become JSON Schemas. It follows the encoder's rules: json tags,
   `omitzero`, pointers as nullable, embedded structs. Framework types have their own JSON
   form: `uuid.UUID`, `date.Date`, `numeric.Decimal`, `db.JSON[T]`, paginators. Doc comments
   become descriptions, and constants of a named type become enums.
4. **Rules.** It parses each form's `Rules()` method and maps every rule it can to JSON
   Schema. The rest become description text, such as "Must be unique in `posts.slug`."

Request bodies and responses are kept separate. A response lists every field the encoder
always writes as required. A request lists only what its rules require.

## Laravel Go versions

lgo-openapi has its own version numbers. This table shows which Laravel Go releases each one
supports. The fixture app the tests run against is kept on the latest Laravel Go, and a weekly
CI run tests against `go.laravel.com@latest` so a breaking framework release shows up quickly.

| lgo-openapi | Laravel Go | Notes |
| --- | --- | --- |
| v0.1.5 | v0.2.0 – v0.4.0 | `FromRoute(r)` without a name, `ValidateIntoBag`, `auth.Via(...).Or/OrSession/Optional`, `null` relations on `model.Model` |
| v0.1.4 | v0.2.0 | inline `rule.Field` arguments to `ValidateInto` |
| v0.1.0 – v0.1.3 | v0.1.x | |

## Limitations

- Handlers must be named functions or methods. Closures registered inline are listed but
  not analyzed.
- A response stored in a variable before it is returned has an unknown status. `-v` lists these.
- Rules on nested structs (`&f.Address.City`) are read from the nested type's own `Rules()`.
- `rule.Func` and other custom rules don't change the schema.
- Inline rules passed to `r.QueryInto` don't change the query parameters yet. Rules in the
  query struct's own `Rules()` do.
- `route:list` names every request guard chain for one user type the same way
  (`auth.RequestGuard[app/models.User]`), so routes that share a user type get the schemes of
  all its chains. `-v` notes when more than one guard matches.
- Laravel Go is 0.x. This supports v0.2.0 through v0.4.0 (the fixture app runs v0.4.0), and CI
  also runs against the latest framework release to catch breaking changes early.

## Contributing

Issues and pull requests are welcome. The most useful bug report is a handler that produces
the wrong document: paste the handler, its form type, and the output of `-v`.

## Development

```sh
go test ./...                      # unit, golden, rules, package and validator tests
LGO_UPDATE_GOLDEN=1 go test ./internal/generate -run TestFixtureExact   # accept output changes
```

`testdata/fixtureapp` is a real Laravel Go app with a small posts and comments API, and it
has the package installed. `testdata/golden/openapi.json` is the document it must produce,
and an independent OpenAPI 3.1 validator checks it. `testdata/RESPONSES.md` records the
framework's real response bodies.

The `/docs` page uses [Scalar](https://github.com/scalar/scalar) (MIT), vendored in
`assets/scalar`.

## License

MIT
