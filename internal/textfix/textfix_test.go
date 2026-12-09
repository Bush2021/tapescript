package textfix

import "testing"

func TestRemoveFillers(t *testing.T) {
	for in, want := range map[string]string{
		"Um, so we start at seven.":          "So we start at seven.",
		"We, uh, start at seven. Uhm, okay.": "We, start at seven. Okay.",
		"I think, hmm, yes":                  "I think, yes",
		"Umbrella and summer stay.":          "Umbrella and summer stay.",
		"嗯，我们明天上课。呃，七点。":                     "我们明天上课。七点。",
		"这笔金额不对，额，再算一下。":                     "这笔金额不对，再算一下。",
		"嗯嗯。": "",
	} {
		if got := RemoveFillers(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestReplace(t *testing.T) {
	rs := []Replacement{
		{"cloud code", "Claude Code"},
		{"my email", "me@example.com"},
		{"小样", "小杨"},
		{"", "nothing"},
	}
	for in, want := range map[string]string{
		"Open Cloud Code now.": "Open Claude Code now.",
		"Send it to my email.": "Send it to me@example.com.",
		"cloud coder stays":    "cloud coder stays",
		"请把作业发给小样。":            "请把作业发给小杨。",
	} {
		if got := Replace(in, rs); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
