package php

import (
	"strings"
	"testing"

	"github.com/shyim/go-phplint/internal/token"
	"github.com/shyim/go-phplint/internal/version"
)

func TestGeneratedParserSettings(t *testing.T) {
	if yyInitialStackSize < 128 {
		t.Fatalf("parser stack starts at %d entries", yyInitialStackSize)
	}
	if !yyErrorVerbose {
		t.Fatal("syntax errors are not verbose")
	}
}

func TestKeywordBucketsMatchTextLength(t *testing.T) {
	for length, words := range keywordsByLen {
		for _, word := range words {
			if len(word.text) != length {
				t.Fatalf("keyword %q is in the length %d bucket", word.text, length)
			}
		}
	}
}

func TestIdentifierTokenMatchesKeywordTable(t *testing.T) {
	versions := []*version.Version{
		{Major: 7, Minor: 2},
		{Major: 7, Minor: 4},
		{Major: 8, Minor: 0},
		{Major: 8, Minor: 6},
	}
	for _, v := range versions {
		for _, words := range keywordsByLen {
			for _, kw := range words {
				want := kw.id
				if kw.gated && !v.AtLeast(kw.major, kw.minor) {
					want = token.T_STRING
				}
				for _, spelling := range []string{kw.text, strings.ToUpper(kw.text)} {
					lex := &Lexer{
						data:       []byte(spelling),
						phpVersion: v,
						ts:         0,
						te:         len(spelling),
						pe:         len(spelling),
					}
					if got := lex.identifierToken(); got != want {
						t.Fatalf("PHP %d.%d %q: got %v, want %v", v.Major, v.Minor, spelling, got, want)
					}
				}
			}
		}
	}
}

func TestLiteralFitsInt(t *testing.T) {
	if !literalFitsInt([]byte("1_000"), 10) {
		t.Fatal("1_000 should fit")
	}
	if literalFitsInt([]byte("9223372036854775808"), 10) {
		t.Fatal("2^63 should not fit in a signed int")
	}
	if !literalFitsInt([]byte("9223372036854775807"), 10) {
		t.Fatal("max int64 should fit")
	}
	if literalFitsInt([]byte("8"), 8) {
		t.Fatal("digit 8 is not octal")
	}
}
