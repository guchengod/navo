package handlers

import "testing"

func TestParseByteRange(t *testing.T) {
	const size = int64(1000)
	cases := []struct {
		header    string
		wantStart int64
		wantEnd   int64
		wantOK    bool
	}{
		{"bytes=0-99", 0, 99, true},
		{"bytes=100-", 100, 999, true},
		{"bytes=-50", 950, 999, true},
		{"bytes=0-5000", 0, 999, true},
		{"bytes=990-1000", 990, 999, true},
		{"bytes=1000-", 0, 0, false},
		{"bytes=abc-def", 0, 0, false},
		{"items=0-10", 0, 0, false},
		{"bytes=0-1,5-9", 0, 1, true},
		{"", 0, 0, false},
	}
	for _, c := range cases {
		start, end, ok := parseByteRange(c.header, size)
		if ok != c.wantOK || (ok && (start != c.wantStart || end != c.wantEnd)) {
			t.Errorf("parseByteRange(%q) = (%d,%d,%v), want (%d,%d,%v)",
				c.header, start, end, ok, c.wantStart, c.wantEnd, c.wantOK)
		}
	}
}

func TestSanitizeUploadName(t *testing.T) {
	cases := map[string]string{
		"网格与秩序.epub":            "网格与秩序.epub",
		"../../etc/passwd.epub": "passwd.epub",
		`bad:name?.epub`:        "bad-name-.epub",
	}
	for in, want := range cases {
		if got := sanitizeUploadName(in); got != want {
			t.Errorf("sanitizeUploadName(%q) = %q, want %q", in, got, want)
		}
	}
}
