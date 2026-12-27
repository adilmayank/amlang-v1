package main

import (
	"fmt"
	"io"
	"math/big"
	"slices"
	"strings"
)

type machine struct {
	frames       []*frame
	value        Value
	out          io.Writer
	funcTable    map[string]functionDefinition
	globals      *Environment
	maxCallDepth int
	report       *runReport
}

type frame struct {
	actions      []action
	callSite     Token
	sourceIndex  int
	traceNodes   []treeNode
	traceID      int
	parameterEnv *Environment
}

type action func() error

func NewMachine() machine {
	freshFrame := frame{}
	return machine{
		frames:       []*frame{&freshFrame},
		maxCallDepth: 256,
	}
}

func (m *machine) later(a action) {
	//	find last frame of machine
	lastFrame := m.frames[len(m.frames)-1]

	//	Push the action onto the active frame's action stack
	lastFrame.actions = append(lastFrame.actions, a)
}

func (m *machine) drive() error {

	for {
		active := m.frames[len(m.frames)-1]
		if len(active.actions) == 0 {
			if m.depth() > 0 {
				return m.fail(active.callSite.problem("missing return in " + active.callSite.Text))
			}
			return nil
		}
		i := len(active.actions) - 1
		run := active.actions[i]
		active.actions[i] = nil
		active.actions = active.actions[:i]

		if err := run(); err != nil {
			return m.fail(err)
		}
	}
}

func (m *machine) depth() int {
	return len(m.frames) - 1
}

func (m *machine) expression(expr Expr, env *Environment) {
	if m.report == nil {
		m.scheduleExpression(expr, env)
		return
	}
	m.later(func() error {
		node, _ := describeExpression(expr)
		m.watch(node, true)
		m.scheduleExpression(expr, env)
		return nil
	})
}

func (m *machine) scheduleExpression(expr Expr, env *Environment) {
	switch expr := expr.(type) {
	case CallExpr:
		m.later(func() error {
			funcName := expr.token.Text
			f, found := m.funcTable[funcName]
			if !found {
				return expr.token.problem("undefined function " + funcName)
			}
			want := len(f.declaration.parameters)
			got := len(expr.arguments)
			if got != want {
				return expr.token.problem(fmt.Sprintf(
					"%s expects %d arguments, got %d", funcName, want, got,
				))
			}

			var args []Value
			m.later(func() error {
				if m.depth() >= m.maxCallDepth {
					return expr.token.problem("maximum call depth exceeded")
				}

				local := NewEnvironment(m.globals)
				for i, param := range f.declaration.parameters {
					local.bindings[param.Text] = args[i]
				}

				m.frames = append(m.frames, &frame{callSite: expr.token, sourceIndex: f.sourceIndex})
				if m.report == nil {
					m.sequence(f.declaration.body.body, local)
				} else {
					m.recordCallEntry(f.declaration, local, args)
					m.sequenceAt(f.declaration.body.body, local, childID(topID(f.sourceIndex), 0))
				}
				return nil
			})
			args = m.scheduleArguments(expr.arguments, env)

			return nil
		})
	case BooleanExpr:
		m.later(func() error {
			m.value = boolValue(expr.token.Kind == TRUE)
			return nil
		})
	case NameExpr:
		m.later(func() error {
			name := expr.token.Text
			scope := env.owner(name)

			if scope == nil {
				return fmt.Errorf(
					"%d:%d: undefined name %s",
					expr.token.Line,
					expr.token.Column,
					name,
				)
			}
			m.value = scope.bindings[name]
			return nil
		})
	case IntegerExpr:
		m.later(func() error {
			n := new(big.Int)
			val, ok := n.SetString(expr.token.Text, 10)
			if !ok {
				return fmt.Errorf("error setting to string")
			}
			m.value = intValue(val)
			return nil
		})
	case UnaryExpr:
		m.later(func() error {
			operand := m.value

			switch expr.token.Kind {
			case SUBTRACT:
				if operand.kind != intKind {
					return expr.token.problem("- requires an integer")
				}
				m.value = intValue(new(big.Int).Neg(operand.number))
			case NOT:
				if operand.kind != boolKind {
					return expr.token.problem("! requires a Boolean")
				}
				m.value = boolValue(!operand.truth)
			default:
				return expr.token.problem("unkonwn unary operator " + expr.token.Text)
			}
			return nil
		})
		m.expression(expr.child, env)
	case BinaryExpr:
		m.later(func() error {
			left := m.value

			op := expr.token

			if op.Kind == AND || op.Kind == OR {
				if left.kind != boolKind {
					return op.problem(op.Text + " requires a Boolean")
				}

				if (op.Kind == AND && !left.truth) || (op.Kind == OR && left.truth) {
					return nil
				}

				m.later(func() error {
					if m.value.kind != boolKind {
						return op.problem(op.Text + " requires a Boolean")
					}
					return nil
				})
				m.expression(expr.rightChild, env)
				return nil
			}

			m.later(func() error {
				result, err := applyBinary(expr.token, left, m.value)
				if err != nil {
					return err
				}
				m.value = result
				return nil
			})
			m.expression(expr.rightChild, env)
			return nil
		})
		m.expression(expr.leftChild, env)
	}
}

