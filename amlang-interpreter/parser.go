package main

import "fmt"

type Parser struct {
	tokens     []Token
	currentIdx int
	inFunction bool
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

func (p *Parser) call(name Token) (Expr, error) {
	p.advance() //	consume '('
	callExpr := CallExpr{
		token: name,
	}

	if p.peek().Kind != RIGHT_PARANTHESIS {
		for {
			arg, err := p.LogicalOR()
			if err != nil {
				return nil, err
			}
			callExpr.arguments = append(callExpr.arguments, arg)

			if p.peek().Kind != COMMA {
				break
			}
			p.advance() // consume ',' and require another argument
		}
	}

	if tok := p.peek(); tok.Kind != RIGHT_PARANTHESIS {
		return nil, tok.problem("expected ')'")
	}
	p.advance() // consume ')'

	return callExpr, nil
}

func (p *Parser) primary() (Expr, error) {
	switch tok := p.peek(); tok.Kind {
	case IDENTIFIER: //	leaf
		if tok = p.advance(); p.peek().Kind == LEFT_PARANTHESIS {
			return p.call(tok)
		}
		return NameExpr{token: tok}, nil
	case INTEGER: //	leaf
		return IntegerExpr{token: p.advance()}, nil
	case TRUE, FALSE: //	leaf
		return BooleanExpr{token: p.advance()}, nil
	case LEFT_PARANTHESIS:
		p.advance() //	consume "("
		inner, err := p.LogicalOR()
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

	op := p.peek()

	switch op.Kind {
	case NOT, SUBTRACT:
		p.advance()
		child, err := p.Prefix()
		if err != nil {
			return nil, err
		}
		return UnaryExpr{token: op, child: child}, nil
	default:
		return p.primary()
	}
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

func (p *Parser) Comparison() (Expr, error) {
	left, err := p.Sum()

	if err != nil {
		return nil, err
	}

	for p.peek().Kind == LESS || p.peek().Kind == LESS_EQUAL ||
		p.peek().Kind == GREATER || p.peek().Kind == GREATER_EQUAL {
		op := p.advance()
		right, err := p.Sum()

		if err != nil {
			return nil, err
		}

		left = BinaryExpr{leftChild: left, token: op, rightChild: right}
	}

	return left, nil
}

func (p *Parser) Equality() (Expr, error) {
	left, err := p.Comparison()

	if err != nil {
		return nil, err
	}

	for p.peek().Kind == EQUAL_EQUAL || p.peek().Kind == NOT_EQUAL {
		op := p.advance()
		right, err := p.Comparison()

		if err != nil {
			return nil, err
		}

		left = BinaryExpr{leftChild: left, token: op, rightChild: right}
	}

	return left, nil
}

func (p *Parser) block() (BlockStmt, error) {
	open := p.peek()

	if open.Kind != LEFT_BRACE {
		return BlockStmt{}, open.problem("expected '{'")
	}

	p.advance() //	consume "{"

	block := BlockStmt{open: open}

	for p.peek().Kind != RIGHT_BRACE {
		if p.peek().Kind == EOF {
			return BlockStmt{}, p.peek().problem("expected '}'")
		}
		stmt, err := p.statement()
		if err != nil {
			return BlockStmt{}, err
		}
		block.body = append(block.body, stmt)
	}

	p.advance() //	consume "}"
	return block, nil
}

func (p *Parser) statement() (Stmt, error) {
	start := p.peek()
	switch start.Kind {

	case LEFT_BRACE:
		return p.block()

	case PRINT:
		p.advance() //	Consume "print"

		expr, err := p.LogicalOR()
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

		expr, err := p.LogicalOR()
		if err != nil {
			return nil, err
		}

		end := p.peek()
		if end.Kind != SEMI_COLON {
			return nil, fmt.Errorf("%d:%d: expected ';'", end.Line, end.Column)
		}
		p.advance() //	consume ";"
		return DeclarationStmt{name: identifier, initializer: expr}, nil

	case IDENTIFIER:
		target := p.advance()

		if p.peek().Kind != EQUAL {
			return nil, fmt.Errorf("%d:%d: expected '='", p.peek().Line, p.peek().Column)
		}

		p.advance() //	consume "="

		expr, err := p.LogicalOR()
		if err != nil {
			return nil, err
		}

		end := p.peek()
		if end.Kind != SEMI_COLON {
			return nil, fmt.Errorf("%d:%d: expected ';'", end.Line, end.Column)
		}
		p.advance() //	consume ";"
		return AssignmentStmt{name: target, value: expr}, nil

	case IF:
		keyword := p.advance() //	consume 'if'

		condition, err := p.LogicalOR()
		if err != nil {
			return nil, err
		}

		thenBlock, err := p.block()
		if err != nil {
			return nil, err
		}

		ifStmt := IfStmt{
			keyword:   keyword,
			condition: condition,
			thenBlock: thenBlock,
		}

		if p.peek().Kind == ELSE {
			p.advance() //	consume 'else'

			elseBlock, err := p.block()
			if err != nil {
				return nil, err
			}
			ifStmt.elseBlock = &elseBlock
		}

		return ifStmt, nil

	case WHILE:
		keyword := p.advance()

		condition, err := p.LogicalOR()
		if err != nil {
			return nil, err
		}

		body, err := p.block()
		if err != nil {
			return nil, err
		}

		return WhileStmt{
			keyword:   keyword,
			condition: condition,
			body:      body,
		}, nil

	case RETURN:
		if !p.inFunction {
			return nil, fmt.Errorf("%d:%d: return outside function", start.Line, start.Column)
		}

		keyword := p.advance() //	Consume "return"

		expr, err := p.LogicalOR()
		if err != nil {
			return nil, err
		}

		end := p.peek()
		if end.Kind != SEMI_COLON {
			return nil, fmt.Errorf("%d:%d: expected ';'", end.Line, end.Column)
		}

		p.advance() //	consume ";"

		return ReturnStmt{keyword: keyword, body: expr}, nil

	case FN:
		return nil, start.problem("function must be top-level")

	default:
		return nil, fmt.Errorf("%d:%d: expected statement", start.Line, start.Column)

	}
}

func (p *Parser) Parse() ([]Stmt, error) {
	var statements []Stmt

	for p.peek().Kind != EOF {
		var stmt Stmt
		var err error

		if p.peek().Kind == FN {
			stmt, err = p.function()
		} else {
			stmt, err = p.statement()
		}

		if err != nil {
			return nil, err
		}
		statements = append(statements, stmt)
	}

	return statements, nil
}

func (p *Parser) function() (FunctionStmt, error) {
	p.advance() //	consume "FN"

	if tok := p.peek(); tok.Kind != IDENTIFIER {
		return FunctionStmt{}, tok.problem("expected identifier")
	}

	name := p.advance()

	if tok := p.peek(); tok.Kind != LEFT_PARANTHESIS {
		return FunctionStmt{}, tok.problem("expected '('")
	}
	p.advance() //	consume "("

	var parameters []Token
	var paramMap = make(map[string]Token)

	if p.peek().Kind != RIGHT_PARANTHESIS {
		for {
			tok := p.peek()
			if tok.Kind != IDENTIFIER {
				return FunctionStmt{}, tok.problem("expected parameter")
			}
			param := p.advance()

			if _, found := paramMap[param.Text]; found {
				return FunctionStmt{}, tok.problem("duplicate parameter " + param.Text)
			}

			paramMap[param.Text] = param
			parameters = append(parameters, param)

			if p.peek().Kind != COMMA {
				break
			}
			p.advance()
		}
	}

	if tok := p.peek(); tok.Kind != RIGHT_PARANTHESIS {
		return FunctionStmt{}, tok.problem("expected ')'")
	}
	p.advance()

	p.inFunction = true
	block, err := p.block()
	p.inFunction = false

	if err != nil {
		return FunctionStmt{}, err
	}

	return FunctionStmt{name: name, parameters: parameters, body: block}, nil
}

func (p *Parser) LogicalAND() (Expr, error) {
	left, err := p.Equality()
	if err != nil {
		return nil, err
	}

	for p.peek().Kind == AND {
		op := p.advance()
		right, err := p.Equality()
		if err != nil {
			return nil, err
		}

		left = BinaryExpr{leftChild: left, token: op, rightChild: right}
	}

	return left, nil

}

func (p *Parser) LogicalOR() (Expr, error) {
	left, err := p.LogicalAND()
	if err != nil {
		return nil, err
	}

	for p.peek().Kind == OR {
		op := p.advance()
		right, err := p.LogicalAND()
		if err != nil {
			return nil, err
		}

		left = BinaryExpr{leftChild: left, token: op, rightChild: right}
	}

	return left, nil
}
