package models

import (
	"encoding/json"
	"net/netip"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
)

// Status is where an order is in its life.
type Status string

const (
	StatusPending Status = "pending"
	StatusPaid    Status = "paid"
)

// Timestamps is embedded by models that track changes.
type Timestamps struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Money encodes itself as "12.50 EUR".
type Money struct{ cents int64 }

func (Money) MarshalJSON() ([]byte, error) { return json.Marshal("0.00 EUR") }

// KitchenSink exercises every type mapping. It isn't routed.
type KitchenSink struct {
	ID       uuid.UUID               `json:"id"`
	Code     string                  `json:"code" db:",ulid"`
	Status   Status                  `json:"status"`
	Price    numeric.Decimal         `json:"price"`
	Due      date.Date               `json:"due"`
	IP       netip.Addr              `json:"ip"`
	Tags     []string                `json:"tags"`
	Meta     db.JSON[map[string]int] `json:"meta"`
	Total    Money                   `json:"total"`
	Avatar   []byte                  `json:"avatar"`
	Note     *string                 `json:"note"` // Shown to staff only.
	Optional *int                    `json:"optional,omitzero"`
	Count    int64                   `json:"count,string"`
	Secret   string                  `json:"-"`
	hidden   string
	Timestamps
}