func (m *machine) statement(stmt Stmt, env *Environment) {
	m.statementAt(stmt, env, "")
}

func (m *machine) statementAt(stmt Stmt, env *Environment, id string) {
	if m.report == nil {
		m.scheduleStatement(stmt, env, id)
		return
	}
	m.later(func() error {
		hasValue := false
		switch stmt.(type) {
		case DeclarationStmt, AssignmentStmt, PrintStmt, ReturnStmt:
			hasValue = true
		}
		m.watch(describeStatement(id, stmt), hasValue)
		m.scheduleStatement(stmt, env, id)
		return nil
	})
}

func (m *machine) scheduleStatement(stmt Stmt, env *Environment, id string) {
	switch stmt := stmt.(type) {
	case ReturnStmt:
		m.later(func() error {
			if m.depth() == 0 {
				return stmt.keyword.problem("return outside function")
			}

			i := len(m.frames) - 1
			if m.report != nil {
				// The return completes first, then its enclosing statements close.
				m.closeTrace(m.frames[i], m.value, nil)
			}
			m.frames[i] = nil
			m.frames = m.frames[:i]
			return nil
		})
		m.expression(stmt.body, env)
	case WhileStmt:
		var test action
		test = func() error {
			m.later(func() error {
				condition := m.value
				if condition.kind != boolKind {
					return stmt.keyword.problem("while condition must be Boolean")
				}
				if condition.truth {
					m.later(test)
					m.statementAt(stmt.body, env, m.childTraceID(id, 0))
				}
				return nil
			})
			m.expression(stmt.condition, env)
			return nil
		}
		m.later(test)
	case IfStmt:
		m.later(func() error {
			condition := m.value
			if condition.kind != boolKind {
				return stmt.keyword.problem("if condition must be Boolean")
			}

			if condition.truth {
				m.statementAt(stmt.thenBlock, env, m.childTraceID(id, 0))
			} else if stmt.elseBlock != nil {
				m.statementAt(*stmt.elseBlock, env, m.childTraceID(id, 1))
			}
			return nil
		})
		m.expression(stmt.condition, env)
	case BlockStmt:
		m.later(func() error {
			child := NewEnvironment(env)
			m.sequenceAt(stmt.body, child, id)
			return nil
		})
	case AssignmentStmt:
		m.later(func() error {
			owner := env.owner(stmt.name.Text)
			if owner == nil {
				return stmt.name.problem("undefined name " + stmt.name.Text)
			}

			owner.bindings[stmt.name.Text] = m.value
			if m.report != nil {
				m.recordParameterAssignment(owner, stmt.name.Text)
			}
			return nil
		})
		m.expression(stmt.value, env)
	case PrintStmt:
		m.later(func() error {
			_, err := fmt.Fprintln(m.out, m.value)
			if err != nil {
				return err
			}
			return nil
		})
		m.expression(stmt.expr, env)
	case DeclarationStmt:
		m.later(func() error {
			name := stmt.name.Text
			if _, exists := env.bindings[name]; exists {
				return stmt.name.problem("identifier " + name + " already declared")
			}

			m.later(func() error {
				env.bindings[name] = m.value
				return nil
			})
			m.expression(stmt.initializer, env)
			return nil
		})
	}
}

func (m *machine) sequence(stmts []Stmt, env *Environment) {
	m.sequenceAt(stmts, env, "")
}

func (m *machine) sequenceAt(stmts []Stmt, env *Environment, parentID string) {
	for i, stmt := range slices.Backward(stmts) {
		m.statementAt(stmt, env, m.childTraceID(parentID, i))
	}
}

func (m *machine) childTraceID(parentID string, index int) string {
	if m.report == nil {
		return ""
	}
	return childID(parentID, index)
}

