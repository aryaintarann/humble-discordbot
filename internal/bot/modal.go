package bot

import (
	"encoding/json"
	"log"
	"strings"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/auth"
)

const labelComponent discordgo.ComponentType = 18

// formField is one labelled modal input. discordgo v0.29 has no Label component,
// and Discord only allows a role menu in a modal inside one.
type formField struct {
	label string
	input map[string]any
}

func (formField) Type() discordgo.ComponentType { return labelComponent }

func (f formField) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"type": labelComponent, "label": f.label, "component": f.input})
}

func textField(id, label string, style discordgo.TextInputStyle, required bool, max int, value string) discordgo.MessageComponent {
	in := map[string]any{"type": discordgo.TextInputComponent, "custom_id": id, "style": style, "required": required, "max_length": max}
	if value != "" {
		in["value"] = value
	}
	return formField{label, in}
}

func roleField() discordgo.MessageComponent {
	return formField{"Tag role (opsional)", map[string]any{
		"type": discordgo.RoleSelectMenuComponent, "custom_id": "roles", "placeholder": "Pilih role yang di-ping",
		"required": false, "min_values": 0, "max_values": 10,
	}}
}

func respondModal(s *discordgo.Session, i *discordgo.InteractionCreate, id, title string, fields ...discordgo.MessageComponent) {
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{CustomID: id, Title: title, Components: fields},
	})
	if err != nil {
		log.Printf("open form: %v", err)
	}
}

type modalData struct {
	CustomID   string `json:"custom_id"`
	Components []struct {
		Component struct {
			CustomID string   `json:"custom_id"`
			Value    string   `json:"value"`
			Values   []string `json:"values"`
		} `json:"component"`
	} `json:"components"`
}

// values returns the text inputs by ID, with the picked roles added below the body.
func (d modalData) values(guildID string) map[string]string {
	v := map[string]string{}
	var tags []string
	for _, c := range d.Components {
		v[c.Component.CustomID] = c.Component.Value
		for _, id := range c.Component.Values {
			if id == guildID { // the @everyone role has the guild's ID and only pings by name
				tags = append(tags, "@everyone")
			} else {
				tags = append(tags, "<@&"+id+">")
			}
		}
	}
	if body := strings.TrimSpace(v["body"]); body != "" && len(tags) > 0 {
		v["body"] = body + "\n" + strings.Join(tags, " ")
	}
	return v
}

// onRawEvent handles form submits from the raw event, because discordgo v0.29 cannot
// decode Label. It logs an "unknown component type: 18" error for each one; that is harmless.
func (b *bot) onRawEvent(s *discordgo.Session, e *discordgo.Event) {
	if e.Type != "INTERACTION_CREATE" {
		return
	}
	var raw struct {
		ID     string                    `json:"id"`
		AppID  string                    `json:"application_id"`
		Token  string                    `json:"token"`
		Type   discordgo.InteractionType `json:"type"`
		Member *discordgo.Member         `json:"member"`
		Data   json.RawMessage           `json:"data"`
	}
	if err := json.Unmarshal(e.RawData, &raw); err != nil {
		log.Printf("form submit: %v", err)
		return
	}
	if raw.Type != discordgo.InteractionModalSubmit {
		return
	}
	i := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{ID: raw.ID, AppID: raw.AppID, Token: raw.Token, Type: raw.Type, Member: raw.Member}}
	if !auth.IsAdmin(i.Member, b.cfg.AdminRoleIDs) {
		ephemeral(s, i, noPermission)
		return
	}
	var d modalData
	if err := json.Unmarshal(raw.Data, &d); err != nil {
		log.Printf("form submit: %v", err)
		ephemeral(s, i, "Form tidak bisa dibaca.")
		return
	}
	b.onModal(s, i, d)
}
