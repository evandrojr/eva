package telegram

import "strings"

// MaskToken shows only first 6 + last 4 chars of a bot token.
// "123456:ABCDEFGHIJKlmnop" → "123456:••••••••••••lmnop"
func MaskToken(token string) string {
	if len(token) <= 10 {
		return strings.Repeat("•", len(token))
	}
	visible := 6
	suffix := 4
	masked := token[:visible] + strings.Repeat("•", len(token)-visible-suffix) + token[len(token)-suffix:]
	return masked
}

// FormatForTelegram converts basic markdown to Telegram HTML.
// Telegram supports <b>, <i>, <code>, <pre> in HTML mode.
func FormatForTelegram(text string) string {
	// Bold: **text** or __text__
	text = replacePairs(text, "**", "<b>", "</b>")
	text = replacePairs(text, "__", "<b>", "</b>")
	// Italic: *text* or _text_
	text = replacePairs(text, "*", "<i>", "</i>")
	// Inline code: `text`
	text = replacePairs(text, "`", "<code>", "</code>")
	// Escape < and > that aren't our tags
	// (simplified — for production use a proper HTML escaper)
	return text
}

func replacePairs(s, delim, open, close string) string {
	count := 0
	result := ""
	for {
		idx := strings.Index(s, delim)
		if idx == -1 {
			result += s
			break
		}
		result += s[:idx]
		if count%2 == 0 {
			result += open
		} else {
			result += close
		}
		count++
		s = s[idx+len(delim):]
	}
	return result
}
