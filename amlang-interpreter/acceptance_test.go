package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestV2Acceptance(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "amlang")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}

	badFile := filepath.Join(dir, "absent.aml")
	for _, tc := range []struct {
		args    []string
		problem string
	}{
		{nil, "usage"},
		{[]string{badFile, badFile}, "usage"},
		{[]string{badFile}, badFile},
	} {
		cmd := exec.Command(bin, tc.args...)
		var out, diag bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &diag
		if err := cmd.Run(); err == nil || out.Len() != 0 || !strings.Contains(diag.String(), tc.problem) {
			t.Fatalf("args %v: status %v, stdout %q, stderr %q", tc.args, err, out.String(), diag.String())
		}
	}

	for _, tc := range []struct {
		name, source, output, position, problem string
	}{
		{"v1 sample", "let price = 100;\nlet quantity = 3;\nprint price * quantity;\nprint -(quantity + 2) / 2;", "300\n-2\n", "", ""},
		{"v1 precedence", "print 2 + 3 * 4;", "14\n", "", ""},
		{"v1 grouping", "print (2 + 3) * 4;", "20\n", "", ""},
		{"v1 association", "print 10 - 3 - 2;", "5\n", "", ""},
		{"v1 character", "print 2 @ 3;", "", "1:9", "unexpected character"},
		{"v1 operand", "print 2 + ;", "", "1:11", "expected expression"},
		{"v1 terminator", "print 42", "", "1:9", "expected ';'"},
		{"v1 name", "print missing;", "", "1:7", "undefined name"},
		{"v1 duplicate", "let x = 1; let x = 2;", "", "1:16", "already declared"},
		{"v1 divisor", "print 8 / (2 - 2);", "", "1:9", "division by zero"},
		{"sum to five", "let limit=5; let current=1; let total=0;\nwhile current<=limit { total=total+current; current=current+1; }\nif total==15 { print true; } else { print false; }\nprint total;", "true\n15\n", "", ""},
		{"boolean literals", "print true; print false;", "true\nfalse\n", "", ""},
		{"precedence", "print 2+3*4==14; print (2+3)*4>=20; print 10-3-2!=6;", "true\ntrue\ntrue\n", "", ""},
		{"ordering", "print 2<2; print 2<=2; print 2>2; print 2>=2; print 3<4==true;", "false\ntrue\nfalse\ntrue\ntrue\n", "", ""},
		{"parenthesized equality", "print (2==2)!=false;", "true\n", "", ""},
		{"big integer equality", "print (99999999999999999999+1)==100000000000000000000; print -5/2;", "true\n-2\n", "", ""},
		{"assignment", "let x=1; x=x+4; print x;", "5\n", "", ""},
		{"shadow and update", "let x=1; { x=2; let x=10; x=x+1; print x; } print x;", "11\n2\n", "", ""},
		{"initializer reads parent", "let x=10; { let x=x+1; print x; } print x;", "11\n10\n", "", ""},
		{"true branch", "let temperature=31; if temperature>=30 { print true; } else { print missing; }", "true\n", "", ""},
		{"false branch", "if false {} else { print 2; } if false { print missing; }", "2\n", "", ""},
		{"factorial", "let n=4; let result=1; while n>1 { result=result*n; n=n-1; } print result;", "24\n", "", ""},
		{"fresh loop scope", "let x=0; while x<3 { let doubled=x*2; print doubled; x=x+1; }", "0\n2\n4\n", "", ""},
		{"zero iterations", "while false { print missing; }", "", "", ""},
		{"change to Boolean", "let value=42; value=false; print value;", "false\n", "", ""},
		{"change to integer", "let value=true; value=0; print value;", "0\n", "", ""},
		{"stored integer immutability", "let a=2; let b=a; b=b+1; print a; print b;", "2\n3\n", "", ""},
		{"integer operands", "print 1 + true;", "", "1:9", "integers"},
		{"unary operand", "print -true;", "", "1:7", "integer"},
		{"ordering operands", "print false < true;", "", "1:13", "integers"},
		{"equality operands", "print 1 == true;", "", "1:9", "same type"},
		{"comparison chain", "print 1 < 2 < 3;", "", "1:13", "integers"},
		{"if condition", "if 1 { print 1; }", "", "1:1", "if condition"},
		{"while condition", "while 1 { print 1; }", "", "1:1", "while condition"},
		{"condition changes type", "let a=true;\nwhile a { print 1; a=0; }\nprint 3;", "1\n", "2:1", "while condition"},
		{"unknown assignment target", "missing = 1;", "", "1:1", "undefined name"},
		{"rhs error precedes target", "x = 1 == true;", "", "1:7", "same type"},
		{"duplicate precedes rhs", "let x=1;\nlet x=missing;", "", "2:5", "already declared"},
		{"block duplicate", "{ let x = 1; let x = 2; }", "", "1:18", "already declared"},
		{"block lifetime", "{ let x = 1; } print x;", "", "1:22", "undefined name"},
		{"own initializer", "let x=x;", "", "1:7", "undefined name"},
		{"if needs block", "if true print 1;", "", "1:9", "expected '{'"},
		{"else needs block", "if false {} else print 1;", "", "1:18", "expected '{'"},
		{"while needs block", "while false print 1;", "", "1:13", "expected '{'"},
		{"else if unsupported", "if true {} else if false {}", "", "1:17", "expected '{'"},
		{"chained assignment", "x=y=3;", "", "1:4", "expected ';'"},
		{"missing closing brace", "if true {\nprint 1;", "", "2:9", "expected '}'"},
		{"late syntax error", "print 1; if true { print ; }", "", "1:26", "expected expression"},
		{"skipped syntax error", "print 1;\nif false { print ; }", "", "2:18", "expected expression"},
		{"late lexer error", "print 1;\nif false { @ }", "", "2:12", "unexpected character"},
		{"selected branch error", "print 1;\nif true { print missing; }\nprint 3;", "1\n", "2:17", "undefined name"},
		{"loop body error", "while true { print 4; print 1/0; } print 7;", "4\n", "1:30", "division by zero"},
		{"reserved word", "let while=2;", "", "1:5", "identifier"},
		{"whole identifiers", "let while2=007; let If=2; print while2-If;", "5\n", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "program.aml")
			if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, path)
			var out, diag bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &diag
			err := cmd.Run()

			if ctx.Err() != nil || cmd.ProcessState == nil {
				t.Fatalf("command did not finish: %v", err)
			}
			if out.String() != tc.output {
				t.Fatalf("stdout %q, want %q", out.String(), tc.output)
			}

			if tc.problem == "" {
				if err != nil || diag.Len() != 0 {
					t.Fatalf("status %v, stderr %q", err, diag.String())
				}
				return
			}

			if cmd.ProcessState.ExitCode() <= 0 ||
				!strings.HasPrefix(diag.String(), path+":"+tc.position+":") ||
				!strings.Contains(diag.String(), tc.problem) ||
				strings.Count(diag.String(), "\n") != 1 {
				t.Fatalf("status %v, stderr %q, want %s %s", err, diag.String(), tc.position, tc.problem)
			}
		})
	}
}

