package leadparse

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	rePhone = regexp.MustCompile(`(?i)(?:\+?86[\s-]*)?(1[3-9]\d{9})`)
	reName  = regexp.MustCompile(`(?i)(?:我叫|我是|姓名是|名字是|姓名[:：]|名字[:：]|叫我)\s*([^\s，,。.!！？?]{2,16})`)
	reAddr  = regexp.MustCompile(`(?i)(?:地址|住址|现住|住在)[:：]?\s*(.+)`)
)

// Fields holds contact bits extracted from free-form chat text.
type Fields struct {
	Name    string
	Phone   string
	Address string
}

// Extract pulls phone / name / address cues from a user message.
func Extract(text string) (Fields, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Fields{}, false
	}
	var out Fields
	if m := rePhone.FindStringSubmatch(text); len(m) > 1 {
		out.Phone = m[1]
	}
	if m := reName.FindStringSubmatch(text); len(m) > 1 {
		name := sanitizeName(m[1])
		if name != "" {
			out.Name = name
		}
	}
	if m := reAddr.FindStringSubmatch(text); len(m) > 1 {
		addr := strings.TrimSpace(m[1])
		addr = strings.TrimRight(addr, "。.!！？? ")
		if len([]rune(addr)) >= 4 {
			out.Address = addr
		}
	}
	// Bare message that is only a phone number.
	if out.Phone == "" {
		digits := onlyDigits(text)
		if len(digits) == 11 && digits[0] == '1' && digits[1] >= '3' && digits[1] <= '9' {
			out.Phone = digits
		}
	}
	// Bare Chinese name (2-4 Han chars) when message is short and nothing else matched.
	if out.Name == "" && out.Phone == "" && out.Address == "" {
		runes := []rune(strings.TrimSpace(text))
		if len(runes) >= 2 && len(runes) <= 4 && allHan(runes) && !isNoiseName(string(runes)) {
			out.Name = string(runes)
		}
	}
	if out.Name == "" && out.Phone == "" && out.Address == "" {
		return Fields{}, false
	}
	return out, true
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func allHan(runes []rune) bool {
	for _, r := range runes {
		if !unicode.Is(unicode.Han, r) {
			return false
		}
	}
	return true
}

func sanitizeName(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "，,。.!！？?：:")
	runes := []rune(raw)
	if len(runes) < 2 || len(runes) > 16 {
		return ""
	}
	if isNoiseName(raw) {
		return ""
	}
	// Reject if looks like a phone or sentence fragment.
	if rePhone.MatchString(raw) {
		return ""
	}
	return raw
}

func isNoiseName(s string) bool {
	switch s {
	case "你好", "您好", "在吗", "人工", "客服", "转人工", "谢谢", "好的", "可以",
		"退款", "发票", "订单", "帮忙", "请问", "怎么", "什么", "一下", "你好啊":
		return true
	default:
		return false
	}
}
