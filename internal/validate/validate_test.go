// Package validate checks generated documents against the OpenAPI 3.1
// schema with an independent implementation.
package validate

import (
	"os"
	"testing"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
)

func TestGoldenIsValidOpenAPI(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/golden/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := libopenapi.NewDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	v, errs := validator.NewValidator(doc)
	if len(errs) > 0 {
		t.Fatalf("validator: %v", errs)
	}
	ok, verrs := v.ValidateDocument()
	for _, e := range verrs {
		t.Errorf("%s: %s", e.Message, e.Reason)
		for _, se := range e.SchemaValidationErrors {
			t.Errorf("  %s at %s", se.Reason, se.FieldPath)
		}
	}
	if !ok && len(verrs) == 0 {
		t.Error("document invalid")
	}
}

// TestValidatorCatchesErrors guards against the check above passing
// vacuously.
func TestValidatorCatchesErrors(t *testing.T) {
	bad := []byte(`{"openapi":"3.1.0","info":{"version":"1"},"paths":{"/x":{"get":{"responses":{"200":{}}}}}}`)
	doc, err := libopenapi.NewDocument(bad)
	if err != nil {
		t.Fatal(err)
	}
	v, errs := validator.NewValidator(doc)
	if len(errs) > 0 {
		t.Fatalf("validator: %v", errs)
	}
	if ok, _ := v.ValidateDocument(); ok {
		t.Error("a document without info.title and a response description passed")
	}
}
