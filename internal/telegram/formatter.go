package telegram

import (
	"regexp"
	"strings"
)

var (
	reBR         = regexp.MustCompile(`(?i)<br\s*/?>`)
	reBlockClose = regexp.MustCompile(`(?i)</(p|div|li|h[1-6]|pre|tr)\s*>`)
	reLiOpen     = regexp.MustCompile(`(?i)<li[^>]*>`)
	reTag        = regexp.MustCompile(`</?[a-zA-Z][^<>]*>`)
	reCodeBlock  = regexp.MustCompile("(?s)```[^\\n`]*\\n?(.*?)```")
	reCode       = regexp.MustCompile("`([^`\\n]+)`")
	reImage      = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)[^)]*\)`)
	reLink       = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)[^)]*\)`)
	reHeader     = regexp.MustCompile(`(?m)^[ \t]{0,3}#{1,6}[ \t]+(.+?)[ \t#]*$`)
	reHRLine     = regexp.MustCompile(`(?m)^[ \t]*([-*_]\s*){3,}$`)
	reBold       = regexp.MustCompile(`\*\*(.+?)\*\*`)
	reBoldU      = regexp.MustCompile(`__(.+?)__`)
	reItalicStar = regexp.MustCompile(`(^|[^*\w])\*([^*\s][^*\n]*?)\*($|[^*\w])`)
	reBullet     = regexp.MustCompile(`(?m)^([ \t]*)[*+][ \t]+`)
	reManyNL     = regexp.MustCompile(`\n{3,}`)

	entityReplacer = strings.NewReplacer(
		"&lt;", "<", "&gt;", ">", "&quot;", "\"", "&#39;", "'", "&apos;", "'", "&nbsp;", " ",
		"&amp;", "&",
	)
)

// SanitizeText converts HTML and Markdown (as produced by the LLM or by fixed
// texts) into readable plain text for Telegram: tags are removed, entities
// decoded, <br> and </p> become newlines, and Markdown markup is stripped.
func SanitizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")

	// Markdown first, while angle brackets are still literal text.
	s = reCodeBlock.ReplaceAllString(s, "$1")
	s = reCode.ReplaceAllString(s, "$1")
	s = reImage.ReplaceAllString(s, "$1 ($2)")
	s = reLink.ReplaceAllString(s, "$1 ($2)")
	s = reHeader.ReplaceAllString(s, "$1")
	s = reHRLine.ReplaceAllString(s, "")
	s = reBold.ReplaceAllString(s, "$1")
	s = reBoldU.ReplaceAllString(s, "$1")
	s = reItalicStar.ReplaceAllString(s, "$1$2$3")
	s = reBullet.ReplaceAllString(s, "$1- ")

	// HTML: entities may hide tags (&lt;b&gt;), so decode once, strip, decode again.
	s = entityReplacer.Replace(s)
	s = reBR.ReplaceAllString(s, "\n")
	s = reBlockClose.ReplaceAllString(s, "\n")
	s = reLiOpen.ReplaceAllString(s, "- ")
	s = reTag.ReplaceAllString(s, "")

	s = reManyNL.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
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
