package spec

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Props is an ordered set of schema properties. Order is kept so documents
// list fields as the Go struct declares them.
type Props struct {
	keys []string
	m    map[string]*Schema
}

// NewProps returns props holding the given key/schema pairs in order.
func NewProps(pairs ...any) *Props {
	p := &Props{}
	for i := 0; i+1 < len(pairs); i += 2 {
		p.Set(pairs[i].(string), pairs[i+1].(*Schema))
	}

	return p
}

// Set adds or replaces a property, keeping its first position.
func (p *Props) Set(name string, s *Schema) {
	if p.m == nil {
		p.m = map[string]*Schema{}
	}
	if _, ok := p.m[name]; !ok {
		p.keys = append(p.keys, name)
	}
	p.m[name] = s
}

// Get returns a property's schema, or nil.
func (p *Props) Get(name string) *Schema {
	if p == nil {
		return nil
	}

	return p.m[name]
}

// Keys returns the property names in order.
func (p *Props) Keys() []string {
	if p == nil {
		return nil
	}

	return p.keys
}

// Len returns the number of properties.
func (p *Props) Len() int {
	if p == nil {
		return 0
	}

	return len(p.keys)
}

func (p *Props) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range p.Keys() {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(p.m[k])
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')

	return b.Bytes(), nil
}

func (p *Props) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return fmt.Errorf("spec: properties must be an object")
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		var s Schema
		if err := dec.Decode(&s); err != nil {
			return err
		}
		p.Set(t.(string), &s)
	}

	return nil
}
