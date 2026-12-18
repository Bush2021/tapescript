// Package hanzi writes Chinese text in Simplified or Traditional
// characters, with the dictionaries of OpenCC (in data, under its
// LICENSE).
package hanzi

import (
	"bufio"
	"embed"
	"strings"
	"sync"
	"unicode/utf8"
)

//go:embed data/*.txt
var data embed.FS

// table maps phrases and characters to their other form; at each place
// in a text the longest phrase it has wins.
type table struct {
	m       map[string]string
	longest int // in runes
}

func load(files ...string) *table {
	t := &table{m: map[string]string{}}
	for _, name := range files {
		f, err := data.Open("data/" + name)
		if err != nil {
			panic(err)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if line == "" || line[0] == '#' {
				continue
			}
			key, values, ok := strings.Cut(line, "\t")
			if !ok {
				continue
			}
			// The first of the values is the usual one.
			value, _, _ := strings.Cut(values, " ")
			if _, seen := t.m[key]; !seen {
				t.m[key] = value
				t.longest = max(t.longest, utf8.RuneCountInString(key))
			}
		}
		if err := sc.Err(); err != nil {
			panic(err)
		}
		f.Close()
	}
	return t
}

func (t *table) convert(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		n := min(t.longest, len(rs)-i)
		for ; n > 0; n-- {
			if v, ok := t.m[string(rs[i:i+n])]; ok {
				b.WriteString(v)
				break
			}
		}
		if n == 0 {
			b.WriteRune(rs[i])
			n = 1
		}
		i += n
	}
	return b.String()
}

var (
	// Phrases come first: they hold the characters that convert one way
	// in some words and another in others.
	toTraditional = sync.OnceValues(func() (*table, *table) {
		return load("STPhrases.txt", "STCharacters.txt"), load("TWVariants.txt")
	})
	toSimplified = sync.OnceValue(func() *table { return load("TSPhrases.txt", "TSCharacters.txt") })
)

// Traditional writes s in Traditional characters, as Taiwan writes them.
func Traditional(s string) string {
	st, tw := toTraditional()
	return tw.convert(st.convert(s))
}

// Simplified writes s in Simplified characters.
func Simplified(s string) string { return toSimplified().convert(s) }