func TestV3Grouping(t *testing.T) {
	parse := func(t *testing.T, source string) []Stmt {
		t.Helper()
		tokens, err := lex([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		stmts, err := NewParser(tokens).Parse()
		if err != nil {
			t.Fatal(err)
		}
		return stmts
	}

	printExpr := func(t *testing.T, source string) Expr {
		t.Helper()
		stmts := parse(t, source)
		if len(stmts) != 1 {
			t.Fatalf("got %d statements, want 1", len(stmts))
		}
		stmt, ok := stmts[0].(PrintStmt)
		if !ok {
			t.Fatalf("got %T, want PrintStmt", stmts[0])
		}
		return stmt.expr
	}

	wantBinary := func(t *testing.T, expr Expr, kind TokenKind) BinaryExpr {
		t.Helper()
		node, ok := expr.(BinaryExpr)
		if !ok || node.token.Kind != kind {
			t.Fatalf("got %#v, want BinaryExpr with operator %q", expr, kind)
		}
		return node
	}

	t.Run("AND binds tighter than OR", func(t *testing.T) {
		root := wantBinary(t, printExpr(t, "print true || false && !false;"), OR)
		and := wantBinary(t, root.rightChild, AND)
		not, ok := and.rightChild.(UnaryExpr)
		if !ok || not.token.Kind != NOT {
			t.Fatalf("got %#v, want unary NOT", and.rightChild)
		}
	})

	t.Run("parentheses override precedence", func(t *testing.T) {
		root := wantBinary(t, printExpr(t, "print (true || false) && false;"), AND)
		wantBinary(t, root.leftChild, OR)
	})

	for _, tc := range []struct {
		source string
		kind   TokenKind
	}{
		{"print a || b || c;", OR},
		{"print a && b && c;", AND},
	} {
		t.Run(tc.source, func(t *testing.T) {
			root := wantBinary(t, printExpr(t, tc.source), tc.kind)
			left := wantBinary(t, root.leftChild, tc.kind)

			for i, expr := range []Expr{left.leftChild, left.rightChild, root.rightChild} {
				want := []string{"a", "b", "c"}[i]
				name, ok := expr.(NameExpr)
				if !ok || name.token.Text != want {
					t.Fatalf("got %#v, want name %q", expr, want)
				}
			}
		})
	}

	for _, source := range []string{
		"let flag = true || false;",
		"flag = true && false;",
		"if true || false {}",
		"while true && false {}",
	} {
		t.Run(source, func(t *testing.T) {
			parse(t, source)
		})
	}
}

func TestV3Acceptance(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "amlang")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}

	for _, tc := range []struct {
		name, source, stdout, position, problem string
	}{
		{
			name:   "skip both right operands",
			source: "print false && missing; print true || missing;",
			stdout: "false\ntrue\n",
		},
		{
			name:     "runtime error preserves earlier output",
			source:   "print 1;\nprint !0;\nprint 3;",
			stdout:   "1\n",
			position: "2:7",
			problem:  "! requires a Boolean",
		},
		{
			name:     "syntax error in skipped operand prevents execution",
			source:   "print 1;\nprint false && (1 + );",
			position: "2:21",
			problem:  "expected expression",
		},
		{
			name:     "OR rejects integer before looking up right operand",
			source:   "print 0 || missing;",
			position: "1:9",
			problem:  "|| requires a Boolean",
		},
		{
			name: "V3 full program",
			source: `let current = 0;
let limit = 5;
let enabled = true;

while enabled && current < limit {
    current = current + 1;

    if current == 2 || current == 4 {
        print current;
    }
}

print !(current < limit);
print false && missing;`,
			stdout: "2\n4\ntrue\nfalse\n",
		},
		// Successful programs.
		{"NOT chains", "print !false; print !true; print !!false; print !!!false;", "true\nfalse\nfalse\ntrue\n", "", ""},
		{"AND truth table", "print true&&true; print true&&false; print false&&true; print false&&false;", "true\nfalse\nfalse\nfalse\n", "", ""},
		{"OR truth table", "print true||true; print true||false; print false||true; print false||false;", "true\ntrue\ntrue\nfalse\n", "", ""},
		{"logical precedence", "print true || false && false; print (true || false) && false;", "true\nfalse\n", "", ""},
		{"mixed precedence", "print 2+3*4==14 && 5>2 || false; print !(2==3); print true!=false;", "true\ntrue\ntrue\n", "", ""},
		{"skip integer operands", "print false && 123; print true || 123;", "false\ntrue\n", "", ""},
		{"skip runtime failures", "print false && (1==true); print true || (1/0==0);", "false\ntrue\n", "", ""},
		{"division guard", "let d=0; print d!=0 && 10/d>2; d=2; print d!=0 && 10/d>2;", "false\ntrue\n", "", ""},
		{"assignment and shadowing", "let a=false||true; a=a&&!false; { let a=!a; print a; } print a;", "false\ntrue\n", "", ""},
		{"logical if condition", "if true && !false { print 1; } else { print missing; }", "1\n", "", ""},
		{"logical while condition", "let i=0; while i<2 && true { let local=i; print local; i=i+1; }", "0\n1\n", "", ""},
		{"skip loop body", "while false && missing { print missing; }", "", "", ""},
		{"NOT beside not-equal", "print !false!=false; print -5/2;", "true\n-2\n", "", ""},

		// Failing programs.
		{"NOT integer", "print !1;", "", "1:7", "! requires a Boolean"},
		{"NOT missing name", "print !missing;", "", "1:8", "undefined name missing"},
		{"NOT binds before equality", "print !2 == 3;", "", "1:7", "! requires a Boolean"},
		{"AND checks left type first", "print 1 && missing;", "", "1:9", "&& requires a Boolean"},
		{"AND rejects reached integer", "print true && 123;", "", "1:12", "&& requires a Boolean"},
		{"OR rejects reached integer", "print false || 123;", "", "1:13", "|| requires a Boolean"},
		{"AND reaches missing name", "print true && missing;", "", "1:15", "undefined name missing"},
		{"OR reaches missing name", "print false || missing;", "", "1:16", "undefined name missing"},
		{"AND propagates left error", "print missing && false;", "", "1:7", "undefined name missing"},
		{"AND propagates division error", "print true && 1/0==0;", "", "1:16", "division by zero"},
		{"addition still evaluates right", "print 1 + missing;", "", "1:11", "undefined name missing"},
		{"lone ampersand", "print true & false;", "", "1:12", "unexpected character '&'"},
		{"lone pipe", "print true | false;", "", "1:12", "unexpected character '|'"},
		{"split ampersands", "print true & & false;", "", "1:12", "unexpected character '&'"},
		{"lexer checks skipped source", "print 1;\nprint true || @;", "", "2:15", "unexpected character '@'"},
		{"missing NOT operand", "print !;", "", "1:8", "expected expression"},
		{"missing AND operand", "print true &&;", "", "1:14", "expected expression"},
		{"missing OR operand", "print false ||;", "", "1:15", "expected expression"},
		{"missing final semicolon", "print true || false", "", "1:20", "expected ';'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "program.aml")
			if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			var out, diag bytes.Buffer
			cmd := exec.CommandContext(ctx, bin, path)
			cmd.Stdout, cmd.Stderr = &out, &diag
			err := cmd.Run()
			if ctx.Err() != nil || cmd.ProcessState == nil {
				t.Fatalf("could not run amlang: %v, stderr %q", err, diag.String())
			}
			if got := out.String(); got != tc.stdout {
				t.Fatalf("stdout %q, want %q", got, tc.stdout)
			}

			if tc.problem == "" {
				if err != nil || diag.Len() != 0 {
					t.Fatalf("status %v, stderr %q; want success and empty stderr", err, diag.String())
				}
				return
			}

			want := path + ":" + tc.position + ": " + tc.problem + "\n"
			if cmd.ProcessState.ExitCode() <= 0 || diag.String() != want {
				t.Fatalf("status %v, stderr %q; want nonzero exit and %q", err, diag.String(), want)
			}
		})
	}
}
