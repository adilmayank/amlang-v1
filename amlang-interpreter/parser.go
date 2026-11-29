package main

import "fmt"

type Parser struct {
	tokens     []Token
	currentIdx int
}

func NewParser(tokens []Token) *Parser {
	return &Parser{
		tokens:     tokens,
		currentIdx: 0,
	}
}

func (p *Parser) peek() Token {
	return p.tokens[p.currentIdx]
}

func (p *Parser) advance() Token {

	token := p.tokens[p.currentIdx]
	p.currentIdx++

	return token
}

func (p *Parser) primary() (Expr, error) {
	switch tok := p.peek(); tok.Kind {
	case IDENTIFIER: //	leaf
		return NameExpr{token: p.advance()}, nil
	case INTEGER: //	leaf
		return IntegerExpr{token: p.advance()}, nil
	case LEFT_PARANTHESIS:
		p.advance() //	consume "("
		inner, err := p.Sum()
		if err != nil {
			return nil, err
		}

		close := p.peek()
		if close.Kind != RIGHT_PARANTHESIS {
			return nil, fmt.Errorf("%d: %d: expected ')'", close.Line, close.Column)
		}

		p.advance() //	consume ")"
		return inner, nil
	default:
		return nil, fmt.Errorf("%d:%d: expected expression", tok.Line, tok.Column)
	}
}

func (p *Parser) Prefix() (Expr, error) {
	if p.peek().Kind != SUBTRACT {
		return p.primary()
	}

	op := p.advance()
	child, err := p.Prefix()
	if err != nil {
		return nil, err
	}

	return UnaryExpr{token: op, child: child}, nil
}

func (p *Parser) Sum() (Expr, error) {
	left, err := p.Product()
	if err != nil {
		return nil, err
	}

	for p.peek().Kind == ADD || p.peek().Kind == SUBTRACT {
		op := p.advance()
		right, err := p.Product()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{leftChild: left, token: op, rightChild: right}
	}

	return left, nil
}

func (p *Parser) Product() (Expr, error) {
	left, err := p.Prefix()
	if err != nil {
		return nil, err
	}

	for p.peek().Kind == MULITPLY || p.peek().Kind == DIVIDE {
		op := p.advance()
		right, err := p.Prefix()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{leftChild: left, token: op, rightChild: right}
	}

	return left, nil

}

func (p *Parser) statement() (Stmt, error) {
	start := p.peek()
	switch start.Kind {
	case PRINT:
		p.advance() //	Consume "print"

		expr, err := p.Sum()
		if err != nil {
			return nil, err
		}

		end := p.peek()
		if end.Kind != SEMI_COLON {
			return nil, fmt.Errorf("%d:%d: expected ';'", end.Line, end.Column)
		}
		p.advance() //	consume ";"
		return PrintStmt{expr: expr}, nil

	case LET:
		p.advance() //	Consume "let"

		identifier := p.advance()
		if identifier.Kind != IDENTIFIER {
			return nil, fmt.Errorf("%d:%d: expected an identifier", identifier.Line, identifier.Column)
		}

		if p.peek().Kind != EQUAL {
			return nil, fmt.Errorf("%d:%d: expected '='", p.peek().Line, p.peek().Column)
		}
		p.advance() //	consume "="

		expr, err := p.Sum()
		if err != nil {
			return nil, err
		}

		end := p.peek()
		if end.Kind != SEMI_COLON {
			return nil, fmt.Errorf("%d:%d: expected ';'", end.Line, end.Column)
		}
		p.advance() //	consume ";"
		return DeclarationStmt{name: identifier, initializer: expr}, nil

	default:
		return nil, fmt.Errorf("%d:%d: expected statement", start.Line, start.Column)

	}
}

func (p *Parser) Parse() ([]Stmt, error) {
	var statements []Stmt

	for p.peek().Kind != EOF {
		stmt, err := p.statement()
		if err != nil {
			return nil, err
		}
		statements = append(statements, stmt)
	}

	return statements, nil
}
