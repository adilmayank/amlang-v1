package main

import (
	"bytes"
	"math/big"
	"reflect"
	"testing"
)

func TestRunSource(t *testing.T) {
	for _, tc := range []struct {
		name, source, stdout, diagnostic string
	}{
		{"success", "print 2 + 3 * 4;", "14\n", ""},
		{"lexer error", "print 1;\n@\n", "", "2:1: unexpected character '@'"},
		{"parser error", "print 1;\nprint ;", "", "2:7: expected expression"},
		{"runtime error", "print 1;\nprint missing;\nprint 3;", "1\n", "2:7: undefined name missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			sourceBytes := []byte(tc.source)
			err := runSource(sourceBytes, &out)
			if out.String() != tc.stdout {
				t.Errorf("stdout = %q, want %q", out.String(), tc.stdout)
			}
			var diagnostic string
			if err != nil {
				diagnostic = err.Error()
			}
			if diagnostic != tc.diagnostic {
				t.Errorf("diagnostic = %q, want %q", diagnostic, tc.diagnostic)
			}
		})
	}
}

func TestPunctuationPositions(t *testing.T) {
	got, err := lex([]byte("+ ;\r\n\t-"))
	if err != nil {
		t.Fatal(err)
	}

	want := []Token{
		{Kind: ADD, Text: "+", Line: 1, Column: 1},
		{Kind: SEMI_COLON, Text: ";", Line: 1, Column: 3},
		{Kind: SUBTRACT, Text: "-", Line: 2, Column: 2},
		{Kind: EOF, Line: 2, Column: 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestWordsAndNumbers(t *testing.T) {
	tokens, err := lex([]byte("let let2 _X7 print Print 007-2"))
	if err != nil {
		t.Fatal(err)
	}

	want := []TokenKind{
		LET, IDENTIFIER, IDENTIFIER, PRINT, IDENTIFIER,
		INTEGER, SUBTRACT, INTEGER, EOF,
	}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d", len(tokens), len(want))
	}
	for i, kind := range want {
		if tokens[i].Kind != kind {
			t.Fatalf("token %d: got %q, want %q", i, tokens[i].Kind, kind)
		}
	}
	if tokens[5].Text != "007" {
		t.Fatalf("got %q, want %q", tokens[5].Text, "007")
	}
}

func TestPrimary(t *testing.T) {
	tokens, err := lex([]byte("price;"))
	if err != nil {
		t.Fatal(err)
	}

	p := NewParser(tokens)
	expr, err := p.primary()
	if err != nil {
		t.Fatal(err)
	}

	name, ok := expr.(NameExpr)
	if !ok {
		t.Fatalf("got %T, want NameExpr", expr)
	}

	want := Token{Kind: IDENTIFIER, Text: "price", Line: 1, Column: 1}
	if name.token != want {
		t.Fatalf("got %+v, want %+v", name.token, want)
	}
	if p.peek().Kind != SEMI_COLON {
		t.Fatalf("next token is %q, want semicolon", p.peek().Kind)
	}

	_, err = p.primary()
	if err == nil || err.Error() != "1:6: expected expression" {
		t.Fatalf("got error %v, want 1:6: expected expression", err)
	}
}

func TestGroupedNegation(t *testing.T) {
	tokens, err := lex([]byte("-(-2)"))
	if err != nil {
		t.Fatal(err)
	}

	p := NewParser(tokens)
	got, err := p.Sum()
	if err != nil {
		t.Fatal(err)
	}

	outer, ok := got.(UnaryExpr)
	if !ok || outer.token.Kind != SUBTRACT {
		t.Fatalf("want an outer minus, got %#v", got)
	}
	inner, ok := outer.child.(UnaryExpr)
	if !ok || inner.token.Kind != SUBTRACT {
		t.Fatalf("want an inner minus, got %#v", outer.child)
	}
	number, ok := inner.child.(IntegerExpr)
	if !ok || number.token.Text != "2" {
		t.Fatalf("want integer 2, got %#v", inner.child)
	}
	if p.peek().Kind != EOF {
		t.Fatalf("want EOF, got %q", p.peek().Kind)
	}
}

func TestStatements(t *testing.T) {
	tokens, err := lex([]byte("let x=1; print x;"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d statements, want 2", len(got))
	}
	if decl, ok := got[0].(DeclarationStmt); !ok || decl.name.Text != "x" {
		t.Fatalf("first statement = %#v, want declaration of x", got[0])
	}
	printStmt, ok := got[1].(PrintStmt)
	if !ok {
		t.Fatalf("second statement = %T, want PrintStmt", got[1])
	}
	if name, ok := printStmt.expr.(NameExpr); !ok || name.token.Text != "x" {
		t.Fatalf("print expression = %#v, want name x", printStmt.expr)
	}

	tokens, err = lex([]byte("let x=1; print x"))
	if err != nil {
		t.Fatal(err)
	}
	got, err = NewParser(tokens).Parse()
	if got != nil || err == nil || err.Error() != "1:17: expected ';'" {
		t.Fatalf("got %#v and %v, want no statements and a missing semicolon error at 1:17", got, err)
	}
}

func TestEvaluate(t *testing.T) {
	env := map[string]*big.Int{"x": big.NewInt(7)}

	for _, tc := range []struct {
		source  string
		want    string
		wantErr string
	}{
		{source: "-x/2", want: "-3"},
		{source: "8/(2-2)", wantErr: "1:2: division by zero"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			tokens, err := lex([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			expr, err := NewParser(tokens).Sum()
			if err != nil {
				t.Fatal(err)
			}

			got, err := evaluate(expr, env)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("got error %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || got.String() != tc.want {
				t.Fatalf("got %v, want %s", got, tc.want)
			}
			if env["x"].Cmp(big.NewInt(7)) != 0 {
				t.Fatalf("x changed to %s, want 7", env["x"])
			}
		})
	}
}
