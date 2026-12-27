package main

import (
	"fmt"
	"io"
	"math/big"
)

type expressionObserver func(Expr, Value, error)

type functionDefinition struct {
	declaration FunctionStmt
	sourceIndex int
}
type execution struct {
	out   io.Writer
	trace *[]evaluationStep
	top   int
}

func evaluate(expr Expr, env *Environment) (Value, error) {
	return evaluateObserved(expr, env, nil)
}

func applyBinary(op Token, left Value, right Value) (Value, error) {

	if op.Kind == EQUAL_EQUAL || op.Kind == NOT_EQUAL {
		if left.kind != right.kind {
			return Value{}, op.problem(
				op.Text + " requires operands of the same type",
			)
		}
		var equal bool
		switch left.kind {
		case intKind:
			equal = left.number.Cmp(right.number) == 0
		case boolKind:
			equal = left.truth == right.truth
		default:
			return Value{}, op.problem(
				"invalid equality operands",
			)
		}

		if op.Kind == NOT_EQUAL {
			equal = !equal
		}

		return boolValue(equal), nil
	}

	if left.kind != intKind || right.kind != intKind {
		return Value{}, op.problem(
			op.Text + " requires two integers",
		)
	}

	a := left.number
	b := right.number

	switch op.Kind {
	case ADD:
		return intValue(new(big.Int).Add(a, b)), nil

	case SUBTRACT:
		return intValue(new(big.Int).Sub(a, b)), nil

	case MULITPLY:
		return intValue(new(big.Int).Mul(a, b)), nil

	case DIVIDE:
		if b.Sign() == 0 {
			return Value{}, op.problem("division by zero")
		}
		return intValue(new(big.Int).Quo(a, b)), nil

	case LESS:
		return boolValue(a.Cmp(b) < 0), nil

	case LESS_EQUAL:
		return boolValue(a.Cmp(b) <= 0), nil

	case GREATER:
		return boolValue(a.Cmp(b) > 0), nil

	case GREATER_EQUAL:
		return boolValue(a.Cmp(b) >= 0), nil

	default:
		return Value{}, op.problem(
			"unknown operator " + op.Text,
		)
	}
}

func evaluateObserved(expr Expr, env *Environment, observe expressionObserver) (value Value, err error) {
	if observe != nil {
		defer func() { observe(expr, value, err) }()
	}
	switch expr := expr.(type) {
	case BooleanExpr:
		return boolValue(expr.token.Kind == TRUE), nil
	case IntegerExpr:
		n := new(big.Int)
		val, err := n.SetString(expr.token.Text, 10)
		if !err {
			return Value{}, fmt.Errorf("error setting to string")
		}
		return intValue(val), nil
	case NameExpr:
		name := expr.token.Text
		scope := env.owner(name)
		if scope == nil {
			return Value{}, fmt.Errorf(
				"%d:%d: undefined name %s",
				expr.token.Line,
				expr.token.Column,
				name,
			)
		}
		return scope.bindings[name], nil
	case UnaryExpr:
		res, err := evaluateObserved(expr.child, env, observe)
		if err != nil {
			return Value{}, err
		}

		switch expr.token.Kind {
		case SUBTRACT:
			if res.kind != intKind {
				return Value{}, expr.token.problem("- requires an integer")
			}
			return intValue(new(big.Int).Neg(res.number)), nil
		case NOT:
			if res.kind != boolKind {
				return Value{}, expr.token.problem("! requires a Boolean")
			}
			return boolValue(!res.truth), nil
		default:
			return Value{}, expr.token.problem("unknown unary operator " + expr.token.Text)
		}

	case BinaryExpr:
		left, err := evaluateObserved(expr.leftChild, env, observe)
		if err != nil {
			return Value{}, err
		}

		switch expr.token.Kind {
		case AND:
			if left.kind != boolKind {
				return Value{}, expr.token.problem("&& requires a Boolean")
			}

			if !left.truth {
				return boolValue(false), nil
			}

			right, err := evaluateObserved(expr.rightChild, env, observe)
			if err != nil {
				return Value{}, err
			}

			if right.kind != boolKind {
				return Value{}, expr.token.problem("&& requires a Boolean")
			}
			return boolValue(right.truth), nil
		case OR:
			if left.kind != boolKind {
				return Value{}, expr.token.problem("|| requires a Boolean")
			}

			if left.truth {
				return boolValue(true), nil
			}

			right, err := evaluateObserved(expr.rightChild, env, observe)
			if err != nil {
				return Value{}, err
			}

			if right.kind != boolKind {
				return Value{}, expr.token.problem("|| requires a Boolean")
			}
			return boolValue(right.truth), nil
		}

		right, err := evaluateObserved(expr.rightChild, env, observe)
		if err != nil {
			return Value{}, err
		}

		val, err := applyBinary(expr.token, left, right)

		return val, err

	default:
		return Value{}, nil
	}
}

