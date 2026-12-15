package books

import (
	"strings"
	"testing"
)

// Regression: some converted EPUBs use a self-closing <head/> with no end
// tag. Latching inHead on it swallowed every chapter body, so the reader
// showed empty tags and no text (《凡人修仙传仙界篇》on host 50).
func TestSanitizeXHTMLSelfClosingHead(t *testing.T) {
	rewrite := func(kind, ref string) string { return ref }
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "self-closing head",
			src:  `<html><head/><body><p>仙界篇外传一</p><p>韩立飞升</p></body></html>`,
			want: []string{"仙界篇外传一", "韩立飞升"},
		},
		{
			name: "unclosed head",
			src:  `<html><head><title>第一章</title><body><p>正文开始</p></body></html>`,
			want: []string{"正文开始"},
		},
		{
			name: "normal head",
			src:  `<html><head><title>t</title></head><body><p>normal body</p></body></html>`,
			want: []string{"normal body"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := sanitizeXHTML([]byte(tc.src), rewrite)
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("body missing %q:\n%s", want, body)
				}
			}
		})
	}
}
