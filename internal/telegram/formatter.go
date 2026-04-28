package telegram

import (
	"regexp"
	"strings"
)

var (
	reBold      = regexp.MustCompile(`\*\*(.+?)\*\*`)
	reItalicU   = regexp.MustCompile(`__(.+?)__`)
	reItalicStar = regexp.MustCompile(`\*(.+?)\*`)
	reCode      = regexp.MustCompile("`([^`\n]+)`")
	reCodeBlock = regexp.MustCompile("(?s)```[a-z]*\n?(.*?)```")
	reHeader    = regexp.MustCompile(`(?m)^#{1,3}\s+(.+)$`)
	reHRLine    = regexp.MustCompile(`(?m)^[-─]{3,}$`)
)

// FormatForTelegram converts markdown to Telegram HTML.
func FormatForTelegram(text string) string {
	// Code blocks first (before inline code eats backticks)
	text = reCodeBlock.ReplaceAllStringFunc(text, func(m string) string {
		inner := reCodeBlock.FindStringSubmatch(m)
		if len(inner) < 2 {
			return m
		}
		return "<pre>" + escapeHTML(strings.TrimSpace(inner[1])) + "</pre>"
	})
	// Inline code
	text = reCode.ReplaceAllStringFunc(text, func(m string) string {
		inner := reCode.FindStringSubmatch(m)
		if len(inner) < 2 {
			return m
		}
		return "<code>" + escapeHTML(inner[1]) + "</code>"
	})
	// Headers → bold
	text = reHeader.ReplaceAllString(text, "<b>$1</b>")
	// Bold
	text = reBold.ReplaceAllString(text, "<b>$1</b>")
	// Bold underline
	text = reItalicU.ReplaceAllString(text, "<b>$1</b>")
	// Italic (only if not already replaced by bold)
	text = reItalicStar.ReplaceAllString(text, "<i>$1</i>")
	// Horizontal rules → blank line
	text = reHRLine.ReplaceAllString(text, "")
	return text
}

// escapeHTML escapes HTML special chars inside code blocks.
func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// MaskToken shows first 6 + last 4 chars of a bot token.
func MaskToken(token string) string {
	if len(token) <= 10 {
		return strings.Repeat("•", len(token))
	}
	visible := 6
	suffix := 4
	return token[:visible] + strings.Repeat("•", len(token)-visible-suffix) + token[len(token)-suffix:]
}
