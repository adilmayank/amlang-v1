# amlang

amlang (short for **Adil Mayank Language**) is a small interpreted language I built in Go as a learning side project. It supports arbitrary-precision integers, Booleans, expressions, reassignment, lexical block scope, conditionals, loops, and printing values. Version 3 adds Boolean negation and short-circuit evaluation.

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
| Boolean logic | `!`, `&&`, `\|\|` |
| Syntax | `=`, `;`, `(`, `)`, `{`, `}` |
| End marker | `EOF` |

Identifiers are case-sensitive and follow `[A-Za-z_][A-Za-z0-9_]*`. Keywords are reserved only when the complete lowercase name matches: `while` is a keyword, while `while2` and `If` are identifiers. Programs written for v1 that used `true`, `false`, `if`, `else`, or `while` as variable names must rename those variables in v2.

V3 adds no reserved words. A standalone `!` is now a NOT token, and `!=` still means inequality. Each `&&` or `||` must be written as an adjacent pair. A single `&` or `|` is a lexer error.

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
expression  → logicalOr
logicalOr   → logicalAnd ("||" logicalAnd)*
logicalAnd  → equality ("&&" equality)*
equality    → comparison (("==" | "!=") comparison)*
comparison  → sum (("<" | "<=" | ">" | ">=") sum)*
sum         → product (("+" | "-") product)*
product     → prefix (("*" | "/") prefix)*
prefix      → ("-" | "!") prefix | primary
primary     → INTEGER
            | "true"
            | "false"
            | IDENTIFIER
            | "(" expression ")"
```

From highest to lowest, precedence is parentheses, unary `-` and `!`, multiplication and division, addition and subtraction, ordering, equality, `&&`, then `||`. Binary operators at the same precedence group left to right. Division truncates toward zero.

Arithmetic and ordering require integer operands. Equality accepts two integers or two Booleans of the same type. An `if` or `while` condition must be Boolean. Assignment is a statement rather than an expression and updates the nearest visible declaration.

Each executed block creates a child scope. A declaration may shadow a name from an outer scope, while assignment updates the nearest environment that already owns the name. Every execution of a loop body gets a fresh child scope, so its local declarations do not leak into the next iteration.

### Boolean logic

`!` flips a Boolean. For `&&` and `||`, the evaluator checks that the left operand is Boolean first. AND returns immediately when the left operand is `false`, and OR returns immediately when it is `true`. Otherwise, the evaluator reads the right operand and requires a Boolean there too.

```aml
let divisor = 0;
print divisor != 0 && 10 / divisor > 2;
print true || missing;
```

This prints `false` and then `true`. The division and name lookup are skipped. Both right operands still appear in the syntax tree, and the evaluation trace records only the nodes that actually ran.

### Positioned errors

Diagnostics identify the source position where the problem was detected. For example:

```aml
print 1 == true;
```

reports:

```text
1:9: == requires operands of the same type
```

`print 0 || missing;` reports `1:9: || requires a Boolean` before looking up `missing`. The CLI prepends the input file path to the diagnostic.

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

### Core sample programs

The first five examples build from basic expressions to a small algorithm. Each value shown in the output column prints on its own line.

| Program | What it shows | Output |
| --- | --- | --- |
| [01 · Arithmetic precedence](code-samples/01-arithmetic-precedence.aml) | Operator precedence, parentheses, left grouping, and truncating division | `14`, `20`, `5`, `-2` |
| [02 · Booleans and comparisons](code-samples/02-booleans-and-comparisons.aml) | Ordering, equality, and comparing arithmetic results | `false`, `true`, `true`, `true`, `true` |
| [03 · Block scope](code-samples/03-block-scope.aml) | Updating an outer binding, then shadowing it inside a block | `11`, `2` |
| [04 · Boolean logic](code-samples/04-boolean-logic.aml) | A guarded loop, an OR condition, negation, and a skipped name lookup | `2`, `4`, `true`, `false` |
| [05 · Prime check](code-samples/05-prime-check.aml) | Trial division with an early exit and a remainder computed from integer division | `true` |

### Functions and the call stack

Run these samples and open **Evaluation** in the workbench. Select an entry, assignment, or return step to see the call stack and parameter values at that point.

| Program | What to look for | Output |
| --- | --- | --- |
| [06 · Ticket total](code-samples/06-ticket-total.aml) | Calls to functions declared later and a group discount of 10% for five or more seats | `5400`, `2400` cents |
| [07 · Recursive GCD](code-samples/07-recursive-gcd.aml) | Euclid’s algorithm, with the call stack growing until the remainder is zero | `21` |
| [08 · Receipt order](code-samples/08-receipt-order.aml) | Two calls issue receipt numbers left to right before `receipt_gap` starts | `1`, `102` |
| [09 · Box packing](code-samples/09-box-packing.aml) | The local `remaining` parameter changes each iteration while the caller’s item count stays `17` | `3`, `17` |
| [10 · Call stack error](code-samples/10-call-stack-error.aml) | A successful average followed by an intentional division-by-zero error inside two calls | `21`, then an error |

### Extended simulation

[11 · Microgrid dispatch](code-samples/11-microgrid-dispatch.aml) simulates one day of solar production, grid imports, and an evening outage for batteries of 0, 12, and 24 kWh. It prioritizes critical demand and checks energy balance every hour.

Each scenario prints capacity, demand, served energy, unserved critical and flexible energy, hours of interrupted critical service, solar generation and curtailment, grid imports and exports, peak hourly imports, battery delivery and charging loss, ending battery energy, grid emissions in grams, modeled cost in cents, and a Boolean energy-balance check. Energy quantities are in kWh. The final two lines give the capacity with the lowest modeled cost and that cost.

### Workbench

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
