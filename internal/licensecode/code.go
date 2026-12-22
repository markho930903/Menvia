// Package licensecode handles the on-disk JSON and compact license envelopes
// shared by the desktop app and offline signing tool. Callers verify signatures.
package licensecode

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

func Decode(input string, target any) error {
	text := strings.TrimSpace(strings.Trim(strings.TrimSpace(input), "`"))
	if len(text) >= 5 && strings.EqualFold(text[:5], "CODE=") {
		text = strings.TrimSpace(text[5:])
	}
	for _, prefix := range []string{"MENVIA1-", "MENVIA-"} {
		if len(text) >= len(prefix) && strings.EqualFold(text[:len(prefix)], prefix) {
			text = strings.TrimSpace(text[len(prefix):])
			break
		}
	}
	if strings.HasPrefix(text, "{") {
		return json.Unmarshal([]byte(text), target)
	}
	compact := strings.Join(strings.Fields(text), "")
	raw, err := base64.RawURLEncoding.DecodeString(compact)
	if err != nil {
		raw, err = base64.StdEncoding.DecodeString(compact)
		if err != nil {
			return err
		}
	}
	return json.Unmarshal(raw, target)
}
