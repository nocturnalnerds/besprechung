package model

import "encoding/json"

type Signal struct {
	To   string          `json:"to"`
	Data json.RawMessage `json:"data,omitempty"`
}
