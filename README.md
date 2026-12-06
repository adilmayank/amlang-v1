# amlang

amlang (short for **Adil Mayank Language**) is a small interpreted language I built in Go as a learning side project. It supports arbitrary-precision integers, Booleans, expressions, reassignment, lexical block scope, conditionals, loops, and printing values.

The project includes:

- a command-line interpreter;
- a browser-based workbench for running `.aml` programs; and
- inspection views for the token stream, abstract syntax tree, and evaluation trace.

![amlang workbench showing an expression tree](screenshots/Screenshot%202026-11-29%20at%207.17.37%E2%80%AFPM.png)

## Language at a glance

```aml
let limit = 5;
let current = 1;
let total = 0;

while current <= limit {
    total = total + current;
    current = current + 1;
}

if total == 15 {
    print true;
} else {
    print false;
}

print total;
```

This program prints:

```text
true
15
```

### Tokens

The lexer recognizes the following tokens:

| Category | Tokens |
| --- | --- |
| Keywords | `let`, `print`, `true`, `false`, `if`, `else`, `while` |
| Values | integer literals, Boolean literals, identifiers |
| Arithmetic | `+`, `-`, `*`, `/` |
| Comparison | `<`, `<=`, `>`, `>=`, `==`, `!=` |
| Syntax | `=`, `;`, `(`, `)`, `{`, `}` |
| End marker | `EOF` |

Identifiers are case-sensitive and follow `[A-Za-z_][A-Za-z0-9_]*`. Keywords are reserved only when the complete lowercase name matches: `while` is a keyword, while `while2` and `If` are identifiers. Programs written for v1 that used `true`, `false`, `if`, `else`, or `while` as variable names must rename those variables in v2.

Declarations, assignments, and `print` statements end with semicolons. Blocks, conditionals, and loops end with their closing brace.

### Grammar

```text
program     → statement* EOF
statement   → declaration
            | assignment
            | printStmt
            | block
            | ifStmt
            | whileStmt
declaration → "let" IDENTIFIER "=" expression ";"
assignment  → IDENTIFIER "=" expression ";"
printStmt   → "print" expression ";"
block       → "{" statement* "}"
ifStmt      → "if" expression block ("else" block)?
whileStmt   → "while" expression block
expression  → equality
equality    → comparison (("==" | "!=") comparison)*
comparison  → sum (("<" | "<=" | ">" | ">=") sum)*
sum         → product (("+" | "-") product)*
product     → prefix (("*" | "/") prefix)*
prefix      → "-" prefix | primary
primary     → INTEGER
            | "true"
            | "false"
            | IDENTIFIER
            | "(" expression ")"
```

From highest to lowest, precedence is parentheses, unary minus, multiplication and division, addition and subtraction, ordering, then equality. Binary operators at the same precedence group left to right. Division truncates toward zero.

Arithmetic and ordering require integer operands. Equality accepts two integers or two Booleans of the same type. An `if` or `while` condition must be Boolean. Assignment is a statement rather than an expression and updates the nearest visible declaration.

Each executed block creates a child scope. A declaration may shadow a name from an outer scope, while assignment updates the nearest environment that already owns the name. Every execution of a loop body gets a fresh child scope, so its local declarations do not leak into the next iteration.

### Positioned errors

Diagnostics identify the source position where the problem was detected. For example:

```aml
print 1 == true;
```

reports:

```text
1:9: == requires operands of the same type
```

## How it works

The interpreter runs a program in three stages:

1. **Lexer:** reads the source text and produces a slice of tokens, including their line and column positions.
2. **Parser:** validates the syntax and turns the tokens into a slice of statements backed by an abstract syntax tree (AST).
3. **Evaluator:** executes statements in linked lexical environments, evaluates tagged integer and Boolean values, chooses branches, repeats loops, and writes the result of each `print` statement.

Execution stops at the first error, such as an unexpected character, invalid syntax, undefined name, duplicate declaration, or division by zero.

## Run locally

The project currently uses Go 1.27.1.

Clone the repository and enter its root:

```bash
git clone https://github.com/unstoppableAdil/amlang.git
cd amlang
```

Run a sample through the CLI:

```bash
go -C amlang-interpreter run . ../code-samples/01-arithmetic-precedence.aml
```

Start the web workbench:

```bash
go -C amlang-interpreter run . --web
```

Then open [http://localhost:8787](http://localhost:8787). Pick a sample from the left sidebar, edit the source if you like, and select **Run source**. The output appears below the editor; the tabs on the right show what the lexer, parser, and evaluator produced.

To use a different port:

```bash
AMLANG_WEB_PORT=8080 go -C amlang-interpreter run . --web
```

Run the automated checks:

```bash
go -C amlang-interpreter test -count=1 ./...
go -C amlang-interpreter vet ./...
go -C amlang-interpreter build ./...
```

## What I built and where AI helped

I wrote the interpreter itself: the token model, lexer, AST, parser, evaluator, CLI, and their core tests.

I used an AI-assisted, guided code-along process to keep the first version deliberately small and to explain concepts as I worked through them. The web server, inspection layer, browser UI, and sample programs were AI-generated. The UI uses plain HTML, CSS, and JavaScript.

The goal here was not to design a production language. It was to understand the path from source text to tokens, syntax trees, and finally an evaluated result by building a small version end to end.
