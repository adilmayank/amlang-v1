package main

type Expr interface {
	isExpr()
}

type Stmt interface {
	isStmt()
}

type IntegerExpr struct {
	token Token
}

type NameExpr struct {
	token Token
}

type UnaryExpr struct {
	token Token
	child Expr
}

type BinaryExpr struct {
	leftChild  Expr
	token      Token
	rightChild Expr
}

type DeclarationStmt struct {
	name        Token
	initializer Expr
}

type PrintStmt struct {
	expr Expr
}

func (NameExpr) isExpr()    {}
func (IntegerExpr) isExpr() {}
func (UnaryExpr) isExpr()   {}
func (BinaryExpr) isExpr()  {}

func (DeclarationStmt) isStmt() {}
func (PrintStmt) isStmt()       {}
