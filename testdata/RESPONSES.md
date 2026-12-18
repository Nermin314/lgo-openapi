# Recorded responses — go.laravel.com v0.1.1, fixture app, 2026-12-03

Re-checked against v0.2.0 on 2026-12-05 and v0.4.0 on 2026-12-18: every case below is unchanged.

All requests sent with `Accept: application/json`. The error bodies come from the framework, not the app.

| Case | Status | Body shape |
|---|---|---|
| Body validation failed (`r.Validate`) | 422 | `{"message": string, "errors": {field: [string]}}` |
| Wrong JSON type for a field | 422 | same as above ("The title field must be a string.") |
| `model.Unique` failed | 422 | same as above |
| Malformed JSON body | 400 | `{"message": "The request body is not valid JSON."}` |
| `model.FromRoute` miss | 404 | `{"message": "db: no row in posts matched the query"}` |
| `auth.Via` guard returned nil | 401 | `{"message": "Unauthenticated."}` |
| `web.Abort(403)` | 403 | `{"message": string}` |
| Wrong method | 405 | `{"message": "Method Not Allowed"}` |
| `web.Created(post)` | 201 | the model JSON |
| `web.NoContent()` | 204 | empty |
| Panic in debug mode | 500 | `{"message", "error", "trace": [string]}` — debug only, leave it out of the spec |

## Notes that affect the generator

- **Query validation (`r.Query[T]`) is not like body validation.** An invalid *optional*
  query param falls back silently to its default (`?status=bogus` → 200). A failing
  *required* one returns **400** (not 422) with the same `{message, errors}` body.
- Relation fields tagged `json:",omitzero"` (`user`, `comments`) are **left out**
  unless eager-loaded, so they are optional in the schema.
- Pointer fields are `null` when empty (`"body": null`, `"published_at": null`), so they are nullable and still present.
- Timestamps: RFC 3339 with microseconds, `Z` (UTC).

## Paginator (`query.Paginate(r, r.Page(15))` → `web.JSON`)

Laravel-compatible length-aware paginator:

```json
{"current_page":1,"data":[],"first_page_url":"…?page=1","from":null,"last_page":1,
 "last_page_url":"…?page=1","links":[{"url":null,"label":"&laquo; Previous","page":null,"active":false}],
 "next_page_url":null,"path":"…/api/posts","per_page":15,"prev_page_url":null,"to":null,"total":0}
```

The query parameter is `page`. `from`/`to` are `null` on an empty page.

## Sample bodies

POST /api/posts → 201
```json
{"id":1,"user_id":1,"title":"Hello world","slug":"hello-world","body":null,"status":"draft","votes":0,"published_at":null,"created_at":"2026-12-03T10:54:10.040104Z","updated_at":"2026-12-03T10:54:10.040104Z"}
```

POST /api/posts with `{"title":"x","status":"nope","body":null}` → 422
```json
{"message":"The title field must be between 3 and 255 characters. (and 2 more errors)","errors":{"title":["The title field must be between 3 and 255 characters."],"slug":["The slug field is required."],"status":["The selected status is invalid."]}}
```

POST /api/posts/2/reports → 202, with `Location: /api/posts/2/reports/1`
```json
{"number":1,"status":"pending","comments":0}
```

GET /api/posts/2/reports/1 → 200 (`{report}` is read with `r.PathInt`; `/reports/abc` → 404)
```json
{"number":1,"status":"ready","comments":0}
```
