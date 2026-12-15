package handlers

import (
	"testing"

	"flatnasgo-backend/books"
)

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

func TestShelfBooks(t *testing.T) {
	book := func(id string) books.Book { return books.Book{ID: id} }
	reading := []books.Book{book("b"), book("a")}
	recent := []books.Book{book("a"), book("c"), book("d"), book("e"), book("f"), book("g")}

	got := shelfBooks(reading, recent)
	want := []string{"b", "a", "c", "d", "e", "f"}
	if len(got) != len(want) {
		t.Fatalf("shelfBooks() returned %d books, want %d: %+v", len(got), len(want), got)
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("shelfBooks()[%d].ID = %q, want %q", i, got[i].ID, id)
		}
	}

	manyReading := []books.Book{book("1"), book("2"), book("3"), book("4"), book("5"), book("6"), book("7")}
	if got := shelfBooks(manyReading, recent); len(got) != booksShelfLimit || got[0].ID != "1" || got[5].ID != "6" {
		t.Errorf("shelfBooks() with %d reading books = %+v, want first six reading books", len(manyReading), got)
	}
}
