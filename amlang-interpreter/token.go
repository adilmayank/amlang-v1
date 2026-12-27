package main

import "fmt"

type Token struct {
	Kind   TokenKind
	Text   string
	Line   int
	Column int
}

type TokenKind string

const (
	IDENTIFIER TokenKind = "identifier"
	INTEGER    TokenKind = "interger"
	LET        TokenKind = "let"
	PRINT      TokenKind = "print"

	EOF               TokenKind = "EOF"
	ADD               TokenKind = "+"
	SUBTRACT          TokenKind = "-"
	MULITPLY          TokenKind = "*"
	DIVIDE            TokenKind = "/"
	LEFT_PARANTHESIS  TokenKind = "("
	RIGHT_PARANTHESIS TokenKind = ")"
	EQUAL             TokenKind = "="
	SEMI_COLON        TokenKind = ";"

	TRUE  TokenKind = "true"
	FALSE TokenKind = "false"
	IF    TokenKind = "if"
	ELSE  TokenKind = "else"
	WHILE TokenKind = "while"

	NOT TokenKind = "!"

	AND TokenKind = "&&"
	OR  TokenKind = "||"

	LEFT_BRACE  TokenKind = "{"
	RIGHT_BRACE TokenKind = "}"

	EQUAL_EQUAL   TokenKind = "=="
	NOT_EQUAL     TokenKind = "!="
	LESS          TokenKind = "<"
	LESS_EQUAL    TokenKind = "<="
	GREATER       TokenKind = ">"
	GREATER_EQUAL TokenKind = ">="

	FN     TokenKind = "fn"
	RETURN TokenKind = "return"
	COMMA  TokenKind = ","
)

func (t Token) problem(message string) error {
	return fmt.Errorf(
		"%d:%d: %s",
		t.Line,
		t.Column,
		message,
	)
}
