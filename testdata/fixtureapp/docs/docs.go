// Package docs embeds the generated OpenAPI document.
package docs

import _ "embed"

//go:generate go tool lgo-openapi generate -app .. -out openapi.json -title "Fixture API" -server http://localhost:8000

// OpenAPI is the generated document, served at /docs.
//
//go:embed openapi.json
var OpenAPI []byte
