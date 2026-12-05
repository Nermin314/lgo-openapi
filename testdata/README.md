# testdata

- `fixtureapp/`: a Laravel Go app (skeleton `laravel/go` @ 37f2331, framework v0.2.0)
  with a small posts/comments JSON API. It is its own Go module (`module app`), so
  the generator's tests run against a real app. The Go tool ignores
  `testdata/`, so it never builds as part of this module.
- `routes.fixture.json`: the output of `route:list --json` for the fixture app.
- `golden/openapi.json`: the **hand-written target spec** for the fixture app. It is what the
  generator must produce. Golden tests compare against it, and it was used for the `/docs` mockup.
- `RESPONSES.md`: response bodies recorded from the running fixture. They are the
  ground truth for the response schemas the generator emits.

Changes from the stock skeleton: SQLite driver instead of Postgres,
`users.api_token` column + `User.APIToken`, the posts/comments models,
migrations and handlers, the `apitokens` guard and `routes/api.go`.

Run it locally:

    cd testdata/fixtureapp && cp .env.example .env
    go build -o /tmp/fixtureapp . && /tmp/fixtureapp key:generate && /tmp/fixtureapp migrate --force
    /tmp/fixtureapp serve --port 18080
