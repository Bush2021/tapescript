package transcript

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"time"
)

var spoken = []Cue{
	{ms(0), ms(2000), "Hello there."},
	{ms(2100), ms(4000), "How are you?"},
	{ms(7000), ms(9000), "After a pause, \"quoted\" & <b>."},
	{time.Hour + ms(1000), time.Hour + ms(2000), "一小时后。"},
}

func TestParagraphs(t *testing.T) {
	got := paragraphs(spoken)
	want := []paragraph{
		{0, "Hello there. How are you?"},
		{ms(7000), "After a pause, \"quoted\" & <b>."},
		{time.Hour + ms(1000), "一小时后。"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("paragraph %d: got %q, want %q", i, got[i], want[i])
		}
	}
	var long []Cue
	for i := range 60 {
		long = append(long, Cue{ms(i * 1000), ms(i*1000 + 900), "Ten words or so to fill up the paragraph."})
	}
	if n := len(paragraphs(long)); n < 2 {
		t.Errorf("%d paragraphs from a long run, want it split", n)
	}
	if got := clock(time.Hour + ms(62000)); got != "1:01:02" {
		t.Errorf("clock: %s", got)
	}
}

func TestDOCX(t *testing.T) {
	body := docx("Talk & notes", paragraphs(spoken))
	z, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	var document string
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(r)
		d := xml.NewDecoder(bytes.NewReader(data))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
		if f.Name == "word/document.xml" {
			document = string(data)
		}
	}
	for _, s := range []string{"Talk &amp; notes", "&#34;quoted&#34; &amp; &lt;b&gt;", "1:00:01", "一小时后。"} {
		if !strings.Contains(document, s) {
			t.Errorf("document has no %q", s)
		}
	}
}

func TestHTML(t *testing.T) {
	got := page("a<b", paragraphs(spoken))
	for _, s := range []string{"<title>a&lt;b</title>", "<time>0:07</time>After a pause, &#34;quoted&#34; &amp; &lt;b&gt;.</p>"} {
		if !strings.Contains(got, s) {
			t.Errorf("page has no %q", s)
		}
	}
}

func TestJSON(t *testing.T) {
	var got []struct {
		Start, End float64
		Text       string
	}
	if err := json.Unmarshal([]byte(segments(spoken)), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[1].Start != 2.1 || got[1].End != 4 || got[3].Text != "一小时后。" {
		t.Errorf("got %+v", got)
	}
}

func TestCSV(t *testing.T) {
	got := table(spoken[1:3])
	want := "\xef\xbb\xbfstart,end,text\n00:00:02.100,00:00:04.000,How are you?\n00:00:07.000,00:00:09.000,\"After a pause, \"\"quoted\"\" & <b>.\"\n"
	if got != want {
		t.Errorf("got %q", got)
	}
}
