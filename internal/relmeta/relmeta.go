// Package relmeta reads the metadata stored on a relation. It is a leaf so
// every reader of that column can share it without depending on the widget.
package relmeta

import (
	"bytes"
	"encoding/json"
)

// Unwrap returns the object inside raw when raw is a JSON string holding one
// (an object a client encoded twice), and raw unchanged otherwise.
func Unwrap(raw []byte) []byte {
	if !IsText(raw) {
		return raw
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return raw
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &obj); err != nil || obj == nil {
		return raw
	}
	return []byte(s)
}

// IsText reports whether raw is a JSON string.
func IsText(raw []byte) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '"'
}
