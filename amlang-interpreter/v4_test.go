package main

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

type v4StackProbe struct {
	machine     *machine
	amlangDepth int
	goFrames    int
}

func (p *v4StackProbe) Write(data []byte) (int, error) {
	p.amlangDepth = p.machine.depth()
	var pcs [128]uintptr
	p.goFrames = runtime.Callers(0, pcs[:])
	return len(data), nil
}

func TestV4Syntax(t *testing.T) {
	tokens, err := lex([]byte("fn fn2,return returned"))
	if err != nil {
		t.Fatalf("lex: %v", err)
	}

	var (
		_ Expr = CallExpr{}
		_ Stmt = FunctionStmt{}
		_ Stmt = ReturnStmt{}
	)

	want := []Token{
		{Kind: FN, Text: "fn", Line: 1, Column: 1},
		{Kind: IDENTIFIER, Text: "fn2", Line: 1, Column: 4},
		{Kind: COMMA, Text: ",", Line: 1, Column: 7},
		{Kind: RETURN, Text: "return", Line: 1, Column: 8},
		{Kind: IDENTIFIER, Text: "returned", Line: 1, Column: 15},
		{Kind: EOF, Line: 1, Column: 23},
	}

	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens, want %d: %+v", len(tokens), len(want), tokens)
	}

	for i, expected := range want {
		if got := tokens[i]; got != expected {
			t.Errorf("token %d: got %+v, want %+v", i+1, got, expected)
		}
	}
}

func TestV4EmptyFunction(t *testing.T) {
	tokens, err := lex([]byte("fn f() {}"))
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

	fn, ok := stmts[0].(FunctionStmt)
	if !ok {
		t.Fatalf("got %T, want FunctionStmt", stmts[0])
	}
	if fn.name.Text != "f" || len(fn.body.body) != 0 {
		t.Fatalf("got name %q and %d body statements, want f and 0",
			fn.name.Text, len(fn.body.body))
	}
}

func TestV4FunctionParameters(t *testing.T) {
	tokens, err := lex([]byte("fn pair(a,b) {}"))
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

	fn, ok := stmts[0].(FunctionStmt)
	if !ok {
		t.Fatalf("got %T, want FunctionStmt", stmts[0])
	}
	if len(fn.parameters) != 2 ||
		fn.parameters[0].Text != "a" || fn.parameters[1].Text != "b" {
		t.Fatalf("got parameters %+v, want a and b in order", fn.parameters)
	}
}

func TestV4DuplicateParameter(t *testing.T) {
	tokens, err := lex([]byte("fn pair(a,a) {}"))
	if err != nil {
		t.Fatalf("lex: %v", err)
	}

	_, err = NewParser(tokens).Parse()
	const want = "1:11: duplicate parameter a"
	if err == nil || err.Error() != want {
		t.Fatalf("Parse() error = %v, want %q", err, want)
	}
}

func TestV4RejectsNestedFunction(t *testing.T) {
	tokens, err := lex([]byte("if false { fn f() {} }"))
	if err != nil {
		t.Fatalf("lex: %v", err)
	}

	_, err = NewParser(tokens).Parse()
	const want = "1:12: function must be top-level"
	if err == nil || err.Error() != want {
		t.Fatalf("Parse() error = %v, want %q", err, want)
	}
}

func TestV4RegisterFunction(t *testing.T) {
	parse := func(t *testing.T, source string) []Stmt {
		t.Helper()

		tokens, err := lex([]byte(source))
		if err != nil {
			t.Fatalf("lex: %v", err)
		}
		stmts, err := NewParser(tokens).Parse()
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		return stmts
	}

	t.Run("registers a later declaration", func(t *testing.T) {
		stmts := parse(t, "print f();\nfn f() { return 7; }")

		functions, err := registerFunction(stmts)
		if err != nil {
			t.Fatal(err)
		}
		def, ok := functions["f"]
		if !ok {
			t.Fatal("f is missing from the function table")
		}
		if def.sourceIndex != 1 {
			t.Fatalf("f has source index %d, want 1", def.sourceIndex)
		}
	})

	t.Run("rejects duplicate at second declaration", func(t *testing.T) {
		stmts := parse(t, "print 1;\nfn f() {}\nfn f() {}")

		_, err := registerFunction(stmts)
		const want = "3:4: duplicate function f"
		if err == nil || err.Error() != want {
			t.Fatalf("registerFunction error = %v, want %q", err, want)
		}
	})
}

