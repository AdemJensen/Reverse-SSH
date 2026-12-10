// Package startup registers the application for the current user's next login.
package startup

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const loginArgument = "--autostart"

// Conflict describes the registrations that would be replaced on confirmation.
type Conflict struct {
	Entries []ConflictEntry `json:"entries"`
	Token   string          `json:"token"`
}

type ConflictEntry struct {
	Name   string `json:"name"`
	Target string `json:"target,omitempty"`
}

type registration struct {
	ConflictEntry
	contents string
}

func unconfirmed(entries []registration, confirmation string) *Conflict {
	if len(entries) == 0 {
		return nil
	}
	digest := sha256.New()
	conflict := &Conflict{Entries: make([]ConflictEntry, 0, len(entries))}
	for _, entry := range entries {
		fmt.Fprintf(digest, "%q %q %q\n", entry.Name, entry.Target, entry.contents)
		conflict.Entries = append(conflict.Entries, entry.ConflictEntry)
	}
	conflict.Token = hex.EncodeToString(digest.Sum(nil))
	if conflict.Token == confirmation {
		return nil
	}
	return conflict
}
