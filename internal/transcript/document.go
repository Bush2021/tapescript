package transcript

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"
)

// paragraph is text to read, said from Start on.
type paragraph struct {
	Start time.Duration
	Text  string
}

// A paragraph ends at a pause of paragraphGap, or at the first sentence's
// end past paragraphWidth columns, and at maxParagraph columns whatever
// the punctuation.
const (
	paragraphGap   = 2 * time.Second
	paragraphWidth = 400
	maxParagraph   = 1200
)

// paragraphs joins subtitles into paragraphs, for the formats people read
// rather than watch.
func paragraphs(cs []Cue) []paragraph {
	var out []paragraph
	for i, c := range cs {
		if i > 0 {
			p := &out[len(out)-1]
			last, _ := utf8.DecodeLastRuneInString(p.Text)
			ended := strings.ContainsRune(".?!。？！", last)
			if c.Start-cs[i-1].End < paragraphGap && !(ended && width(p.Text) >= paragraphWidth) && width(p.Text) < maxParagraph {
				p.Text = join(p.Text, c.Text)
				continue
			}
		}
		out = append(out, paragraph{Start: c.Start, Text: c.Text})
	}
	return out
}

// clock writes d as a player shows it: 1:02 or 1:02:03.
func clock(d time.Duration) string {
	sec := int(d / time.Second)
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func page(title string, ps []paragraph) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
body { font: 16px/1.6 system-ui, sans-serif; max-width: 42em; margin: 2em auto; padding: 0 1em; color: #1a1c1f; background: #fff; }
time { display: block; font-size: 13px; color: #6e6e6e; }
p { margin: 0 0 1.2em; }
@media (prefers-color-scheme: dark) { body { color: #ececec; background: #181818; } time { color: #a3a3a3; } }
</style>
</head>
<body>
<h1>%[1]s</h1>
`, html.EscapeString(title))
	for _, p := range ps {
		fmt.Fprintf(&b, "<p><time>%s</time>%s</p>\n", clock(p.Start), html.EscapeString(p.Text))
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// segments writes the subtitles as JSON, times in seconds.
func segments(cs []Cue) string {
	type segment struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
		Text  string  `json:"text"`
	}
	out := make([]segment, len(cs))
	for i, c := range cs {
		out[i] = segment{seconds(c.Start), seconds(c.End), c.Text}
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	return string(data) + "\n"
}

// seconds gives d in seconds to the millisecond, without the noise of
// binary fractions: 2.28 rather than 2.2800000000000002.
func seconds(d time.Duration) float64 { return float64(d.Milliseconds()) / 1000 }

// table writes the subtitles as CSV. It starts with a byte order mark, as
// Excel reads a file without one in the system's code page.
func table(cs []Cue) string {
	var b strings.Builder
	b.WriteString("\xef\xbb\xbf")
	w := csv.NewWriter(&b)
	w.Write([]string{"start", "end", "text"})
	for _, c := range cs {
		w.Write([]string{stamp(c.Start, '.'), stamp(c.End, '.'), c.Text})
	}
	w.Flush()
	return b.String()
}

// docx writes a Word document: the title, then each paragraph under its
// time.
func docx(title string, ps []paragraph) string {
	var doc bytes.Buffer
	doc.WriteString(xml.Header)
	doc.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	run := func(props, text string) {
		doc.WriteString("<w:r>")
		if props != "" {
			doc.WriteString("<w:rPr>" + props + "</w:rPr>")
		}
		doc.WriteString(`<w:t xml:space="preserve">`)
		xml.EscapeText(&doc, []byte(text))
		doc.WriteString("</w:t></w:r>")
	}
	doc.WriteString(`<w:p><w:pPr><w:spacing w:after="240"/></w:pPr>`)
	run(`<w:b/><w:sz w:val="36"/>`, title)
	doc.WriteString("</w:p>")
	for _, p := range ps {
		// keepNext holds the time on the page of its paragraph.
		doc.WriteString(`<w:p><w:pPr><w:keepNext/><w:spacing w:after="0"/></w:pPr>`)
		run(`<w:color w:val="6E6E6E"/><w:sz w:val="18"/>`, clock(p.Start))
		doc.WriteString("</w:p><w:p>")
		run("", p.Text)
		doc.WriteString("</w:p>")
	}
	doc.WriteString("<w:sectPr/></w:body></w:document>")

	parts := []struct{ name, body string }{
		{"[Content_Types].xml", xml.Header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
			`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
			`</Types>`},
		{"_rels/.rels", xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
			`</Relationships>`},
		{"word/_rels/document.xml.rels", xml.Header + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`</Relationships>`},
		// Without styles Word sets the text in 10 pt Times New Roman: Arial
		// at 11 pt is on every machine, with 1.15 lines and room between
		// paragraphs.
		{"word/styles.xml", xml.Header + `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:docDefaults>` +
			`<w:rPrDefault><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:cs="Arial"/><w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr></w:rPrDefault>` +
			`<w:pPrDefault><w:pPr><w:spacing w:after="200" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault>` +
			`</w:docDefaults></w:styles>`},
		{"word/document.xml", doc.String()},
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, p := range parts {
		w, _ := z.Create(p.name)
		w.Write([]byte(p.body))
	}
	z.Close()
	return b.String()
}
