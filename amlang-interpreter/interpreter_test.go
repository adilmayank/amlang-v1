package main

import (
	"bytes"
	"fmt"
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
	env := NewEnvironment(nil)
	env.bindings["x"] = intValue(big.NewInt(7))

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
			if got.kind != intKind || got.String() != tc.want {
				t.Fatalf("got %v, want %s", got, tc.want)
			}
			if env.bindings["x"].number.Cmp(big.NewInt(7)) != 0 {
				t.Fatalf("x changed to %s, want 7", env.bindings["x"])
			}
		})
	}
}

func TestV2Values(t *testing.T) {
	zero := intValue(big.NewInt(0))
	falseValue := boolValue(false)

	if zero.kind == falseValue.kind {
		t.Fatalf("integer zero and Boolean false have the same tag %q", zero.kind)
	}
	if got := zero.String(); got != "0" {
		t.Fatalf("integer zero = %q, want %q", got, "0")
	}
	if got := falseValue.String(); got != "false" {
		t.Fatalf("Boolean false = %q, want %q", got, "false")
	}
}

func TestV2KeywordsAndBraces(t *testing.T) {
	tokens, err := lex([]byte(
		"if iffy else Else while while2 true false {}",
	))
	if err != nil {
		t.Fatal(err)
	}

	want := []TokenKind{
		IF, IDENTIFIER,
		ELSE, IDENTIFIER,
		WHILE, IDENTIFIER,
		TRUE, FALSE,
		LEFT_BRACE, RIGHT_BRACE,
		EOF,
	}

	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d", len(tokens), len(want))
	}
	for i, kind := range want {
		if tokens[i].Kind != kind {
			t.Fatalf(
				"token %d (%q): got %q, want %q",
				i, tokens[i].Text, tokens[i].Kind, kind,
			)
		}
	}
}

