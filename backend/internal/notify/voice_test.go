package notify

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVoiceConfig(t *testing.T) {
	c := Config{SipHost: " 192.168.10.5 ", SipUser: "6099", SipPassword: "p@ss", Numbers: []string{"101", " +998 90 123-45-67 ", "101"},
		BotToken: "leftover", Host: "smtp"}
	if err := c.Validate("voice"); err != nil {
		t.Fatal(err)
	}
	if c.SipHost != "192.168.10.5" || c.SipPort != 5060 || c.RingSec != 30 || c.Rounds != 2 {
		t.Fatalf("defaults: %+v", c)
	}
	if len(c.Numbers) != 2 || c.Numbers[1] != "+998901234567" {
		t.Fatalf("numbers normalised/deduplicated: %v", c.Numbers)
	}
	if c.BotToken != "" || c.Host != "" {
		t.Fatal("other kinds' fields not cleared")
	}
	pub, _ := json.Marshal(c.Public("voice"))
	if strings.Contains(string(pub), "p@ss") || !strings.Contains(string(pub), `"has_password":true`) {
		t.Fatalf("public config leaks or lacks password flag: %s", pub)
	}

	bad := []Config{
		{SipHost: "pbx;rm", SipUser: "6099", SipPassword: "x", Numbers: []string{"101"}},
		{SipHost: "pbx", SipUser: "60 99", SipPassword: "x", Numbers: []string{"101"}},
		{SipHost: "pbx", SipUser: "6099", Numbers: []string{"101"}},
		{SipHost: "pbx", SipUser: "6099", SipPassword: "x"},
		{SipHost: "pbx", SipUser: "6099", SipPassword: "x", Numbers: []string{"101@evil"}},
		{SipHost: "pbx", SipUser: "6099", SipPassword: "x", Numbers: []string{"101"}, RingSec: 300},
		{SipHost: "pbx", SipUser: "6099", SipPassword: "x", Numbers: []string{"101"}, Rounds: 9},
	}
	for i, b := range bad {
		if err := b.Validate("voice"); err == nil {
			t.Fatalf("bad config %d accepted", i)
		}
	}

	// editing without re-entering the password keeps the stored one
	edit := Config{SipHost: "pbx", SipUser: "6099", Numbers: []string{"101"}}
	edit.MergeSecrets(c)
	if edit.SipPassword != "p@ss" || edit.Validate("voice") != nil {
		t.Fatal("stored password not kept")
	}
	// switching away from voice drops the SIP secret
	c2 := c
	c2.URL = "https://hooks.local/x"
	if err := c2.Validate("webhook"); err != nil || c2.SipPassword != "" || c2.Numbers != nil {
		t.Fatal("voice fields not cleared for another kind")
	}
}

func TestMergeVoice(t *testing.T) {
	ch := channel{id: 7, kind: "voice"}
	m := mergeVoice([]outgoing{
		{ch: ch, kind: "opened", ids: []int64{1}, msg: Message{Text: "A"}},
		{ch: ch, kind: "opened", ids: []int64{2, 1}, msg: Message{Text: "B"}},
	})
	if len(m.ids) != 2 || m.kind != "digest" || !strings.Contains(m.msg.Text, "A") || !strings.Contains(m.msg.Text, "B") {
		t.Fatalf("%+v", m)
	}
}
