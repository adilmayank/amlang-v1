package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWebSamples(t *testing.T) {
	dir := t.TempDir()
	handler := newWebHandler(dir)
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, httptest.NewRequest(http.MethodGet, path, nil))
		return result
	}
	if page := get("/"); page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Interpreter workbench") {
		t.Fatalf("page response: status %d, body %q", page.Code, page.Body)
	}
	if script := get("/assets/app.js"); script.Code != http.StatusOK {
		t.Fatalf("script response: status %d", script.Code)
	}
	if list := get("/api/samples"); list.Code != http.StatusOK || strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatalf("initial sample list: status %d, body %q", list.Code, list.Body)
	}
	source := "print 14;\r\n"
	if err := os.WriteFile(filepath.Join(dir, "sample file.aml"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	if list := get("/api/samples"); list.Code != http.StatusOK || strings.TrimSpace(list.Body.String()) != `["sample file.aml"]` {
		t.Fatalf("refetched sample list: status %d, body %q", list.Code, list.Body)
	}
	if sample := get("/api/samples/sample%20file.aml"); sample.Code != http.StatusOK || sample.Body.String() != source {
		t.Fatalf("sample response: status %d, body %q", sample.Code, sample.Body)
	}
	if notes := get("/api/samples/notes.txt"); notes.Code != http.StatusNotFound {
		t.Fatalf("non-sample response: status %d", notes.Code)
	}
}

func TestWebEvaluation(t *testing.T) {
	handler := newWebHandler(t.TempDir())
	run := func(source string) runReport {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(source)))
		if response.Code != http.StatusOK {
			t.Fatalf("run response: status %d, body %q", response.Code, response.Body)
		}
		var report runReport
		if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}

	report := run("let x=2; print -x + 3 * 4;")
	if report.Phase != "complete" || report.Error != "" || report.Output != "10\n" {
		t.Fatalf("phase %q, output %q, error %q", report.Phase, report.Output, report.Error)
	}
	if len(report.Tokens) == 0 || report.Tokens[len(report.Tokens)-1].Kind != EOF || len(report.Statements) != 2 {
		t.Fatalf("unexpected token stream or statements: %+v", report)
	}
	root := report.Statements[1].Children[0]
	if root.Text != "+" || root.Children[0].Kind != "unary" || root.Children[1].Text != "*" {
		t.Fatalf("unexpected syntax tree: %+v", root)
	}
	var values []string
	for _, step := range report.Trace {
		values = append(values, step.Value)
	}
	want := []string{"2", "2", "2", "-2", "3", "4", "12", "10", "10"}
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("trace values = %v, want %v", values, want)
	}
	if report.Trace[7].NodeID != root.ID || report.Trace[8].NodeID != report.Statements[1].ID {
		t.Fatal("trace steps do not match the AST nodes")
	}

	for _, tc := range []struct {
		source, phase, output, diagnostic string
	}{
		{"print 1;\n@", "lexer", "", "2:1: unexpected character '@'"},
		{"print 1;\nprint ;", "parser", "", "2:7: expected expression"},
		{"print 1;\nprint missing;\nprint 3;", "evaluation", "1\n", "2:7: undefined name missing"},
	} {
		got := run(tc.source)
		if got.Phase != tc.phase || got.Output != tc.output || got.Error != tc.diagnostic {
			t.Errorf("phase %q, output %q, error %q", got.Phase, got.Output, got.Error)
		}
		if tc.phase == "evaluation" {
			if len(got.Statements) != 3 || len(got.Trace) != 4 || got.Trace[3].Statement != 2 {
				t.Errorf("expected execution to stop at the second statement, got trace %+v", got.Trace)
			}
		} else if len(got.Trace) != 0 {
			t.Errorf("execution began during the %s phase", tc.phase)
		}
	}
}

