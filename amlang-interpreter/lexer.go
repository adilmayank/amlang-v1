package main

import (
	"fmt"
	"unicode/utf8"
)

const TAB = "\t"
const CARRIAGE_RETURN = "\r"
const NEW_LINE = "\n"

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isNameStart(ch byte) bool {
	return ch == '_' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
}

func lex(source []byte) ([]Token, error) {

	var tokens []Token
	line, column := 1, 1

	for idx := 0; idx < len(source); {

		start := idx
		ch := source[idx]
		idx++

		var kind TokenKind

		switch {
		case ch == ' ' || ch == '\t':
			column++
			continue
		case ch == '\r' || ch == '\n':
			if ch == '\r' && idx < len(source) && source[idx] == '\n' {
				idx++
			}
			line++
			column = 1
			continue
		case isDigit(ch):
			for idx < len(source) && isDigit(source[idx]) {
				idx++
			}
			kind = INTEGER

		case isNameStart(ch):
			for idx < len(source) && (isNameStart(source[idx]) || isDigit(source[idx])) {
				idx++
			}

			switch term := string(source[start:idx]); term {
			case "let":
				kind = LET
			case "fn":
				kind = FN
			case "return":
				kind = RETURN
			case "print":
				kind = PRINT
			case "while":
				kind = WHILE
			case "true":
				kind = TRUE
			case "false":
				kind = FALSE
			case "if":
				kind = IF
			case "else":
				kind = ELSE
			default:
				kind = IDENTIFIER
			}
		case ch == '=' || ch == '<' || ch == '>':
			if idx < len(source) && source[idx] == '=' {
				idx++
			}
			kind = TokenKind(string(source[start:idx]))

		case ch == '!':
			kind = NOT

			if idx < len(source) && string(source[idx]) == string(EQUAL) {
				idx++
				kind = NOT_EQUAL
			}

		case ch == '&' || ch == '|':
			if idx >= len(source) || source[idx] != ch {
				bad, _ := utf8.DecodeRuneInString(string(source[start:]))
				return nil, fmt.Errorf("%d:%d: unexpected character %q", line, column, bad)
			}

			if ch == '&' {
				kind = TokenKind(AND)
			} else {
				kind = TokenKind(OR)
			}
			idx++
		case ch == '+' || ch == '-' || ch == '/' || ch == '*' ||
			ch == '(' || ch == ')' || ch == ';' || ch == '}' ||
			ch == '{' || ch == ',':
			kind = TokenKind(ch)

		default:
			bad, _ := utf8.DecodeRuneInString(string(source[start:]))
			return nil, fmt.Errorf("%d:%d: unexpected character %q", line, column, bad)
		}

		tokens = append(tokens, Token{
			Kind: kind, Text: string(source[start:idx]), Line: line, Column: column,
		})

		column += idx - start

	}

	return append(tokens, Token{Kind: EOF, Line: line, Column: column}), nil
}
