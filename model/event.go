package model

import "encoding/json"

type Event struct {
	Type     string          `json:"type"`
	UserID   string          `json:"userId"`
	UserList []string        `json:"userList,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
	Token    string          `json:"token,omitempty"`
}
