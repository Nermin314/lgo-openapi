package rules_test

import (
	"encoding/json"
	"go/types"
	"testing"

	"github.com/Nermin314/lgo-openapi/internal/rules"
	"github.com/Nermin314/lgo-openapi/internal/schema"
	"github.com/Nermin314/lgo-openapi/internal/source"
	"github.com/Nermin314/lgo-openapi/internal/spec"
)

func TestSignUpRules(t *testing.T) {
	prog, err := source.Load("../../testdata/fixtureapp")
	if err != nil {
		t.Fatal(err)
	}
	var signUp *types.Named
	for _, p := range prog.Packages() {
		if p.PkgPath == "app/handlers/forms" {
			signUp = p.Types.Scope().Lookup("SignUp").Type().(*types.Named)
		}
	}
	reg := schema.NewRegistry(prog)
	var notes []string
	reg.Decorate = func(n *types.Named, s *spec.Schema, m schema.Mode) {
		notes = append(notes, rules.ApplyStruct(prog, n, s)...)
	}
	reg.For(signUp, schema.Input)
	if len(notes) > 0 {
		t.Errorf("notes: %v", notes)
	}
	s := reg.Components["SignUp"]
	want := map[string]string{
		"email":    `{"type":"string","format":"email","description":"Must be unique in ` + "`users.email`" + `."}`,
		"password": `{"type":"string","format":"password","description":"Must match ` + "`password_confirmation`" + `."}`,
		"website":  `{"type":"string","format":"uri"}`,
		"age":      `{"type":"integer","format":"int64","minimum":18,"maximum":130}`,
		"score":    `{"type":"number","minimum":0.5,"multipleOf":0.5}`,
		"tags":     `{"type":"array","items":{"type":"string","maxLength":20,"pattern":"^[\\p{L}\\p{M}\\p{N}_-]+$"},"maxItems":5,"uniqueItems":true}`,
		"pin":      `{"type":"string","pattern":"^[0-9]{4}$"}`,
		"handle":   `{"type":"string","description":"Lowercase only.","pattern":"^@[a-z]+$"}`,
		"role":     `{"type":"string","not":{"enum":["root","admin"]}}`,
		"team_id":  `{"type":"integer","format":"int64","description":"Must exist in ` + "`posts.id`" + `."}`,
		"bio":      `{"type":"string","description":"Optional. If sent, must not be empty.","maxLength":500}`,
		"code":     `{"type":"string","description":"Has conditional rules.","pattern":"^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$"}`,
	}
	for name, w := range want {
		got, _ := json.Marshal(s.Properties.Get(name))
		if string(got) != w {
			t.Errorf("%s\n got: %s\nwant: %s", name, got, w)
		}
	}
	req, _ := json.Marshal(s.Required)
	if string(req) != `["email","password","age"]` {
		t.Errorf("required = %s", req)
	}
}
