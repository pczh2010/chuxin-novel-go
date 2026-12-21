package main

import "testing"

func TestStripSpacePlaceholders(t *testing.T) {
	cases := []struct{ in, want string }{
		{"&bp&bp&bp&bp他推开门。", "他推开门。"},
		{"&nbsp;&nbsp;&nbsp;&nbsp;他推开门。", "他推开门。"},
		{"&amp;nbsp;&amp;nbsp;他推开门。", "他推开门。"},
		{"&#160;&#xa0;他推开门。", "他推开门。"},
		{"&ensp;&emsp;他推开门。", "他推开门。"},
		{"正文&bp中间", "正文中间"},
		{"https://example.com/?a=1&bp=2", "https://example.com/?a=1&bp=2"},
		{"AT&T 与 bp 公司", "AT&T 与 bp 公司"},
		{"普通正文，没有残留。", "普通正文，没有残留。"},
	}
	for _, c := range cases {
		if got := stripSpacePlaceholders(c.in); got != c.want {
			t.Errorf("stripSpacePlaceholders(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
