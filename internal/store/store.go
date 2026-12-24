// Package store persists the status message ID, saved announcement templates, sticky messages, reaction roles, the welcome message and tickets.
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
	Image     string `json:"image"`
}

// Sticky is the message kept at the bottom of one channel.
type Sticky struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Image     string `json:"image"`
	MessageID string `json:"message_id"`
}

// Welcome greets each new member; an empty ChannelID means off.
type Welcome struct {
	ChannelID string `json:"channel_id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
}

// TicketConfig is set by /tiket pasang; an empty CategoryID means off.
type TicketConfig struct {
	StaffRoleID  string `json:"staff_role_id"`
	CategoryID   string `json:"category_id"`
	LogChannelID string `json:"log_channel_id"`
}

type data struct {
	StatusChannelID string     `json:"status_channel_id"`
	StatusMessageID string     `json:"status_message_id"`
	Templates       []Template `json:"templates"`
	NotifyUp        string     `json:"notify_up"`   // template name, "" = off
	NotifyDown      string     `json:"notify_down"` // template name, "" = off

	Stickies map[string]Sticky `json:"stickies"` // by channel ID

	ReactionRoles map[string]map[string]string `json:"reaction_roles"` // message ID -> emoji -> role ID

	Welcome Welcome `json:"welcome"`

	TicketConfig TicketConfig      `json:"ticket_config"`
	Tickets      map[string]string `json:"tickets"` // open tickets: channel ID -> user ID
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

func (s *Store) Sticky(channelID string) (Sticky, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.d.Stickies[channelID]
	return t, ok
}

func (s *Store) SetSticky(channelID string, t Sticky) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Stickies == nil {
		s.d.Stickies = map[string]Sticky{}
	}
	s.d.Stickies[channelID] = t
	return s.persist()
}

func (s *Store) DeleteSticky(channelID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.d.Stickies, channelID)
	return s.persist()
}

func (s *Store) ReactionRole(messageID, emoji string) (roleID string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	roleID, ok = s.d.ReactionRoles[messageID][emoji]
	return roleID, ok
}

func (s *Store) SetReactionRole(messageID, emoji, roleID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.ReactionRoles == nil {
		s.d.ReactionRoles = map[string]map[string]string{}
	}
	if s.d.ReactionRoles[messageID] == nil {
		s.d.ReactionRoles[messageID] = map[string]string{}
	}
	s.d.ReactionRoles[messageID][emoji] = roleID
	return s.persist()
}

func (s *Store) DeleteReactionRole(messageID, emoji string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.d.ReactionRoles[messageID][emoji]; !ok {
		return false, nil
	}
	delete(s.d.ReactionRoles[messageID], emoji)
	if len(s.d.ReactionRoles[messageID]) == 0 {
		delete(s.d.ReactionRoles, messageID)
	}
	return true, s.persist()
}

func (s *Store) Welcome() Welcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Welcome
}

func (s *Store) SetWelcome(w Welcome) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Welcome = w
	return s.persist()
}

func (s *Store) TicketConfig() TicketConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.TicketConfig
}

func (s *Store) SetTicketConfig(c TicketConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.TicketConfig = c
	return s.persist()
}

// TicketOwner returns who opened the ticket in this channel; ok is false when the channel is not a ticket.
func (s *Store) TicketOwner(channelID string) (userID string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	userID, ok = s.d.Tickets[channelID]
	return userID, ok
}

func (s *Store) TicketOf(userID string) (channelID string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch, u := range s.d.Tickets {
		if u == userID {
			return ch, true
		}
	}
	return "", false
}

func (s *Store) SetTicket(channelID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Tickets == nil {
		s.d.Tickets = map[string]string{}
	}
	s.d.Tickets[channelID] = userID
	return s.persist()
}

func (s *Store) DeleteTicket(channelID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.d.Tickets, channelID)
	return s.persist()
}
