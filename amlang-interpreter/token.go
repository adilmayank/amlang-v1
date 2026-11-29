package main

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
)
