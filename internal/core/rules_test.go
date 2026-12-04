package core

import "testing"

func TestRules(t *testing.T) {
	for _, v := range []struct {
		c          Chat
		text, want string
	}{{Chat{Deleted: true}, "", "deleted"}, {Chat{Scam: true}, "", "spam"}, {Chat{Fake: true, Pinned: true}, "", "protected"}, {Chat{Contact: true}, "free usdt", "normal"}, {Chat{}, "free usdt", "suspect"}, {Chat{}, "hello", "normal"}, {Chat{Deleted: true, Protected: true}, "", "protected"}} {
		if got := Classify(v.c, v.text); got.Category != v.want {
			t.Errorf("got %s want %s", got.Category, v.want)
		}
	}
	// Multi-message classification for gambling & top-up keywords.
	if got := ClassifyMessages(Chat{}, []string{"xin chào", "link nạp tiền nhận thưởng tài xỉu"}); got.Category != "suspect" {
		t.Errorf("expected suspect for gambling/topup message, got %s", got.Category)
	}
	if got := ClassifyMessages(Chat{Contact: true}, []string{"tài xỉu", "nạp tiền"}); got.Category != "normal" {
		t.Errorf("expected normal for contact, got %s", got.Category)
	}
	if !Eligible(Chat{Category: "normal"}) {
		t.Errorf("expected normal non-protected chat to be eligible for explicit deletion")
	}
	if Eligible(Chat{Category: "normal", Pinned: true}) || Eligible(Chat{Category: "protected", Protected: true}) {
		t.Errorf("expected pinned/protected chat to never be eligible")
	}
}
