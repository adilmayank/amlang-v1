package main

import (
	"fmt"
	"io"
	"math/big"
)

type expressionObserver func(Expr, *big.Int, error)

func evaluate(expr Expr, env map[string]*big.Int) (*big.Int, error) {
	return evaluateObserved(expr, env, nil)
}

func evaluateObserved(expr Expr, env map[string]*big.Int, observe expressionObserver) (value *big.Int, err error) {
	if observe != nil {
		defer func() { observe(expr, value, err) }()
	}
	switch expr := expr.(type) {
	case IntegerExpr:
		n := new(big.Int)
		val, err := n.SetString(expr.token.Text, 10)
		if !err {
			return nil, fmt.Errorf("error setting to string")
		}
		return val, nil
	case NameExpr:
		val, ok := env[expr.token.Text]
		if !ok {
			return nil, fmt.Errorf("%d:%d: undefined name %s", expr.token.Line, expr.token.Column, expr.token.Text)
		}
		return val, nil
	case UnaryExpr:
		res, err := evaluateObserved(expr.child, env, observe)
		if err != nil {
			return nil, err
		}
		res = new(big.Int).Neg(res)
		return res, nil
	case BinaryExpr:
		left, err := evaluateObserved(expr.leftChild, env, observe)
		if err != nil {
			return nil, err
		}

		right, err := evaluateObserved(expr.rightChild, env, observe)
		if err != nil {
			return nil, err
		}

		switch expr.token.Kind {
		case DIVIDE:
			if right.Sign() == 0 {
				return nil, fmt.Errorf("%d:%d: division by zero",
					expr.token.Line, expr.token.Column)
			}
			return new(big.Int).Quo(left, right), nil
		case MULITPLY:
			return new(big.Int).Mul(left, right), nil
		case ADD:
			return new(big.Int).Add(left, right), nil
		case SUBTRACT:
			return new(big.Int).Sub(left, right), nil
		}
		return nil, fmt.Errorf("unknown binary operator %q", expr.token.Text)
	default:
		return nil, nil
	}
}

func execute(statements []Stmt, out io.Writer) error {
	return executeObserved(statements, out, nil)
}

func executeObserved(statements []Stmt, out io.Writer, trace *[]evaluationStep) error {
	stmtMap := make(map[string]*big.Int)
	for index, stmt := range statements {
		var observe expressionObserver
		if trace != nil {
			observe = func(expr Expr, value *big.Int, err error) {
				node, _ := describeExpression(expr)
				*trace = append(*trace, makeStep(index, node, value, err))
			}
		}
		value, err := executeStatement(stmt, stmtMap, out, observe)
		if trace != nil {
			node, _ := describeStatement(index, stmt)
			*trace = append(*trace, makeStep(index, node, value, err))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func executeStatement(stmt Stmt, env map[string]*big.Int, out io.Writer, observe expressionObserver) (*big.Int, error) {
	switch stmt := stmt.(type) {
	case DeclarationStmt:
		name := stmt.name.Text
		if _, found := env[name]; found {
			return nil, fmt.Errorf("%d:%d: identifier %s already declared", stmt.name.Line, stmt.name.Column, name)
		}
		value, err := evaluateObserved(stmt.initializer, env, observe)
		if err != nil {
			return nil, err
		}
		env[name] = value
		return value, nil
	case PrintStmt:
		value, err := evaluateObserved(stmt.expr, env, observe)
		if err != nil {
			return nil, err
		}
		if _, err := fmt.Fprintln(out, value); err != nil {
			return nil, err
		}
		return value, nil
	default:
		return nil, fmt.Errorf("unexpected statement %T", stmt)
	}
}
