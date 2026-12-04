package core

import "strings"

type Chat struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Username  string `json:"username"`
	Deleted   bool   `json:"deleted"`
	Scam      bool   `json:"scam"`
	Fake      bool   `json:"fake"`
	Contact   bool   `json:"contact"`
	Pinned    bool   `json:"pinned"`
	Bot       bool   `json:"bot"`
	Self      bool   `json:"self"`
	Archived  bool   `json:"archived"`
	Protected bool   `json:"protected"`
	Category  string `json:"category"`
	Reason    string `json:"reason"`
}

var suspectKeywords = []string{
	"free usdt",
	"guaranteed profit",
	"airdrop",
	"việc nhẹ lương cao",
	"nạp tiền nhận thưởng",
	"cờ bạc",
	"tài xỉu",
	"xóc đĩa",
	"bắn cá",
	"nổ hũ",
	"lô đề",
	"cá độ",
	"casino",
	"baccarat",
	"nhà cái",
	"freebet",
	"nạp tiền",
	"rút tiền",
	"nạp rút",
	"tặng code",
	"khuyến mãi nạp",
	"nạp đầu",
	"hoa hồng nạp",
}

func DefaultSuspectKeywords() []string {
	out := make([]string, len(suspectKeywords))
	copy(out, suspectKeywords)
	return out
}

func Classify(c Chat, last string) Chat {
	return ClassifyMessages(c, []string{last})
}

func ClassifyMessages(c Chat, texts []string) Chat {
	return ClassifyMessagesWithKeywords(c, texts, suspectKeywords)
}

func ClassifyMessagesWithKeywords(c Chat, texts []string, keywords []string) Chat {
	c.Category = "normal"
	c.Reason = ""
	if c.Protected || c.Pinned || c.Bot || c.Self {
		c.Category = "protected"
		return c
	}
	if c.Deleted {
		c.Category = "deleted"
		c.Reason = "Telegram deleted flag"
	} else if c.Scam || c.Fake {
		c.Category = "spam"
		c.Reason = "Telegram scam/fake flag"
	} else if !c.Contact {
		for _, text := range texts {
			lower := strings.ToLower(text)
			for _, k := range keywords {
				kw := strings.ToLower(strings.TrimSpace(k))
				if kw != "" && strings.Contains(lower, kw) {
					c.Category = "suspect"
					c.Reason = "Keyword: " + kw
					return c
				}
			}
		}
	}
	return c
}
func Eligible(c Chat) bool {
	return !c.Protected && !c.Pinned && !c.Bot && !c.Self && (c.Category == "deleted" || c.Category == "spam" || c.Category == "suspect" || c.Category == "normal")
}
