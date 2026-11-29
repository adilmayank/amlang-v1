package main

import (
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
