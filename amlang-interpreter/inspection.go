package main

import (
	"fmt"
)

type runReport struct {
	Phase      string           `json:"phase"`
	Tokens     []Token          `json:"tokens"`
	Statements []treeNode       `json:"statements"`
	Trace      []evaluationStep `json:"trace"`
	CallFrames []callFrameTrace `json:"callFrames,omitempty"`
	Output     string           `json:"output"`
	Error      string           `json:"error,omitempty"`
}

type treeNode struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Text     string     `json:"text,omitempty"`
	Line     int        `json:"line,omitempty"`
	Column   int        `json:"column,omitempty"`
	Children []treeNode `json:"children,omitempty"`
}

type evaluationStep struct {
	Statement int    `json:"statement"`
	NodeID    string `json:"nodeId"`
	Kind      string `json:"kind"`
	Text      string `json:"text,omitempty"`
	Line      int    `json:"line,omitempty"`
	Column    int    `json:"column,omitempty"`
	Value     string `json:"value,omitempty"`
	Error     string `json:"error,omitempty"`
	FrameID   int    `json:"frameId"`
	Depth     int    `json:"depth"`
}

// Call frame IDs are one-based indices into CallFrames. Zero is the program.
type callFrameTrace struct {
	ParentID   int                  `json:"parentId"`
	Name       string               `json:"name"`
	Line       int                  `json:"line"`
	Column     int                  `json:"column"`
	Parameters []callParameterTrace `json:"parameters,omitempty"`
}

type callParameterTrace struct {
	Name   string                `json:"name"`
	Values []parameterValueTrace `json:"values"`
}

type parameterValueTrace struct {
	Step  int    `json:"step"`
	Value string `json:"value"`
}

func describeProgram(statements []Stmt) []treeNode {
	nodes := make([]treeNode, 0, len(statements))

	for index, stmt := range statements {
		nodes = append(
			nodes,
			buildStatementTree(topID(index), stmt),
		)
	}

	return nodes
}

func describeStatement(id string, stmt Stmt) treeNode {
	node := treeNode{ID: id}
	var token Token

	switch stmt := stmt.(type) {
	case FunctionStmt:
		node.Kind = "function"
		token = stmt.name

	case ReturnStmt:
		node.Kind = "return"
		token = stmt.keyword

	case DeclarationStmt:
		node.Kind = "bind"
		token = stmt.name

	case AssignmentStmt:
		node.Kind = "assign"
		token = stmt.name

	case PrintStmt:
		node.Kind = "print"

	case BlockStmt:
		node.Kind = "block"
		token = stmt.open

	case IfStmt:
		node.Kind = "if"
		token = stmt.keyword

	case WhileStmt:
		node.Kind = "while"
		token = stmt.keyword

	default:
		node.Kind = "statement"
	}

	node.Text = token.Text
	node.Line = token.Line
	node.Column = token.Column
	return node
}

func buildExpressionTree(expr Expr) treeNode {
	node, children := describeExpression(expr)
	for _, child := range children {
		node.Children = append(node.Children, buildExpressionTree(child))
	}
	return node
}

func describeExpression(expr Expr) (treeNode, []Expr) {
	var kind string
	var token Token
	var children []Expr
	switch expr := expr.(type) {
	case CallExpr:
		kind, token = "call", expr.token
		children = expr.arguments
	case IntegerExpr:
		kind, token = "integer", expr.token
	case NameExpr:
		kind, token = "name", expr.token
	case UnaryExpr:
		kind, token = "unary", expr.token
		children = []Expr{expr.child}
	case BinaryExpr:
		kind, token = "binary", expr.token
		children = []Expr{expr.leftChild, expr.rightChild}
	case BooleanExpr:
		kind, token = "boolean", expr.token
	default:
		kind = "expression"
	}
	node := treeNode{
		ID:   fmt.Sprintf("expr-%d-%d", token.Line, token.Column),
		Kind: kind,
		Text: token.Text,
		Line: token.Line, Column: token.Column,
	}
	return node, children
}

func makeStep(index int, node treeNode, value Value, err error) evaluationStep {
	step := evaluationStep{
		Statement: index + 1,
		NodeID:    node.ID,
		Kind:      node.Kind,
		Text:      node.Text,
		Line:      node.Line,
		Column:    node.Column,
	}
	if value.kind != "" {
		step.Value = value.String()
	}
	if err != nil {
		step.Error = err.Error()
	}
	return step
}

func topID(index int) string {
	return fmt.Sprintf("stmt-%d", index+1)
}

func childID(parent string, index int) string {
	return fmt.Sprintf("%s.%d", parent, index+1)
}

func buildStatementTree(id string, stmt Stmt) treeNode {
	node := describeStatement(id, stmt)

	switch stmt := stmt.(type) {
	case FunctionStmt:
		for index, parameter := range stmt.parameters {
			node.Children = append(node.Children, treeNode{
				ID:     fmt.Sprintf("%s.p%d", id, index+1),
				Kind:   "parameter",
				Text:   parameter.Text,
				Line:   parameter.Line,
				Column: parameter.Column,
			})
		}
		node.Children = append(node.Children, buildStatementTree(childID(id, 0), stmt.body))

	case ReturnStmt:
		node.Children = []treeNode{buildExpressionTree(stmt.body)}

	case DeclarationStmt:
		node.Children = []treeNode{
			buildExpressionTree(stmt.initializer),
		}

	case AssignmentStmt:
		node.Children = []treeNode{
			buildExpressionTree(stmt.value),
		}

	case PrintStmt:
		node.Children = []treeNode{
			buildExpressionTree(stmt.expr),
		}

	case BlockStmt:
		for index, nested := range stmt.body {
			node.Children = append(
				node.Children,
				buildStatementTree(
					childID(id, index),
					nested,
				),
			)
		}

	case IfStmt:
		node.Children = []treeNode{
			buildExpressionTree(stmt.condition),
			buildStatementTree(
				childID(id, 0),
				stmt.thenBlock,
			),
		}

		if stmt.elseBlock != nil {
			node.Children = append(
				node.Children,
				buildStatementTree(
					childID(id, 1),
					*stmt.elseBlock,
				),
			)
		}

	case WhileStmt:
		node.Children = []treeNode{
			buildExpressionTree(stmt.condition),
			buildStatementTree(
				childID(id, 0),
				stmt.body,
			),
		}
	}

	return node
}
