package schema

import (
	"encoding/json"
	"go/types"
	"testing"

	"github.com/Nermin314/lgo-openapi/internal/source"
)

func TestKitchenSink(t *testing.T) {
	prog, err := source.Load("../../testdata/fixtureapp")
	if err != nil {
		t.Fatal(err)
	}
	var sink types.Type
	for _, p := range prog.Packages() {
		if p.PkgPath == "app/models" {
			sink = p.Types.Scope().Lookup("KitchenSink").Type()
		}
	}
	reg := NewRegistry(prog)
	if ref := reg.For(sink, Output); ref.Ref != "#/components/schemas/KitchenSink" {
		t.Fatalf("ref = %+v", ref)
	}
	s := reg.Components["KitchenSink"]
	want := map[string]string{
		"id":         `{"type":"string","format":"uuid"}`,
		"code":       `{"type":"string","pattern":"^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$"}`,
		"status":     `{"type":"string","description":"Status is where an order is in its life.","enum":["paid","pending"]}`,
		"price":      `{"type":"string","format":"decimal","examples":["19.99"]}`,
		"due":        `{"type":"string","format":"date"}`,
		"ip":         `{"type":"string","description":"An IPv4 or IPv6 address."}`,
		"tags":       `{"type":"array","items":{"type":"string"}}`,
		"meta":       `{"type":"object","additionalProperties":{"type":"integer","format":"int64"}}`,
		"total":      `{"description":"Custom JSON encoding (Money.MarshalJSON)."}`,
		"avatar":     `{"type":"string","format":"byte"}`,
		"note":       `{"type":["string","null"],"description":"Shown to staff only."}`,
		"optional":   `{"type":"integer","format":"int64"}`,
		"count":      `{"type":"string"}`,
		"created_at": `{"type":"string","format":"date-time"}`,
		"updated_at": `{"type":"string","format":"date-time"}`,
	}
	for name, w := range want {
		got, _ := json.Marshal(s.Properties.Get(name))
		if string(got) != w {
			t.Errorf("%s = %s\n%*s want %s", name, got, len(name), "", w)
		}
	}
	if s.Properties.Len() != len(want) {
		t.Errorf("properties = %v", s.Properties.Keys())
	}
	gotReq, _ := json.Marshal(s.Required)
	if string(gotReq) != `["id","code","status","price","due","ip","tags","meta","total","avatar","note","count","created_at","updated_at"]` {
		t.Errorf("required = %s", gotReq)
	}
	if s.Description != "KitchenSink exercises every type mapping. It isn't routed." {
		t.Errorf("description = %q", s.Description)
	}

	// The same type used as a request body gets its own Input schema with
	// nothing required.
	if ref := reg.For(sink, Input); ref.Ref != "#/components/schemas/KitchenSinkInput" {
		t.Errorf("input ref = %s", ref.Ref)
	}
	if req := reg.Components["KitchenSinkInput"].Required; len(req) != 0 {
		t.Errorf("input required = %v", req)
	}
}
