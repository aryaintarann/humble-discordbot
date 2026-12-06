package bot

import (
	"encoding/json"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestDestinationFromCustomID(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"relay_modal:123", "123", true},
		{"relay_modal:", "", false},
		{"other:123", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := destinationFromCustomID(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("%q: got (%q,%v) want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestModalValuesReadsEveryInput(t *testing.T) {
	raw := `{"custom_id":"relay_modal:1","components":[
	 {"type":1,"components":[{"type":4,"custom_id":"title","value":"Halo"}]},
	 {"type":1,"components":[{"type":4,"custom_id":"body","value":"Isi"}]}]}`
	var d discordgo.ModalSubmitInteractionData
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	v := modalValues(d)
	if v["title"] != "Halo" || v["body"] != "Isi" {
		t.Fatalf("got %v", v)
	}
}
