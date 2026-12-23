package bot

import (
	"encoding/json"
	"testing"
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

func TestModalValues(t *testing.T) {
	raw := `{"custom_id":"relay_modal:1","components":[
	 {"type":18,"component":{"type":4,"custom_id":"title","value":"Halo"}},
	 {"type":18,"component":{"type":4,"custom_id":"body","value":"Isi"}},
	 {"type":18,"component":{"type":6,"custom_id":"roles","values":["7","99"]}}]}`
	var d modalData
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	v := d.values("99")
	if d.CustomID != "relay_modal:1" || v["title"] != "Halo" || v["body"] != "Isi\n<@&7> @everyone" {
		t.Fatalf("got %q %v", d.CustomID, v)
	}
}

func TestRoleFieldJSON(t *testing.T) {
	b, err := json.Marshal(roleField())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"component":{"custom_id":"roles","max_values":10,"min_values":0,"placeholder":"Pilih role yang di-ping","required":false,"type":6},"label":"Tag role (opsional)","type":18}`
	if string(b) != want {
		t.Fatalf("got %s", b)
	}
}