func TestV2OperatorTokens(t *testing.T) {
	t.Run("longest match and positions", func(t *testing.T) {
		got, err := lex([]byte("while2<=10"))
		if err != nil {
			t.Fatal(err)
		}

		want := []Token{
			{
				Kind: IDENTIFIER, Text: "while2",
				Line: 1, Column: 1,
			},
			{
				Kind: LESS_EQUAL, Text: "<=",
				Line: 1, Column: 7,
			},
			{
				Kind: INTEGER, Text: "10",
				Line: 1, Column: 9,
			},
			{
				Kind: EOF,
				Line: 1, Column: 11,
			},
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("spaces separate operators", func(t *testing.T) {
		got, err := lex([]byte("a < = b"))
		if err != nil {
			t.Fatal(err)
		}

		want := []TokenKind{
			IDENTIFIER,
			LESS,
			EQUAL,
			IDENTIFIER,
			EOF,
		}

		if len(got) != len(want) {
			t.Fatalf("got %d tokens, want %d", len(got), len(want))
		}
		for i, kind := range want {
			if got[i].Kind != kind {
				t.Fatalf(
					"token %d (%q): got %q, want %q",
					i, got[i].Text, got[i].Kind, kind,
				)
			}
		}
	})

	t.Run("all shared-prefix operators", func(t *testing.T) {
		got, err := lex([]byte("= == != < <= > >="))
		if err != nil {
			t.Fatal(err)
		}

		want := []TokenKind{
			EQUAL,
			EQUAL_EQUAL,
			NOT_EQUAL,
			LESS,
			LESS_EQUAL,
			GREATER,
			GREATER_EQUAL,
			EOF,
		}

		if len(got) != len(want) {
			t.Fatalf("got %d tokens, want %d", len(got), len(want))
		}
		for i, kind := range want {
			if got[i].Kind != kind {
				t.Fatalf(
					"token %d (%q): got %q, want %q",
					i, got[i].Text, got[i].Kind, kind,
				)
			}
		}
	})

	t.Run("lone bang is invalid", func(t *testing.T) {
		got, err := lex([]byte("!"))
		if got != nil {
			t.Fatalf("got tokens %+v, want nil", got)
		}
		if err == nil || err.Error() != "1:1: unexpected character '!'" {
			t.Fatalf(
				"got error %v, want %q",
				err,
				"1:1: unexpected character '!'",
			)
		}
	})
}

func TestV2BooleanLiterals(t *testing.T) {
	var out bytes.Buffer
	var report runReport

	err := runProgram(
		[]byte("print true; print false;"),
		&out,
		&report,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "true\nfalse\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}

	var sawFalse bool
	for _, step := range report.Trace {
		if step.Value == "false" {
			sawFalse = true
		}
	}
	if !sawFalse {
		t.Fatalf("trace lost false value: %+v", report.Trace)
	}
}

func TestV2Grouping(t *testing.T) {
	t.Run("precedence ladder", func(t *testing.T) {
		tokens, err := lex([]byte(
			"print 2+3*4<15==true;",
		))
		if err != nil {
			t.Fatal(err)
		}

		statements, err := NewParser(tokens).Parse()
		if err != nil {
			t.Fatal(err)
		}
		if len(statements) != 1 {
			t.Fatalf(
				"got %d statements, want 1",
				len(statements),
			)
		}

		printStmt, ok := statements[0].(PrintStmt)
		if !ok {
			t.Fatalf(
				"got %T, want PrintStmt",
				statements[0],
			)
		}

		equality, ok := printStmt.expr.(BinaryExpr)
		if !ok || equality.token.Kind != EQUAL_EQUAL {
			t.Fatalf(
				"root = %#v, want ==",
				printStmt.expr,
			)
		}

		comparison, ok := equality.leftChild.(BinaryExpr)
		if !ok || comparison.token.Kind != LESS {
			t.Fatalf(
				"equality left = %#v, want <",
				equality.leftChild,
			)
		}

		sum, ok := comparison.leftChild.(BinaryExpr)
		if !ok || sum.token.Kind != ADD {
			t.Fatalf(
				"comparison left = %#v, want +",
				comparison.leftChild,
			)
		}

		product, ok := sum.rightChild.(BinaryExpr)
		if !ok || product.token.Kind != MULITPLY {
			t.Fatalf(
				"sum right = %#v, want *",
				sum.rightChild,
			)
		}

		right, ok := equality.rightChild.(BooleanExpr)
		if !ok || right.token.Kind != TRUE {
			t.Fatalf(
				"equality right = %#v, want true",
				equality.rightChild,
			)
		}
	})

	t.Run("same level groups left", func(t *testing.T) {
		tokens, err := lex([]byte("print 10-3-2;"))
		if err != nil {
			t.Fatal(err)
		}

		statements, err := NewParser(tokens).Parse()
		if err != nil {
			t.Fatal(err)
		}

		printStmt := statements[0].(PrintStmt)
		outer, ok := printStmt.expr.(BinaryExpr)
		if !ok || outer.token.Kind != SUBTRACT {
			t.Fatalf(
				"root = %#v, want subtraction",
				printStmt.expr,
			)
		}

		inner, ok := outer.leftChild.(BinaryExpr)
		if !ok || inner.token.Kind != SUBTRACT {
			t.Fatalf(
				"root left = %#v, want subtraction",
				outer.leftChild,
			)
		}
	})

	t.Run("parentheses contain full expression", func(t *testing.T) {
		tokens, err := lex([]byte(
			"print (1==1)!=false;",
		))
		if err != nil {
			t.Fatal(err)
		}

		statements, err := NewParser(tokens).Parse()
		if err != nil {
			t.Fatal(err)
		}

		printStmt := statements[0].(PrintStmt)
		outer, ok := printStmt.expr.(BinaryExpr)
		if !ok || outer.token.Kind != NOT_EQUAL {
			t.Fatalf(
				"root = %#v, want !=",
				printStmt.expr,
			)
		}

		inner, ok := outer.leftChild.(BinaryExpr)
		if !ok || inner.token.Kind != EQUAL_EQUAL {
			t.Fatalf(
				"root left = %#v, want ==",
				outer.leftChild,
			)
		}
	})
}

func TestV2Operators(t *testing.T) {
	operators := []string{
		"+", "-", "*", "/",
		"<", "<=", ">", ">=",
		"==", "!=",
	}

	for _, operator := range operators {
		for _, left := range []string{"2", "true"} {
			for _, right := range []string{"1", "false"} {
				source := fmt.Sprintf(
					"print %s %s %s;",
					left,
					operator,
					right,
				)

				integers :=
					left == "2" && right == "1"
				booleans :=
					left == "true" && right == "false"

				valid :=
					integers ||
						booleans &&
							(operator == "==" ||
								operator == "!=")

				var out bytes.Buffer
				err := runSource([]byte(source), &out)

				if valid && err != nil {
					t.Errorf(
						"%s: unexpected error: %v",
						source,
						err,
					)
				}
				if !valid && err == nil {
					t.Errorf(
						"%s: expected type error",
						source,
					)
				}
				if !valid && out.Len() != 0 {
					t.Errorf(
						"%s: output %q before error",
						source,
						out.String(),
					)
				}
			}
		}
	}

	t.Run("observable results", func(t *testing.T) {
		var out bytes.Buffer
		source := []byte(
			"print 2+3*4==14;" +
				"print 2<2;" +
				"print 2<=2;" +
				"print true!=false;",
		)

		err := runSource(source, &out)
		if err != nil {
			t.Fatal(err)
		}

		want := "true\nfalse\ntrue\ntrue\n"
		if got := out.String(); got != want {
			t.Fatalf("stdout = %q, want %q", got, want)
		}
	})

	t.Run("operator positions", func(t *testing.T) {
		for _, tc := range []struct {
			source string
			want   string
		}{
			{
				source: "print 1 == true;",
				want:   "1:9: == requires operands of the same type",
			},
			{
				source: "print false < true;",
				want:   "1:13: < requires two integers",
			},
			{
				source: "print -true;",
				want:   "1:7: - requires an integer",
			},
		} {
			var out bytes.Buffer
			err := runSource([]byte(tc.source), &out)

			if err == nil || err.Error() != tc.want {
				t.Errorf(
					"%s: error = %v, want %q",
					tc.source,
					err,
					tc.want,
				)
			}
			if out.Len() != 0 {
				t.Errorf(
					"%s: stdout = %q, want empty",
					tc.source,
					out.String(),
				)
			}
		}
	})
}

func TestV2EnvironmentLookup(t *testing.T) {
	root := NewEnvironment(nil)
	root.bindings["x"] = intValue(big.NewInt(1))

	child := NewEnvironment(root)

	if got := child.owner("x"); got != root {
		t.Fatalf(
			"empty child found x in %p, want root %p",
			got,
			root,
		)
	}

	child.bindings["x"] = intValue(big.NewInt(2))

	if got := child.owner("x"); got != child {
		t.Fatalf(
			"shadowed x found in %p, want child %p",
			got,
			child,
		)
	}

	if got := root.bindings["x"].String(); got != "1" {
		t.Fatalf("root x = %q, want %q", got, "1")
	}
	if got := child.bindings["x"].String(); got != "2" {
		t.Fatalf("child x = %q, want %q", got, "2")
	}

	if got := child.owner("missing"); got != nil {
		t.Fatalf(
			"missing name found in %p, want nil",
			got,
		)
	}
}

func TestV2Assignment(t *testing.T) {
	parseStatement := func(source string) Stmt {
		t.Helper()

		tokens, err := lex([]byte(source))
		if err != nil {
			t.Fatal(err)
		}

		statements, err := NewParser(tokens).Parse()
		if err != nil {
			t.Fatal(err)
		}
		if len(statements) != 1 {
			t.Fatalf(
				"%q: got %d statements, want 1",
				source,
				len(statements),
			)
		}

		return statements[0]
	}

	t.Run("updates nearest owner", func(t *testing.T) {
		root := NewEnvironment(nil)
		root.bindings["x"] = intValue(big.NewInt(1))
		child := NewEnvironment(root)

		stmt := parseStatement("x=x+4;")
		var out bytes.Buffer

		run := execution{out: &out}

		_, err := run.statement(
			stmt,
			child,
			topID(0),
		)
		if err != nil {
			t.Fatal(err)
		}

		if got := root.bindings["x"].String(); got != "5" {
			t.Fatalf("root x = %q, want %q", got, "5")
		}
		if _, found := child.bindings["x"]; found {
			t.Fatal("assignment created x in child")
		}
	})

	t.Run("failed RHS preserves old value", func(t *testing.T) {
		env := NewEnvironment(nil)
		env.bindings["x"] = intValue(big.NewInt(1))

		stmt := parseStatement("x=1/0;")
		var out bytes.Buffer

		run := execution{out: &out}

		_, err := run.statement(
			stmt,
			env,
			topID(0),
		)
		if err == nil {
			t.Fatal("expected division-by-zero error")
		}

		if got := env.bindings["x"].String(); got != "1" {
			t.Fatalf(
				"x after failed assignment = %q, want %q",
				got,
				"1",
			)
		}
	})

	t.Run("assignment is not an expression", func(t *testing.T) {
		tokens, err := lex([]byte("x=y=3;"))
		if err != nil {
			t.Fatal(err)
		}

		statements, err := NewParser(tokens).Parse()
		if statements != nil {
			t.Fatalf(
				"got statements %#v, want nil",
				statements,
			)
		}
		if err == nil || err.Error() != "1:4: expected ';'" {
			t.Fatalf(
				"error = %v, want %q",
				err,
				"1:4: expected ';'",
			)
		}
	})
}

func TestV2Blocks(t *testing.T) {
	t.Run("mutation and shadowing", func(t *testing.T) {
		source := []byte(`
let x=1;
{
    x=2;
    let x=x+8;
    x=x+1;
    print x;
}
print x;
`)

		var out bytes.Buffer
		err := runSource(source, &out)
		if err != nil {
			t.Fatal(err)
		}

		if got, want := out.String(), "11\n2\n"; got != want {
			t.Fatalf("stdout = %q, want %q", got, want)
		}
	})

	t.Run("local expires after block", func(t *testing.T) {
		source := []byte(
			"{ let local=1; } print local;",
		)

		var out bytes.Buffer
		err := runSource(source, &out)

		want := "1:24: undefined name local"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if out.Len() != 0 {
			t.Fatalf("stdout = %q, want empty", out.String())
		}
	})

	t.Run("missing closing brace", func(t *testing.T) {
		source := []byte("{\nprint 1;")

		var out bytes.Buffer
		err := runSource(source, &out)

		want := "2:9: expected '}'"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if out.Len() != 0 {
			t.Fatalf("stdout = %q, want empty", out.String())
		}
	})
}

func TestV2IfElse(t *testing.T) {
	t.Run("executes only selected branch", func(t *testing.T) {
		source := []byte(`
if false {
    print missing;
} else {
    print 2;
}
if true {
    print 3;
} else {
    print missing;
}
`)

		var out bytes.Buffer
		err := runSource(source, &out)
		if err != nil {
			t.Fatal(err)
		}

		if got, want := out.String(), "2\n3\n"; got != want {
			t.Fatalf("stdout = %q, want %q", got, want)
		}
	})

	t.Run("false without else does nothing", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte("if false { print missing; }"),
			&out,
		)
		if err != nil {
			t.Fatal(err)
		}
		if out.Len() != 0 {
			t.Fatalf("stdout = %q, want empty", out.String())
		}
	})

	t.Run("non Boolean condition", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte("if 1 { print 1; }"),
			&out,
		)

		want := "1:1: if condition must be Boolean"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if out.Len() != 0 {
			t.Fatalf("stdout = %q, want empty", out.String())
		}
	})

	t.Run("skipped branch must still parse", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte(
				"print 1; if false { print ; } else { print 2; }",
			),
			&out,
		)

		if err == nil {
			t.Fatal("expected parser error")
		}
		if out.Len() != 0 {
			t.Fatalf(
				"stdout = %q, want empty because parsing failed",
				out.String(),
			)
		}
	})

	t.Run("then branch requires block", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte("if true print 1;"),
			&out,
		)

		want := "1:9: expected '{'"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
	})

	t.Run("else branch requires block", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte("if false {} else print 1;"),
			&out,
		)

		want := "1:18: expected '{'"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
	})
}

