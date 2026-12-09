package hanzi

import "testing"

func TestConvert(t *testing.T) {
	for in, want := range map[string]string{
		"头发和发展都要注意，后来我们吃面。": "頭髮和發展都要注意，後來我們吃麵。",
		"English stays.": "English stays.",
	} {
		if got := Traditional(in); got != want {
			t.Errorf("Traditional(%q) = %q, want %q", in, got, want)
		}
		if got := Simplified(want); got != in {
			t.Errorf("Simplified(%q) = %q, want %q", want, got, in)
		}
	}
}
