package main

type Expr interface {
	isExpr()
}

type Stmt interface {
	isStmt()
}

type BooleanExpr struct {
	token Token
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

type AssignmentStmt struct {
	name  Token
	value Expr
}

type BlockStmt struct {
	open Token
	body []Stmt
}

type IfStmt struct {
	keyword   Token
	condition Expr
	thenBlock BlockStmt
	elseBlock *BlockStmt
}

type WhileStmt struct {
	keyword   Token
	condition Expr
	body      BlockStmt
}
type FunctionStmt struct {
	name       Token
	parameters []Token
	body       BlockStmt
}

type ReturnStmt struct {
	keyword Token
	body    Expr
}

type CallExpr struct {
	token     Token
	arguments []Expr
}

func (NameExpr) isExpr()    {}
func (IntegerExpr) isExpr() {}
func (UnaryExpr) isExpr()   {}
func (BinaryExpr) isExpr()  {}
func (BooleanExpr) isExpr() {}
func (CallExpr) isExpr()    {}

func (BlockStmt) isStmt()       {}
func (AssignmentStmt) isStmt()  {}
func (DeclarationStmt) isStmt() {}
func (PrintStmt) isStmt()       {}
func (IfStmt) isStmt()          {}
func (WhileStmt) isStmt()       {}
func (ReturnStmt) isStmt()      {}
func (FunctionStmt) isStmt()    {}