func execute(statements []Stmt, out io.Writer) error {
	return runMachine(statements, out)
}

func registerFunction(statements []Stmt) (map[string]functionDefinition, error) {
	functions := make(map[string]functionDefinition)

	for index, stmt := range statements {
		fn, ok := stmt.(FunctionStmt)
		if !ok {
			continue
		}

		name := fn.name.Text
		if _, exists := functions[name]; exists {
			return nil, fn.name.problem("duplicate function " + name)
		}

		functions[name] = functionDefinition{
			declaration: fn,
			sourceIndex: index,
		}
	}

	return functions, nil
}

func executeObserved(
	statements []Stmt,
	out io.Writer,
	report *runReport,
) error {
	return runMachineObserved(statements, out, report)
}

func (run *execution) statement(
	stmt Stmt,
	env *Environment,
	id string,
) (value Value, err error) {

	var observe expressionObserver

	if run.trace != nil {
		observe = func(
			expr Expr,
			value Value,
			problem error,
		) {
			node, _ := describeExpression(expr)

			*run.trace = append(
				*run.trace,
				makeStep(
					run.top,
					node,
					value,
					problem,
				),
			)
		}

		defer func() {
			node := describeStatement(id, stmt)

			*run.trace = append(
				*run.trace,
				makeStep(
					run.top,
					node,
					value,
					err,
				),
			)
		}()
	}

	switch stmt := stmt.(type) {
	case DeclarationStmt:
		name := stmt.name.Text
		if _, found := env.bindings[name]; found {
			return Value{}, fmt.Errorf(
				"%d:%d: identifier %s already declared",
				stmt.name.Line,
				stmt.name.Column,
				name,
			)
		}
		value, err := evaluateObserved(stmt.initializer, env, observe)
		if err != nil {
			return Value{}, err
		}
		env.bindings[name] = value
		return value, nil
	case PrintStmt:
		value, err := evaluateObserved(stmt.expr, env, observe)
		if err != nil {
			return Value{}, err
		}
		if _, err := fmt.Fprintln(run.out, value); err != nil {
			return Value{}, err
		}
		return value, nil

	case AssignmentStmt:
		value, err := evaluateObserved(stmt.value, env, observe)
		if err != nil {
			return Value{}, err
		}

		scope := env.owner(stmt.name.Text)
		if scope == nil {
			return Value{}, fmt.Errorf(
				"%d:%d: undefined name %s",
				stmt.name.Line,
				stmt.name.Column,
				stmt.name.Text,
			)
		}

		scope.bindings[stmt.name.Text] = value
		return value, nil

	case BlockStmt:
		child := NewEnvironment(env)

		for index, nested := range stmt.body {
			_, err := run.statement(
				nested,
				child,
				childID(id, index),
			)
			if err != nil {
				return Value{}, err
			}
		}
		return Value{}, nil

	case IfStmt:
		takeThen, err := testCondition(
			stmt.keyword,
			stmt.condition,
			env,
			observe,
		)

		if err != nil {
			return Value{}, err
		}

		if takeThen {
			return run.statement(
				stmt.thenBlock,
				env,
				childID(id, 0),
			)
		}

		if stmt.elseBlock != nil {
			return run.statement(
				*stmt.elseBlock,
				env,
				childID(id, 1),
			)
		}

		return Value{}, nil

	case WhileStmt:
		for {
			takeBody, err := testCondition(
				stmt.keyword,
				stmt.condition,
				env,
				observe,
			)
			if err != nil {
				return Value{}, err
			}

			if !takeBody {
				break
			}

			_, err = run.statement(
				stmt.body,
				env,
				childID(id, 0),
			)
			if err != nil {
				return Value{}, err
			}
		}

		return Value{}, nil

	default:
		return Value{}, fmt.Errorf("unexpected statement %T", stmt)
	}
}

func testCondition(
	keyword Token,
	expr Expr,
	env *Environment,
	observe expressionObserver,
) (bool, error) {
	value, err := evaluateObserved(expr, env, observe)
	if err != nil {
		return false, err
	}

	if value.kind != boolKind {
		return false, keyword.problem(
			keyword.Text + " condition must be Boolean",
		)
	}

	return value.truth, nil
}
