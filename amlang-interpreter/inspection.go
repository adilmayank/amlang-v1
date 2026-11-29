package main

import (
	"fmt"
	"math/big"
)

type runReport struct {
	Phase      string           `json:"phase"`
	Tokens     []Token          `json:"tokens"`
	Statements []treeNode       `json:"statements"`
	Trace      []evaluationStep `json:"trace"`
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
}

func describeProgram(statements []Stmt) []treeNode {
	nodes := make([]treeNode, 0, len(statements))
	for index, stmt := range statements {
		node, child := describeStatement(index, stmt)
		node.Children = []treeNode{buildExpressionTree(child)}
		nodes = append(nodes, node)
	}
	return nodes
}

func describeStatement(index int, stmt Stmt) (treeNode, Expr) {
	node := treeNode{ID: fmt.Sprintf("stmt-%d", index+1)}
	switch stmt := stmt.(type) {
	case DeclarationStmt:
		node.Kind, node.Text = "bind", stmt.name.Text
		node.Line, node.Column = stmt.name.Line, stmt.name.Column
		return node, stmt.initializer
	case PrintStmt:
		node.Kind = "print"
		return node, stmt.expr
	default:
		node.Kind = "statement"
		return node, nil
	}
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

func makeStep(index int, node treeNode, value *big.Int, err error) evaluationStep {
	step := evaluationStep{
		Statement: index + 1,
		NodeID:    node.ID,
		Kind:      node.Kind,
		Text:      node.Text,
		Line:      node.Line,
		Column:    node.Column,
	}
	if value != nil {
		step.Value = value.String()
	}
	if err != nil {
		step.Error = err.Error()
	}
	return step
}
