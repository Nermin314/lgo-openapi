package models

import "strconv"

// Admin is a staff account. It only exists so the generator's tests have a
// second user type with its own request guard chain.
type Admin struct {
	ID     int64   `json:"id"`
	APIKey *string `json:"-" db:"api_key"`
}

func (a Admin) AuthIdentifier() string {
	return strconv.FormatInt(a.ID, 10)
}

func (a Admin) AuthPassword() string {
	return ""
}

func (a Admin) AuthRememberToken() string {
	return ""
}
