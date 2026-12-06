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
		{"late lexer error", "print 1;\nif false { ! }", "", "2:12", "unexpected character"},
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