func TestV4WorkbenchCallTrace(t *testing.T) {
	const source = `print false && missing();
print f(1);
fn f(x) { return x + 1; }
fn unused() { print 99; }`
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(source))
	newWebHandler(t.TempDir()).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body)
	}
	var report runReport
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Phase != "complete" || report.Error != "" || report.Output != "false\n2\n" {
		t.Fatalf("phase = %q, output = %q, error = %q", report.Phase, report.Output, report.Error)
	}
	if len(report.Statements) != 4 {
		t.Fatalf("got %d syntax trees, want 4", len(report.Statements))
	}
	owners := make(map[string]int)
	var visit func(treeNode, int)
	visit = func(node treeNode, statement int) {
		owners[node.ID] = statement
		for _, child := range node.Children {
			visit(child, statement)
		}
	}
	for i, node := range report.Statements {
		visit(node, i+1)
	}
	skipped := report.Statements[0].Children[0].Children[1]
	if skipped.Kind != "call" || skipped.Text != "missing" {
		t.Fatalf("skipped call is missing from the syntax tree: %+v", skipped)
	}
	var kinds []string
	var statements []int
	for _, step := range report.Trace {
		if owner, ok := owners[step.NodeID]; !ok || owner != step.Statement {
			t.Fatalf("trace step references a node outside its owning statement: %+v", step)
		}
		if step.NodeID == skipped.ID {
			t.Fatalf("short-circuited call appeared in the trace: %+v", step)
		}
		kinds = append(kinds, step.Kind)
		statements = append(statements, step.Statement)
	}
	if want := "boolean,binary,print,integer,enter,name,integer,binary,return,call,print"; strings.Join(kinds, ",") != want {
		t.Fatalf("trace kinds = %v, want %s", kinds, want)
	}
	if want := []int{1, 1, 1, 2, 3, 3, 3, 3, 3, 2, 2}; !reflect.DeepEqual(statements, want) {
		t.Fatalf("trace statements = %v, want %v", statements, want)
	}
}

func TestWorkbenchRecursiveCallStack(t *testing.T) {
	const source = `fn down(n) {
    if n == 0 { return 10; }
    n = n - 1;
    return down(n) + 1;
}
print down(2);`
	var out bytes.Buffer
	var report runReport
	if err := runProgram([]byte(source), &out, &report); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "12\n" {
		t.Fatalf("output = %q, want 12", got)
	}
	if len(report.CallFrames) != 3 {
		t.Fatalf("call frames = %+v, want three invocations", report.CallFrames)
	}
	var entries, returns []int
	for i, step := range report.Trace {
		switch step.Kind {
		case "enter":
			iFrame := len(entries)
			if iFrame >= len(report.CallFrames) || step.FrameID != iFrame+1 || step.Depth != iFrame+1 {
				t.Fatalf("unexpected entry frame: %+v", step)
			}
			frame := report.CallFrames[iFrame]
			line, column := 4, 12
			if iFrame == 0 {
				line, column = 6, 7
			}
			if frame.ParentID != iFrame || frame.Name != "down" || frame.Line != line || frame.Column != column {
				t.Fatalf("frame %d has unexpected call site or parent: %+v", iFrame+1, frame)
			}
			entries = append(entries, i)
		case "return":
			returns = append(returns, step.Depth)
		}
	}
	if len(entries) != 3 || !reflect.DeepEqual(returns, []int{3, 2, 1}) {
		t.Fatalf("entries = %v, return depths = %v", entries, returns)
	}
	outer := report.CallFrames[0].Parameters
	if len(outer) != 1 || outer[0].Name != "n" || len(outer[0].Values) != 2 {
		t.Fatalf("outer parameter history = %+v", outer)
	}
	initial, updated := outer[0].Values[0], outer[0].Values[1]
	if initial.Step != entries[0] || initial.Value != "2" || updated.Value != "1" ||
		updated.Step <= initial.Step || updated.Step >= entries[1] ||
		report.Trace[updated.Step].Kind != "assign" || report.Trace[updated.Step].FrameID != 1 {
		t.Fatalf("unexpected history for n: %+v", outer[0].Values)
	}
	if last := report.Trace[len(report.Trace)-1]; last.FrameID != 0 || last.Depth != 0 || last.Kind != "print" {
		t.Fatalf("last step = %+v, want the program print at depth zero", last)
	}
}

func TestWorkbenchRetainsCallStackOnError(t *testing.T) {
	const source = `fn a() { return b(); }
fn b() { return missing(); }
print a();`
	var out bytes.Buffer
	var report runReport
	if err := runProgram([]byte(source), &out, &report); err == nil || !strings.Contains(err.Error(), "undefined function missing") {
		t.Fatalf("runProgram error = %v, want undefined function", err)
	}
	if len(report.CallFrames) != 2 {
		t.Fatalf("call frames = %+v, want only the two entered calls", report.CallFrames)
	}
	last := report.Trace[len(report.Trace)-1]
	if last.Statement != 3 || last.Kind != "print" || last.Error == "" || last.Depth != 2 || last.FrameID != 2 {
		t.Fatalf("last error step lost the active call stack: %+v", last)
	}
}

