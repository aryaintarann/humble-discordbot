// Package store persists the status message ID and saved announcement templates.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
)

// MaxTemplates matches the Discord select menu limit.
const MaxTemplates = 25

var ErrTooMany = errors.New("template penuh (maks 25), hapus dulu lewat tombol Kelola template")

type Template struct {
	Name      string `json:"name"`
	ChannelID string `json:"channel_id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Colour    string `json:"colour"`
	Image     string `json:"image"`
}

type data struct {
	StatusChannelID string     `json:"status_channel_id"`
	StatusMessageID string     `json:"status_message_id"`
	Templates       []Template `json:"templates"`
	NotifyUp        string     `json:"notify_up"`   // template name, "" = off
	NotifyDown      string     `json:"notify_down"` // template name, "" = off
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

// Notify returns the template names announced when the server goes up and down.
func (s *Store) Notify() (up, down string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.NotifyUp, s.d.NotifyDown
}

func (s *Store) SetNotify(up bool, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if up {
		s.d.NotifyUp = name
	} else {
		s.d.NotifyDown = name
	}
	return s.persist()
}

// persist writes to a temp file then renames, so a crash never leaves a half-written file. Caller holds mu.
func (s *Store) persist() error {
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

func (s *Store) SetStatusMessage(channelID, messageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.StatusChannelID, s.d.StatusMessageID = channelID, messageID
	return s.persist()
}

func (s *Store) Templates() []Template {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Template(nil), s.d.Templates...)
}

// SaveTemplate replaces a template with the same name, otherwise appends.
func (s *Store) SaveTemplate(t Template) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Templates {
		if s.d.Templates[i].Name == t.Name {
			s.d.Templates[i] = t
			return s.persist()
		}
	}
	if len(s.d.Templates) >= MaxTemplates {
		return ErrTooMany
	}
	s.d.Templates = append(s.d.Templates, t)
	return s.persist()
}

func (s *Store) DeleteTemplate(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Templates {
		if s.d.Templates[i].Name == name {
			s.d.Templates = append(s.d.Templates[:i], s.d.Templates[i+1:]...)
			return true, s.persist()
		}
	}
	return false, nil
}
