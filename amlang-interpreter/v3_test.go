package main

import (
	"bytes"
	"reflect"
	"testing"
)

func TestV3Tokens(t *testing.T) {
	t.Run("NOT, not-equal, and AND", func(t *testing.T) {
		got, err := lex([]byte("!x!=false && true"))
		if err != nil {
			t.Fatal(err)
		}

		want := []Token{
			{Kind: NOT, Text: "!", Line: 1, Column: 1},
			{Kind: IDENTIFIER, Text: "x", Line: 1, Column: 2},
			{Kind: NOT_EQUAL, Text: "!=", Line: 1, Column: 3},
			{Kind: FALSE, Text: "false", Line: 1, Column: 5},
			{Kind: AND, Text: "&&", Line: 1, Column: 11},
			{Kind: TRUE, Text: "true", Line: 1, Column: 14},
			{Kind: EOF, Line: 1, Column: 18},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got  %+v\nwant %+v", got, want)
		}
	})

	t.Run("OR after CRLF and tab", func(t *testing.T) {
		got, err := lex([]byte("\r\n\t||!false"))
		if err != nil {
			t.Fatal(err)
		}

		want := []Token{
			{Kind: OR, Text: "||", Line: 2, Column: 2},
			{Kind: NOT, Text: "!", Line: 2, Column: 4},
			{Kind: FALSE, Text: "false", Line: 2, Column: 5},
			{Kind: EOF, Line: 2, Column: 10},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got  %+v\nwant %+v", got, want)
		}
	})

	for _, tc := range []struct {
		source  string
		wantErr string
	}{
		{"&", "1:1: unexpected character '&'"},
		{"|", "1:1: unexpected character '|'"},
		{"& &", "1:1: unexpected character '&'"},
		{"| |", "1:1: unexpected character '|'"},
		{"&&&", "1:3: unexpected character '&'"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			got, err := lex([]byte(tc.source))
			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("got error %v, want %q", err, tc.wantErr)
			}
			if got != nil {
				t.Fatalf("got tokens %+v, want nil on lexer error", got)
			}
		})
	}
}
func TestV3Not(t *testing.T) {
	for _, tc := range []struct {
		source  string
		wantOut string
		wantErr string
	}{
		{source: "print !false;", wantOut: "true\n"},
		{source: "print !!false;", wantOut: "false\n"},
		{source: "print !(2==3);", wantOut: "true\n"},
		{source: "print -5/2;", wantOut: "-2\n"},
		{source: "print !1;", wantErr: "1:7: ! requires a Boolean"},
		{source: "print !missing;", wantErr: "1:8: undefined name missing"},
		{source: "print -true;", wantErr: "1:7: - requires an integer"},
		{source: "print !;", wantErr: "1:8: expected expression"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			var out bytes.Buffer
			err := runSource([]byte(tc.source), &out)

			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("got error %v, want %q", err, tc.wantErr)
			}

			if got := out.String(); got != tc.wantOut {
				t.Fatalf("got stdout %q, want %q", got, tc.wantOut)
			}
		})
	}

	t.Run("nested unary AST", func(t *testing.T) {
		tokens, err := lex([]byte("print !!false;"))
		if err != nil {
			t.Fatal(err)
		}
		stmts, err := NewParser(tokens).Parse()
		if err != nil {
			t.Fatal(err)
		}
		if len(stmts) != 1 {
			t.Fatalf("got %d statements, want 1", len(stmts))
		}

		stmt, ok := stmts[0].(PrintStmt)
		if !ok {
			t.Fatalf("got %T, want PrintStmt", stmts[0])
		}
		outer, ok := stmt.expr.(UnaryExpr)
		if !ok || outer.token.Kind != NOT {
			t.Fatalf("got %#v, want outer NOT", stmt.expr)
		}
		inner, ok := outer.child.(UnaryExpr)
		if !ok || inner.token.Kind != NOT {
			t.Fatalf("got %#v, want inner NOT", outer.child)
		}
		leaf, ok := inner.child.(BooleanExpr)
		if !ok || leaf.token.Kind != FALSE {
			t.Fatalf("got %#v, want false literal", inner.child)
		}
	})
}
