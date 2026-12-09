// Package textfix changes dictated text as the user asked: filler words
// out, and their own replacements in.
package textfix

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fillers in English are words of their own; in Chinese they stand
// between punctuation, as 嗯 and 呃 do, while 额 inside a word (金额) is
// no filler.
var (
	latinFiller = regexp.MustCompile(`(?i)(^|[\s,.!?;:])(?:u+m+|u+h+m*|e+r+m+|e+r+|h+m+|m+h*m+)(?:[,.!?;:…]+|\s|$)`)
	cjkFiller   = regexp.MustCompile(`(^|[\s，。！？；：、,.!?])(?:嗯+|呃+|额+)(?:[，。！？；：、…,.!?]+|$)`)
	spaces      = regexp.MustCompile(` {2,}`)
)

// RemoveFillers takes out "um", "uh", "嗯" and the like, with the comma
// that follows them.
func RemoveFillers(s string) string {
	for {
		t := latinFiller.ReplaceAllString(s, "$1")
		t = cjkFiller.ReplaceAllString(t, "$1")
		if t == s {
			break
		}
		s = t
	}
	s = spaces.ReplaceAllString(strings.TrimSpace(s), " ")
	s = strings.NewReplacer(" ,", ",", " .", ".", " ?", "?", " !", "!").Replace(s)
	return capitalize(s)
}

// capitalize gives each sentence a capital first letter again, as one
// that began with a filler had it on the filler.
func capitalize(s string) string {
	b := []rune(s)
	start := true
	for i, r := range b {
		switch {
		case strings.ContainsRune(".!?。！？", r):
			start = true
		case unicode.IsLetter(r):
			if start {
				b[i] = unicode.ToUpper(r)
			}
			start = false
		case !unicode.IsSpace(r):
			start = false
		}
	}
	return string(b)
}

// Replacement turns what the model wrote for something said into what the
// user wants typed.
type Replacement struct {
	Heard string `json:"heard"`
	Typed string `json:"typed"`
}

// Replace makes the replacements in s, ignoring case. Heard text that
// starts or ends with a letter or digit matches whole words only.
func Replace(s string, rs []Replacement) string {
	for _, r := range rs {
		heard := strings.TrimSpace(r.Heard)
		if heard == "" {
			continue
		}
		pat := regexp.QuoteMeta(heard)
		if first, _ := utf8.DecodeRuneInString(heard); word(first) {
			pat = `\b` + pat
		}
		if last, _ := utf8.DecodeLastRuneInString(heard); word(last) {
			pat += `\b`
		}
		re := regexp.MustCompile("(?i)" + pat)
		s = re.ReplaceAllLiteralString(s, r.Typed)
	}
	return s
}

// word says r is a letter or digit of a script that puts spaces between
// words, where \b finds the edges of words.
func word(r rune) bool {
	return r < unicode.MaxLatin1 && (unicode.IsLetter(r) || unicode.IsDigit(r)) ||
		unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic)
}