func TestV2Report(t *testing.T) {
	source := []byte(
		"let i=0;" +
			"while i<2 {" +
			"if i==0 { print false; } " +
			"else { print true; }" +
			"i=i+1;" +
			"}" +
			"if false { print missing; }",
	)

	var out bytes.Buffer
	var report runReport

	err := runProgram(source, &out, &report)
	if err != nil {
		t.Fatal(err)
	}
	if report.Phase != "complete" {
		t.Fatalf("phase = %q, want complete", report.Phase)
	}
	if got, want := out.String(), "false\ntrue\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}

	// Map every AST node ID to its top-level statement.
	nodeOwner := make(map[string]int)

	var visit func(treeNode, int)
	visit = func(node treeNode, owner int) {
		if node.ID == "" {
			t.Fatal("AST node has empty ID")
		}
		if previous := nodeOwner[node.ID]; previous != 0 {
			t.Fatalf(
				"duplicate AST node ID %q in statements %d and %d",
				node.ID,
				previous,
				owner,
			)
		}

		nodeOwner[node.ID] = owner

		for _, child := range node.Children {
			visit(child, owner)
		}
	}

	for index, node := range report.Statements {
		visit(node, index+1)
	}

	if len(report.Statements) != 3 {
		t.Fatalf(
			"got %d top-level statements, want 3",
			len(report.Statements),
		)
	}
	if report.Statements[1].Kind != "while" {
		t.Fatalf(
			"second statement kind = %q, want while",
			report.Statements[1].Kind,
		)
	}

	// Third top-level statement:
	// if → then block → print → name missing
	skipped := report.Statements[2].
		Children[1].
		Children[0].
		Children[0]

	if skipped.Kind != "name" || skipped.Text != "missing" {
		t.Fatalf(
			"skipped name missing from AST: %+v",
			skipped,
		)
	}

	var conditions []string
	var branches []string
	var printed []string

	for _, step := range report.Trace {
		owner := nodeOwner[step.NodeID]
		if owner == 0 {
			t.Fatalf(
				"trace references unknown node: %+v",
				step,
			)
		}
		if owner != step.Statement {
			t.Fatalf(
				"trace statement mismatch: %+v",
				step,
			)
		}
		if step.Text == "missing" {
			t.Fatalf(
				"skipped name appeared in trace: %+v",
				step,
			)
		}

		switch {
		case step.Text == "<":
			conditions = append(conditions, step.Value)
		case step.Text == "==":
			branches = append(branches, step.Value)
		case step.Kind == "print":
			printed = append(printed, step.Value)
		}
	}

	if got, want := strings.Join(conditions, ","), "true,true,false"; got != want {
		t.Fatalf("loop conditions = %q, want %q", got, want)
	}
	if got, want := strings.Join(branches, ","), "true,false"; got != want {
		t.Fatalf("if conditions = %q, want %q", got, want)
	}
	if got, want := strings.Join(printed, ","), "false,true"; got != want {
		t.Fatalf("printed values = %q, want %q", got, want)
	}
}

func TestV3Report(t *testing.T) {
	handler := newWebHandler(t.TempDir())

	for _, tc := range []struct {
		name, source, operator, want string
	}{
		{"AND skips right", "print false && missing;", "&&", "false"},
		{"OR skips right", "print true || missing;", "||", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(tc.source))
			handler.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status %d, body %q", response.Code, response.Body.String())
			}

			var report runReport
			if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if report.Phase != "complete" || report.Error != "" || report.Output != tc.want+"\n" {
				t.Fatalf("phase %q, output %q, error %q", report.Phase, report.Output, report.Error)
			}

			if len(report.Statements) != 1 || len(report.Statements[0].Children) != 1 {
				t.Fatalf("expected one print statement with one expression, got %+v", report.Statements)
			}
			printNode := report.Statements[0]
			root := printNode.Children[0]
			if root.Kind != "binary" || root.Text != tc.operator || len(root.Children) != 2 {
				t.Fatalf("unexpected operator node: %+v", root)
			}

			right := root.Children[1]
			if right.Kind != "name" || right.Text != "missing" {
				t.Fatalf("expected missing in the AST, got %+v", right)
			}

			wantIDs := []string{root.Children[0].ID, root.ID, printNode.ID}
			if len(report.Trace) != len(wantIDs) {
				t.Fatalf("got %d trace entries, want %d", len(report.Trace), len(wantIDs))
			}
			for i, step := range report.Trace {
				if step.NodeID == right.ID {
					t.Fatalf("skipped operand appeared in the trace: %+v", step)
				}
				if step.NodeID != wantIDs[i] || step.Value != tc.want || step.Error != "" {
					t.Fatalf("trace[%d] = %+v, want node %q with value %q and no error",
						i, step, wantIDs[i], tc.want)
				}
			}
		})
	}
}