func TestV2While(t *testing.T) {
	t.Run("reevaluates condition with fresh body scope", func(t *testing.T) {
		source := []byte(`
let i=0;
while i<2 {
    let doubled=i*2;
    print doubled;
    i=i+1;
}
`)

		var out bytes.Buffer
		var report runReport

		err := runProgram(source, &out, &report)
		if err != nil {
			t.Fatal(err)
		}

		if got, want := out.String(), "0\n2\n"; got != want {
			t.Fatalf("stdout = %q, want %q", got, want)
		}

		var conditions []string
		for _, step := range report.Trace {
			if step.Text == "<" {
				conditions = append(conditions, step.Value)
			}
		}

		wantConditions := []string{
			"true",
			"true",
			"false",
		}
		if !reflect.DeepEqual(conditions, wantConditions) {
			t.Fatalf(
				"conditions = %v, want %v",
				conditions,
				wantConditions,
			)
		}
	})

	t.Run("initially false skips body", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte("while false { print missing; }"),
			&out,
		)
		if err != nil {
			t.Fatal(err)
		}
		if out.Len() != 0 {
			t.Fatalf("stdout = %q, want empty", out.String())
		}
	})

	t.Run("condition must remain Boolean", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte("while 1 { print 2; }"),
			&out,
		)

		want := "1:1: while condition must be Boolean"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if out.Len() != 0 {
			t.Fatalf("stdout = %q, want empty", out.String())
		}
	})

	t.Run("body error stops loop", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte(
				"while true { print 4; print 1/0; } print 7;",
			),
			&out,
		)

		want := "1:30: division by zero"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if got, want := out.String(), "4\n"; got != want {
			t.Fatalf("stdout = %q, want %q", got, want)
		}
	})

	t.Run("body requires block", func(t *testing.T) {
		var out bytes.Buffer

		err := runSource(
			[]byte("while false print 1;"),
			&out,
		)

		want := "1:13: expected '{'"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
	})
}
