# amlang

amlang (short for **Adil Mayank Language**) is a small interpreted language I built in Go as a learning side project. It supports variable declarations, integer arithmetic, and printing values.

The project includes:

- a command-line interpreter;
- a browser-based workbench for running `.aml` programs; and
- inspection views for the token stream, abstract syntax tree, and evaluation trace.

![amlang workbench showing an expression tree](screenshots/Screenshot%202026-11-29%20at%207.17.37%E2%80%AFPM.png)

## Language at a glance

```aml
let price = 100;
let quantity = 3;

print price * quantity;
print -(quantity + 2) / 2;
```

This program prints:

```text
300
-2
```

### Tokens

The lexer recognizes the following tokens:

| Category | Tokens |
| --- | --- |
| Keywords | `let`, `print` |
| Values | integer literals, identifiers |
| Arithmetic | `+`, `-`, `*`, `/` |
| Syntax | `=`, `;`, `(`, `)` |
| End marker | `EOF` |

Identifiers are case-sensitive and follow `[A-Za-z_][A-Za-z0-9_]*`. Each statement ends with a semicolon.

### Grammar

```text
program     → statement* EOF
statement   → "let" identifier "=" expression ";"
            | "print" expression ";"
expression  → product (("+" | "-") product)*
product     → unary (("*" | "/") unary)*
unary       → "-" unary | primary
primary     → integer | identifier | "(" expression ")"
```

Unary minus has the highest precedence, followed by multiplication and division, then addition and subtraction. Binary operators at the same precedence are evaluated left to right. Division uses Go integer division and therefore truncates toward zero.

## How it works

The interpreter runs a program in three stages:

1. **Lexer:** reads the source text and produces a slice of tokens, including their line and column positions.
2. **Parser:** validates the syntax and turns the tokens into a slice of statements backed by an abstract syntax tree (AST).
3. **Evaluator:** executes the statements in order, stores declared values, evaluates expressions, and writes the result of each `print` statement.

Execution stops at the first error, such as an unexpected character, invalid syntax, undefined name, duplicate declaration, or division by zero.

## Run locally

The project currently uses Go 1.27.1.

Clone the repository and enter the interpreter directory:

```bash
git clone https://github.com/unstoppableAdil/amlang.git
cd amlang/amlang-interpreter
```

Run a sample through the CLI:

```bash
go run . ../code-samples/program.aml
```

Start the web workbench:

```bash
go run . --web
```

Then open [http://localhost:8787](http://localhost:8787). Pick a sample from the left sidebar, edit the source if you like, and select **Run source**. The output appears below the editor; the tabs on the right show what the lexer, parser, and evaluator produced.

To use a different port:

```bash
AMLANG_WEB_PORT=8080 go run . --web
```

Run the automated checks:

```bash
go test ./...
go vet ./...
```

## What I built and where AI helped

I wrote the interpreter itself: the token model, lexer, AST, parser, evaluator, CLI, and their core tests.

I used an AI-assisted, guided code-along process to keep the first version deliberately small and to explain concepts as I worked through them. The web server, inspection layer, browser UI, and sample programs were AI-generated. The UI uses plain HTML, CSS, and JavaScript.

The goal here was not to design a production language. It was to understand the path from source text to tokens, syntax trees, and finally an evaluated result by building a small version end to end.