func runMachine(stmts []Stmt, out io.Writer) error {
	return runMachineObserved(stmts, out, nil)
}

func runMachineObserved(stmts []Stmt, out io.Writer, report *runReport) error {
	funcTable, err := registerFunction(stmts)
	if err != nil {
		return err
	}

	machine := NewMachine()
	machine.out = out
	machine.funcTable = funcTable
	machine.globals = NewEnvironment(nil)
	machine.report = report

	for i, stmt := range stmts {
		if _, declaration := stmt.(FunctionStmt); declaration {
			continue
		}
		id := ""
		if report != nil {
			machine.frames[0].sourceIndex = i
			id = topID(i)
		}
		machine.statementAt(stmt, machine.globals, id)
		if err := machine.drive(); err != nil {
			return err
		}
	}

	return nil
}

func (m *machine) scheduleArguments(exprs []Expr, env *Environment) []Value {
	values := make([]Value, len(exprs))

	for i, expr := range slices.Backward(exprs) {
		m.later(func() error {
			values[i] = m.value
			return nil
		})
		m.expression(expr, env)
	}

	return values
}

func (m *machine) fail(err error) error {
	var stack strings.Builder
	for i := len(m.frames) - 1; i >= 0; i-- {
		active := m.frames[i]
		if m.report != nil {
			m.closeTrace(active, Value{}, err)
		}
		if i > 0 {
			site := active.callSite
			fmt.Fprintf(&stack, "\n  at %s (%d:%d)", site.Text, site.Line, site.Column)
		}
	}

	clear(m.frames[1:])
	m.frames = m.frames[:1]
	m.frames[0].actions = nil
	m.value = Value{}

	if stack.Len() == 0 {
		return err
	}
	return fmt.Errorf("%w%s", err, stack.String())
}

// Watch records a node when its scheduled work finishes on the frame that owns it.
func (m *machine) watch(node treeNode, hasValue bool) {
	active := m.frames[len(m.frames)-1]
	active.traceNodes = append(active.traceNodes, node)
	m.later(func() error {
		value := Value{}
		if hasValue {
			value = m.value
		}
		m.finishTrace(active, value, nil)
		return nil
	})
}

func (m *machine) finishTrace(active *frame, value Value, err error) {
	i := len(active.traceNodes) - 1
	m.recordStep(makeStep(active.sourceIndex, active.traceNodes[i], value, err))
	active.traceNodes[i] = treeNode{}
	active.traceNodes = active.traceNodes[:i]
}

func (m *machine) recordStep(step evaluationStep) {
	step.Depth = m.depth()
	step.FrameID = m.frames[step.Depth].traceID
	m.report.Trace = append(m.report.Trace, step)
}

func (m *machine) recordCallEntry(fn FunctionStmt, local *Environment, args []Value) {
	depth := m.depth()
	active := m.frames[depth]
	site := active.callSite
	call := callFrameTrace{
		ParentID:   m.frames[depth-1].traceID,
		Name:       site.Text,
		Line:       site.Line,
		Column:     site.Column,
		Parameters: make([]callParameterTrace, len(fn.parameters)),
	}
	stepIndex := len(m.report.Trace)
	for i, parameter := range fn.parameters {
		call.Parameters[i] = callParameterTrace{
			Name:   parameter.Text,
			Values: []parameterValueTrace{{Step: stepIndex, Value: args[i].String()}},
		}
	}
	m.report.CallFrames = append(m.report.CallFrames, call)
	active.traceID = len(m.report.CallFrames)
	active.parameterEnv = local

	node := describeStatement(topID(active.sourceIndex), fn)
	step := makeStep(active.sourceIndex, node, Value{}, nil)
	step.Kind = "enter"
	m.recordStep(step)
}

func (m *machine) recordParameterAssignment(owner *Environment, name string) {
	active := m.frames[m.depth()]
	if owner != active.parameterEnv {
		return
	}
	parameters := m.report.CallFrames[active.traceID-1].Parameters
	for i, parameter := range parameters {
		if parameter.Name == name {
			value := m.value.String()
			if parameter.Values[len(parameter.Values)-1].Value != value {
				parameters[i].Values = append(parameter.Values, parameterValueTrace{
					Step: len(m.report.Trace), Value: value,
				})
			}
			return
		}
	}
}

func (m *machine) closeTrace(active *frame, value Value, err error) {
	if len(active.traceNodes) > 0 {
		m.finishTrace(active, value, err)
	}
	for len(active.traceNodes) > 0 {
		m.finishTrace(active, Value{}, err)
	}
}