func TestV4Drive(t *testing.T) {
	m := NewMachine()
	got := ""

	m.later(func() error {
		got += "B"
		return nil
	})
	m.later(func() error {
		got += "A"
		m.later(func() error {
			got += "C"
			return nil
		})
		return nil
	})

	if err := m.drive(); err != nil {
		t.Fatal(err)
	}
	if got != "ACB" {
		t.Fatalf("action order = %q, want ACB", got)
	}
}

func TestV4ZeroDepth(t *testing.T) {
	m := NewMachine()

	if err := m.drive(); err != nil {
		t.Fatal(err)
	}
	depth := m.depth()
	if depth != 0 {
		t.Fatalf("fresh machine call depth = %d, want 0", depth)
	}
}

func TestV4MachineUnary(t *testing.T) {
	cases := []struct {
		source string
		want   string
	}{
		{"print -2;", "-2"},
		{"print --2;", "2"},
		{"print !false;", "true"},
	}

	for _, tc := range cases {
		t.Run(tc.source, func(t *testing.T) {
			tokens, err := lex([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			stmts, err := NewParser(tokens).Parse()
			if err != nil {
				t.Fatal(err)
			}

			m := NewMachine()
			m.expression(stmts[0].(PrintStmt).expr, NewEnvironment(nil))
			if err := m.drive(); err != nil {
				t.Fatal(err)
			}
			if got := m.value.String(); got != tc.want {
				t.Fatalf("result = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestV4MachineBinary(t *testing.T) {
	cases := []struct {
		source string
		want   string
	}{
		{"print 2 + 3;", "5"},
		{"print 2 + 3 * 4;", "14"},
		{"print false && missing;", "false"},
		{"print true || missing;", "true"},
		{"print true && false;", "false"},
		{"print false || true;", "true"},
	}

	for _, tc := range cases {
		t.Run(tc.source, func(t *testing.T) {
			tokens, err := lex([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			stmts, err := NewParser(tokens).Parse()
			if err != nil {
				t.Fatal(err)
			}

			m := NewMachine()
			m.expression(stmts[0].(PrintStmt).expr, NewEnvironment(nil))
			if err := m.drive(); err != nil {
				t.Fatal(err)
			}
			if got := m.value.String(); got != tc.want {
				t.Fatalf("result = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestV4MachinePrint(t *testing.T) {
	tokens, err := lex([]byte("print 2 + 3;"))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	m := NewMachine()
	m.out = &out
	m.statement(stmts[0], NewEnvironment(nil))

	if err := m.drive(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "5\n" {
		t.Fatalf("output = %q, want %q", got, "5\n")
	}
}
func TestV4MachineSequence(t *testing.T) {
	tokens, err := lex([]byte("print 1; print 2;"))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	m := NewMachine()
	m.out = &out
	m.sequence(stmts, NewEnvironment(nil))
	if err := m.drive(); err != nil {
		t.Fatal(err)
	}

	const want = "1\n2\n"
	if got := out.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestV4MachineDeclaration(t *testing.T) {
	cases := []struct {
		name    string
		source  string
		wantOut string
		wantErr string
	}{
		{
			name:    "stores the initializer result",
			source:  "let x = 2 + 3; print x;",
			wantOut: "5\n",
		},
		{
			name:    "rejects duplicate before evaluating initializer",
			source:  "let x = 1;\nlet x = missing;",
			wantErr: "2:5: identifier x already declared",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := lex([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			stmts, err := NewParser(tokens).Parse()
			if err != nil {
				t.Fatal(err)
			}

			var out bytes.Buffer
			m := NewMachine()
			m.out = &out
			m.sequence(stmts, NewEnvironment(nil))

			err = m.drive()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("drive: %v", err)
				}
			} else if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("drive error = %v, want %q", err, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOut {
				t.Fatalf("output = %q, want %q", got, tc.wantOut)
			}
		})
	}
}

func TestV4MachineAssignment(t *testing.T) {
	cases := []struct {
		name    string
		source  string
		wantX   string
		wantErr string
	}{
		{
			name:   "updates the existing binding",
			source: "let x = 1;\nx = x + 2;",
			wantX:  "3",
		},
		{
			name:    "keeps the old binding if the right side fails",
			source:  "let x = 1;\nx = missing;",
			wantX:   "1",
			wantErr: "2:5: undefined name missing",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := lex([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			stmts, err := NewParser(tokens).Parse()
			if err != nil {
				t.Fatal(err)
			}

			env := NewEnvironment(nil)
			m := NewMachine()
			m.sequence(stmts, env)

			err = m.drive()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("drive: %v", err)
				}
			} else if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("drive error = %v, want %q", err, tc.wantErr)
			}

			if got := env.bindings["x"].String(); got != tc.wantX {
				t.Fatalf("x = %q, want %q", got, tc.wantX)
			}
		})
	}
}

func TestV4MachineBlockScope(t *testing.T) {
	const source = `
let x = 1;
{
    let x = 2;
    print x;
}
print x;
`
	tokens, err := lex([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	m := NewMachine()
	m.out = &out
	m.sequence(stmts, NewEnvironment(nil))

	if err := m.drive(); err != nil {
		t.Fatal(err)
	}
	const want = "2\n1\n"
	if got := out.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
func TestV4MachineIf(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "true runs only the then block",
			source: "if 2 < 3 { print 1; } else { print missing; }",
			want:   "1\n",
		},
		{
			name:   "false runs only the else block",
			source: "if false { print missing; } else { print 2; }",
			want:   "2\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := lex([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			stmts, err := NewParser(tokens).Parse()
			if err != nil {
				t.Fatal(err)
			}

			var out bytes.Buffer
			m := NewMachine()
			m.out = &out
			m.sequence(stmts, NewEnvironment(nil))

			if err := m.drive(); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tc.want {
				t.Fatalf("output = %q, want %q", got, tc.want)
			}
		})
	}
}
func TestV4MachineRegistersBeforeExecution(t *testing.T) {
	const source = "print 1;\nfn f() {}\nfn f() {}"
	tokens, err := lex([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err = runMachine(stmts, &out)

	const want = "3:4: duplicate function f"
	if err == nil || err.Error() != want {
		t.Fatalf("runMachine error = %v, want %q", err, want)
	}
	if out.Len() != 0 {
		t.Fatalf("output = %q, want empty output", out.String())
	}
}

func TestV4MachineScheduleArguments(t *testing.T) {
	tokens, err := lex([]byte("print pair(1 + 2, 3 * 4);"))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}

	call := stmts[0].(PrintStmt).expr.(CallExpr)
	m := NewMachine()
	values := m.scheduleArguments(call.arguments, NewEnvironment(nil))

	if err := m.drive(); err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 {
		t.Fatalf("got %d argument values, want 2", len(values))
	}
	if first, second := values[0].String(), values[1].String(); first != "3" || second != "12" {
		t.Fatalf("argument values = [%s, %s], want [3, 12]", first, second)
	}
	if got := m.value.String(); got != "12" {
		t.Fatalf("last expression result = %q, want %q", got, "12")
	}
}

func TestV4MachineEntersFunction(t *testing.T) {
	const source = "fn pair(a, b) { print a; print b; }\nprint pair(3, 4);"

	tokens, err := lex([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err = runMachine(stmts, &out)

	if got := out.String(); got != "3\n4\n" {
		t.Fatalf("output = %q, want %q", got, "3\n4\n")
	}

	const wantErr = "2:7: missing return in pair\n  at pair (2:7)"
	if err == nil || err.Error() != wantErr {
		t.Fatalf("runMachine error = %v, want %q", err, wantErr)
	}
}
func TestV4MachineReturnResumesCaller(t *testing.T) {
	const source = `
fn f() {
    while true {
        if true { return 8; }
        print 99;
    }
    return 0;
}
print 2 + f();
`

	tokens, err := lex([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runMachine(stmts, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "10\n" {
		t.Fatalf("output = %q, want %q", got, "10\n")
	}
}

func TestV4RunSourceUsesMachine(t *testing.T) {
	const source = "fn f() { return 8; } print 2 + f();"

	var out bytes.Buffer
	if err := runSource([]byte(source), &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "10\n" {
		t.Fatalf("output = %q, want %q", got, "10\n")
	}
}
func TestV4FunctionScope(t *testing.T) {
	cases := []struct {
		name      string
		outerBody string
		want      string
	}{
		{
			name:      "callee sees the global",
			outerBody: "return read();",
			want:      "1\n",
		},
		{
			name:      "caller sees its own parameter",
			outerBody: "return x;",
			want:      "9\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := "let x = 1;\n" +
				"fn read() { return x; }\n" +
				"fn outer(x) { " + tc.outerBody + " }\n" +
				"print outer(9);"

			var out bytes.Buffer
			if err := runSource([]byte(source), &out); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tc.want {
				t.Fatalf("output = %q, want %q", got, tc.want)
			}
		})
	}
}
func TestV4ArgumentEvaluationOrder(t *testing.T) {
	const source = `
let n = 0;
fn next() {
    n = n + 1;
    return n;
}
fn pair(a, b) {
    return a * 10 + b;
}
print pair(next(), next());
print n;
`

	var out bytes.Buffer
	if err := runSource([]byte(source), &out); err != nil {
		t.Fatal(err)
	}

	const want = "12\n2\n"
	if got := out.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestV4ParameterReassignment(t *testing.T) {
	const source = `
let x = 5;
fn bump(x) {
    x = x + 1;
    return x;
}
print bump(x);
print x;
`

	var out bytes.Buffer
	if err := runSource([]byte(source), &out); err != nil {
		t.Fatal(err)
	}

	const want = "6\n5\n"
	if got := out.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
func TestV4RecursiveFactorial(t *testing.T) {
	const source = `
fn fact(n) {
    if n <= 1 { return 1; }
    return n * fact(n - 1);
}
print fact(6);
`

	var out bytes.Buffer
	if err := runSource([]byte(source), &out); err != nil {
		t.Fatal(err)
	}

	const want = "720\n"
	if got := out.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestV4CallDepthLimit(t *testing.T) {
	const down = `fn down(n) {
    if n == 0 { return 0; }
    return down(n - 1);
}
print down(1);`

	cases := []struct {
		name    string
		source  string
		limit   int
		wantOut string
		wantErr string
	}{
		{
			name:    "nested arguments run one call at a time",
			source:  "fn id(x) { return x; } print id(id(1));",
			limit:   1,
			wantOut: "1\n",
		},
		{
			name:    "recursive call exceeds limit",
			source:  down,
			limit:   1,
			wantErr: "3:12: maximum call depth exceeded",
		},
		{
			name:    "recursive call reaches exact limit",
			source:  down,
			limit:   2,
			wantOut: "0\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := lex([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			stmts, err := NewParser(tokens).Parse()
			if err != nil {
				t.Fatal(err)
			}
			functions, err := registerFunction(stmts)
			if err != nil {
				t.Fatal(err)
			}

			var out bytes.Buffer
			m := NewMachine()
			m.out = &out
			m.globals = NewEnvironment(nil)
			m.funcTable = functions
			m.maxCallDepth = tc.limit
			m.sequence(stmts, m.globals)

			err = m.drive()
			gotErr := ""
			if err != nil {
				gotErr, _, _ = strings.Cut(err.Error(), "\n")
			}
			if gotErr != tc.wantErr {
				t.Fatalf("drive error = %v, want first line %q", err, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOut {
				t.Fatalf("output = %q, want %q", got, tc.wantOut)
			}
		})
	}
}

func TestV4MutualRecursion(t *testing.T) {
	const source = `
fn even(n) {
    if n == 0 { return true; }
    return odd(n - 1);
}
fn odd(n) {
    if n == 0 { return false; }
    return even(n - 1);
}
print even(4);
print even(5);
`

	var out bytes.Buffer
	if err := runSource([]byte(source), &out); err != nil {
		t.Fatal(err)
	}

	const want = "true\nfalse\n"
	if got := out.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestV4DeepRecursionKeepsGoStackShallow(t *testing.T) {
	const source = `
fn down(n) {
    if n == 0 {
        print 1;
        return 0;
    }
    return 1 + down(n - 1);
}
let result = down(20000);
`

	tokens, err := lex([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}
	functions, err := registerFunction(stmts)
	if err != nil {
		t.Fatal(err)
	}

	m := NewMachine()
	m.globals = NewEnvironment(nil)
	m.funcTable = functions
	m.maxCallDepth = 20001

	probe := &v4StackProbe{machine: &m}
	m.out = probe
	m.sequence(stmts, m.globals)
	if err := m.drive(); err != nil {
		t.Fatal(err)
	}

	if probe.amlangDepth != 20001 {
		t.Fatalf("amlang depth at base case = %d, want 20001", probe.amlangDepth)
	}
	if probe.goFrames == 0 || probe.goFrames >= 128 {
		t.Fatalf("Go frames at base case = %d, want between 1 and 127", probe.goFrames)
	}
	if got := m.globals.bindings["result"].String(); got != "20000" {
		t.Fatalf("result = %q, want %q", got, "20000")
	}
	t.Logf("base case: %d amlang calls, %d Go frames", probe.amlangDepth, probe.goFrames)
}
