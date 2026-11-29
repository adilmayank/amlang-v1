package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--web" {
		if err := serveWeb(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: amlang <source-file>")
		return 1
	}

	path := args[0]
	file, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fileBytes := []byte(file)
	if err := runSource(fileBytes, stdout); err != nil {
		fmt.Fprintf(stderr, "%s:%v\n", path, err)
		return 1
	}
	return 0
}

func runSource(source []byte, out io.Writer) error {
	return runProgram(source, out, nil)
}

func runProgram(source []byte, out io.Writer, report *runReport) error {
	if report != nil {
		report.Phase = "lexer"
	}
	tokens, err := lex(source)
	if err != nil {
		return err
	}
	if report != nil {
		report.Tokens = tokens
		report.Phase = "parser"
	}
	stmts, err := NewParser(tokens).Parse()
	if err != nil {
		return err
	}
	if report == nil {
		return execute(stmts, out)
	}
	report.Statements = describeProgram(stmts)
	report.Phase = "evaluation"
	if err := executeObserved(stmts, out, &report.Trace); err != nil {
		return err
	}
	report.Phase = "complete"
	return nil
}
