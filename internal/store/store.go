// Package store persists the status message ID so it survives restarts.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
)

type data struct {
	StatusChannelID string `json:"status_channel_id"`
	StatusMessageID string `json:"status_message_id"`
}

type Store struct {
	mu   sync.Mutex
	path string
	d    data
}

func Load(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.d); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) StatusMessage() (channelID, messageID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.StatusChannelID, s.d.StatusMessageID
}

// SetStatusMessage writes to a temp file then renames, so a crash never leaves a half-written file.
func (s *Store) SetStatusMessage(channelID, messageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d = data{StatusChannelID: channelID, StatusMessageID: messageID}
	b, err := json.Marshal(s.d)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
