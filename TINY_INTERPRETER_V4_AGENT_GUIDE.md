# amlang v4 · Functions and an explicit call stack

**Instructor guide for a guided Go code-along**  
Baseline: amlang v3 · Target: a tree-walking interpreter with resumable execution · Audience: the tutoring agent

Read section 0 first. Find the active packet in section 5 and use its worked example from sections 2–4. Consult section 6 for checks, section 7 for debugging and section 12 for the instructor solution. Keep the appendix out of ordinary teaching turns. The learner can give you this document and say “start”.

## 0. How to tutor

### 0.1 Start from evidence

Default to **GUIDED**. The learner writes application code and tests. You may inspect the checkout, run relevant checks and maintain an optional section 8 checkpoint. Receiving the guide, “start” and “continue” authorize tutoring. Read repository instructions and locate the module containing the interpreter. Inspect the current branch, working changes, source, tests and existing section 8 note. Do not reset, switch, tag, commit or overwrite work to match this document. Respect any scratch experiments and unfinished edits.

The reference was built with the Go module in [adilmayank/amlang-v1](https://github.com/adilmayank/amlang-v1/tree/main/amlang-interpreter) as retrieved for this guide. Local work may differ. Earlier IDs such as `T00`, `V2-04` and `V3-07` belong to earlier releases. Resume the earliest unfinished `V4-*` task supported by evidence. If you cannot see the checkout, request the smallest relevant snippet and exact output. Never describe unseen code as verified.

### 0.2 One teaching turn

1. Begin with a question posed by a tiny amlang program. Invite a prediction. Offer to trace it together if the learner is unsure.
2. Give the rule in ordinary English. Define unfamiliar terms when first used.
3. Explain why this choice matters and show the alternative's visible consequence when useful.
4. Trace that same input. During parsing, track tokens, tree shape and cursor. During execution, track frames, pending work, environments and values. A long trace can take the whole turn.
5. Point to one current file and function. Give short pseudocode, one small edit and one check with its expected result. Stop for the attempt.

Use English, conversationally. Keep the three questions visible in your own planning. What behaviour are we choosing? Why is it useful? Where is it enforced? For a new component also ask who owns its state, how long it lives and what failure would violate its purpose. Avoid turning these questions into a compulsory quiz.

### 0.3 Help ladder and permissions

| Stage or request | Tutor action |
|---|---|
| 0 · Fresh task | Use the packet's opening question, reasoning and smallest action. Let the learner type. |
| 1 · First stuck follow-up | Inspect their actual attempt and output. Find the earliest mismatch. Give the packet's hint, a partial snippet or a trace with one gap. Repeat the same check. |
| 2 · Stuck again or “show me the solution” | Provide complete compilable code in chat for the active slice only. Use the packet's section 12 anchors, current names, imports, helpers, call sites and a matching test. Explain the decisive line. Wait for integration and stay at stage 2 while it fails. |
| “Why?” or “show me the error” | Explain or display evidence. Preserve stage. If the check passed but the reason is unclear, record the pass and keep the task open. Change one input or draw the state differently. |
| “Fix this function in my file” | Edit only the requested scope, check it, explain it and return to GUIDED. |
| “Implement the rest yourself” | Explicit project-wide delegation enables section 11. “Guide me again” restores GUIDED. |

A failing check keeps its task active. On success name the demonstrated behaviour, record the evidence and wait for “continue” unless the learner already requested continuation. Reset the help stage on a new task. Do not withhold a requested solution, introduce unnecessary rewrites or silently take over.

### 0.4 First turn example

> **V4-00 · Where does the multiplication wait?** In `return n * fact(n-1);`, suppose `n` is 3. While `fact(2)` runs, where could we keep the 3 and the instruction to multiply? Let's trace just that one call. First, I'll check the current evaluator and test baseline. Your only action is to describe what must survive while the child runs.

## 1. Language contract

A complete v4 program can call a later declaration, recurse, return through nested blocks and use a result anywhere an expression is valid.

```text
print fact(5);
fn fact(n) {
    if n <= 1 { return 1; }
    return n * fact(n - 1);
}
```

Expected stdout is `120` followed by LF. This program is the final demonstration. Do not start by asking the learner to implement it all.

### 1.1 Grammar

Quoted characters are literal tokens. Brackets mean optional, braces mean repetition. Keep the existing precedence ladder and block syntax.

```text
program     = { function | statement } EOF
function    = "fn" IDENTIFIER "(" [ parameters ] ")" block
parameters  = IDENTIFIER { "," IDENTIFIER }
block       = "{" { statement } "}"
statement   = "let" IDENTIFIER "=" expression ";"
            | IDENTIFIER "=" expression ";" | "print" expression ";"
            | block | "if" expression block [ "else" block ]
            | "while" expression block | "return" expression ";"
expression  = logicalOr
logicalOr   = logicalAnd { "||" logicalAnd }
logicalAnd  = equality { "&&" equality }
equality    = comparison { ("==" | "!=") comparison }
comparison  = sum { ("<" | "<=" | ">" | ">=") sum }
sum         = product { ("+" | "-") product }
product     = prefix { ("*" | "/") prefix }
prefix      = ("!" | "-") prefix | primary
primary     = INTEGER | "true" | "false" | "(" expression ")"
            | IDENTIFIER [ "(" [ arguments ] ")" ]
arguments   = expression { "," expression }
```

Only the program parser accepts `fn`. Only a function body, including its nested statements, accepts `return`. The two words are now reserved and comma is punctuation. Keep case-sensitive ASCII identifiers, existing numeric scanning, whitespace and 1-based positions. No trailing commas, empty return, semicolon after a declaration, anonymous functions, chained calls, standalone call statements or assignment expressions. `let ignored = log(5);` is legal if `log` returns a value.

### 1.2 Decisions and error order

| Decision | Behaviour to implement |
|---|---|
| Names | Separate function registry and variable environments. `f` reads a variable, `f()` calls a named function. They may share spelling. Functions cannot be stored or passed as values. |
| Preparation | Lex the whole input, parse the whole program, then register top-level functions in source order before executing any statement. Reject the second duplicate at its name. Bodies remain dormant. Forward calls and mutual recursion work. Global variables appear only as their declarations execute. |
| Parameters | Zero or more distinct names. Duplicate parameter is a parse error at the second name. Bind by value to fresh locals. Integers and Booleans retain their existing dynamic types. Never mutate a shared `big.Int`. |
| Calls | On reaching a call, resolve the name, verify exact argument count (arity), then evaluate arguments once, left to right, in the caller. Check depth immediately before pushing. Argument effects survive a later depth failure. Skipped operands perform none of these steps. |
| Scope | The parameter environment's parent is the run's global environment. The function's outer body shares the parameter scope. `let` there cannot redeclare a parameter. Nested blocks can shadow it. Assignment updates the nearest existing owner, including a global. |
| Return | Evaluate the expression once. Discard the current invocation's pending work, deliver one value and resume the caller. Reaching the end without returning is a runtime error at the call site, even for an empty body. Uncalled bodies need no static return proof. |
| Depth | The program frame counts as zero. Default maximum 256 active function invocations, injected per run for tests. Exactly the limit is legal. An attempted extra push fails at the callee name. Completed calls consume no depth. |
| Failure | Stop at the first error. Preserve completed output. Report the original location with active call sites from innermost to outermost. A rejected call never appears as an entered frame. |

The separate namespaces, outer body scope, expression-only calls, ordering of depth checks and default of 256 are explicit v4 design choices for previously unspecified details. Preserve v3 integer precision, division towards zero, type checks, fresh loop blocks, assignment RHS timing and short-circuit behaviour. Defer closures in amlang, first-class functions, overloads, variadic/default arguments, new value types, tail-call optimisation, bytecode, hosting, quotas and all SaaS work.

## 2. Teach these concepts before coding the runtime

### 2.1 Two implementations of the same call

Use `print 2 + fact(3);`. Ask what must happen after the child returns. A **continuation** is the work still to do with a result. A **frame** holds the state of one live invocation. A **stack** removes the most recently added item first.

| Question | Recursive Go evaluator | amlang-owned stack, chosen for v4 |
|---|---|---|
| Where does the caller wait? | A suspended Go function keeps local variables and a return point. | Its frame remains below the callee, with pending actions and captured operands. |
| How does a child start? | Go invokes the evaluator for the body directly. | Add a frame, schedule its body, then let the same loop choose the next action. |
| How does it finish? | Go returns a value or a control signal through nested evaluator calls. | Pop exactly one frame. The caller's next action consumes the result. |
| Trade-off | Less machinery, but guest recursion grows host call depth. | Explicit inspection and control, at the cost of scheduling, retained state and cleanup. |

A slice recording names alongside recursive Go calls is a diagnostic log. It cannot resume a suspended calculation on its own. The decisive review question is **if the Go helper that initiated a call returns now, what data will let amlang finish the expression?** Never call `drive`, `runSource` or a recursive body evaluator from call dispatch. Recursive-descent parsing still uses Go recursion. These are separate concerns.

### 2.2 Trace a complete suspension

Use the `fact` definition in section 1 with `print 2 + fact(3);`. Each row shows the logical pending calculation, omitting observer bookkeeping. Read the stack from bottom to top.

| Transition | Live invocations above root | Suspended work | Value available |
|---|---|---|---|
| Root evaluates 2, calls fact | fact(3) | root adds 2 and prints | — |
| First recursive call | fact(3), fact(2) | root, then multiply by 3 and return | — |
| Second recursive call | fact(3), fact(2), fact(1) | root, ×3, ×2 | — |
| Base case returns | fact(3), fact(2) | resume ×2 | 1 |
| Multiply and return | fact(3) | resume ×3 | 2 |
| Multiply and return | none | resume +2 | 6 |
| Root finishes | none | print, then empty | 8 |

Point out that three invocations share one declaration and have three different `n` bindings. Remove the multiplication from the example and ask what work disappears. This distinguishes saving a value from saving the operation that needs it.

### 2.3 Scope and control are different chains

```text
let x = 1;
fn read() { return x; }
fn outer(x) { return read(); }
print outer(9);
```

The return path is `read → outer → root`. The lookup path for `x` is `read locals → globals`. It prints 1. A lookup through the caller would print 9, demonstrating dynamic scope. In contrast, `read(x)` with a named parameter would evaluate the argument in `outer` first. An argument is the expression supplied by a caller. A parameter is the name bound by the callee.

### 2.4 Parse once, execute conditionally

Trace `print -f(1,g())*2;`. The outer primary consumes `f` and sees `(`. Its first full expression leaves a comma. The inner call consumes its own empty pair and leaves the outer closing parenthesis. The outer call consumes that closing token and leaves `*` for Product. The tree is `multiply(negate(call f(1,call g())),2)`. Neither function is resolved during parsing. Thus `false && missing()` succeeds but `false && missing(,)` fails to parse.

### 2.5 Values, ordering and early exit

```text
let n = 0;
fn next() { n = n + 1; return n; }
fn pair(a,b) { return a*10+b; }
print pair(next(), next());
```

The first call stores 1 in slot zero. The second stores 2 in slot one. Only then does `pair` start. Its result is 12, and the largest active depth is one. In `fn f(){while true {if true {return 8;}} return 0;}`, the pending loop test and later return belong to the same invocation. Dropping that frame removes both. A runtime error instead stops every invocation.


## 3. Map the design onto the Go checkout

| Area | Integration point and responsibility |
|---|---|
| Tokens and AST | Extend `token.go`, `lexer.go` and `ast.go`. Preserve existing spellings such as `LEFT_PARANTHESIS` and `MULITPLY` if present. |
| Parser | `Parse` owns declarations, `statement` checks the return context, `primary` distinguishes a name from a call. Use the actual `LogicalOR` entry point for arguments and return expressions. |
| Runtime | Build `machine.go` beside the current evaluator. Keep `applyBinary`. Switch `eval.go` entry points only after parity checks. Keep `execution.statement` and `evaluateObserved` adapters for direct tests. |
| Scope and values | Reuse `Environment.owner`, `NewEnvironment`, `Value` and immutable operations on big integers. No function value tag. |
| Reports | Extend `inspection.go` descriptors and trees. Keep `runProgram`, the CLI and HTTP handler on one execution path. Review `web/app.js` when selecting non-contiguous trace entries. |
| Tests | Add focused `v4_test.go` rows progressively. Keep earlier suites intact unless a specific old assumption conflicts with the new grammar. |

### Runtime invariants for the instructor

- Each run owns a fresh registry, global environment, root frame, depth limit and result slot. No mutable package-level interpreter state. A declaration stores its syntax and source index. A frame stores its call site, source index, pending actions and active trace completions.
- A frame's queued actions retain the environments and intermediate values they need through **Go closures**. A Go closure is a function value carrying access to surrounding variables. This implementation detail adds no closure syntax to amlang. An explicit tagged action struct with data fields is also valid if it preserves the same scheduling rules.
- `later` pushes work onto the current frame. `drive` removes an action **before** running it, then reads the top frame again. The helper that schedules a child returns to this loop. No helper invokes the loop recursively.
- The machine's `value` slot holds the most recently completed result. Copy the left operand before scheduling the right. Store each argument before starting the next. Never use this slot as the sole storage for a suspended operand.
- For `print 2+3;`, queue printing first and expression evaluation second. The latter runs first. The binary step schedules “after left” and then the left child. “After left” saves 2 and schedules addition and then 3. Addition leaves 5 for printing. With `false && bad()`, “after left” schedules no right child.
- Push a new frame only after argument collection. A frame's pending actions keep its locals alive. Pop clears the removed pointer. Completed actions clear their backing-slice slots. Depth is derived from the stack, avoiding a second counter that can drift.
- A successful return completes the return observer, closes active enclosing statements and discards remaining actions in that frame. The waiting call observer lives in its caller. A failure records pending observations inside out and collects the call sites before clearing the run. A completed sibling must never appear in a later backtrace.

## 4. Observable behaviour

Keep 1-based token positions. Report lexer errors before parsing, syntax errors before registration and duplicate functions before executing any print. The reference performs registration at the start of the existing evaluation phase. A missing variable or function fails only if reached. Unknown function and wrong arity precede evaluation of argument expressions.

| Input or outcome | Expected observation |
|---|---|
| Empty program or declarations alone | Exit 0, no output |
| Valid program | One LF per completed print, no stderr |
| Invalid file path or command arguments | Nonzero status and existing file or usage diagnostic |
| Lex, parse or duplicate function error | No stdout, nonzero status |
| Runtime failure | Keep prior output, stop once, nonzero status |
| Web report | Preserve tokens, AST, phase, output, trace and error fields. Internal errors omit the filename. |

For a file named `bad.aml` use these exact lines.

```text
print 1;
fn a(){return b();}
fn b(){return 1/0;}
print a();
```

Stdout contains `1` and LF. The expected stderr follows.

```text
bad.aml:3:16: division by zero
  at b (2:15)
  at a (4:7)
```

Call-site coordinates point to names. Function-body statements use IDs under the declaration's body, e.g. `stmt-2.1.1`. Parameters use `stmt-2.p1`. Expressions retain their source IDs. Repeated invocations may visit the same node many times. Report the owning syntax tree's 1-based statement number, even if control later returns to an earlier tree. Do not invent runtime steps for a declaration or a skipped operand.

## 5. Guided task packets

Aim for 30–40 minute evenings. Try five minutes to recall, 20–25 to build and the remaining time to check and explain. Split a packet across evenings when needed. Use a buffer after the parser, after the machine and before delivery. The learner controls pace. Never rush an explanation to meet a calendar.

Each packet starts with a learner-facing question. **0** is the first edit, **1** is targeted help, **2** names the exact instructor material to adapt. Give only the current stage. The check is also the exit criterion. Any substep that merits its own turn gets its own attempt and check.

### V4-00 · Baseline and design

**Ask** “If Go returns from the helper that started a call, where will the waiting multiplication live?” Use sections 2.1–2.2. First locate the current recursive child evaluations and the entry point used by reports.

- **0** Run the existing tests from the actual module. Record the result and sketch one suspended multiplication.
- **1** In `3 * fact(2)`, circle the saved 3 and the operation which will use it.
- **2** Supply the worked table in section 2.2. This is a read-only design task. Explain the two approaches and the chosen one.
- **Check** Record the baseline and identify a place to save the operand, operation and return destination. Keep pre-existing failures distinct.

### V4-01 · Scanner boundaries

**Ask** “Where should `fn2` split?” It is one identifier. Scan an entire name before classifying it.

- **0** Extend the keyword switch and punctuation path. Add only the scanner part of `TestV4Syntax`.
- **1** Compare the first token's text and start column before considering its kind. Comma is one character.
- **2** Use section 12.1 token and lexer hunks. Reuse the existing EOF handling.
- **Check** `fn fn2,return returned` yields FN, identifier, comma, RETURN, identifier and EOF at columns 1, 4, 7, 8, 15, 23.

### V4-02 · Model the syntax

**Ask** “Which of these nodes can appear under a multiplication?” A call produces a value. A declaration and return control execution.

- **0** Define the three node shapes and marker methods. Preserve tokens for diagnostics.
- **1** The parameters are name tokens. Arguments are expressions. The body can use the existing block type.
- **2** Use section 12.1 AST additions. Check interface membership with `var _ Expr = CallExpr{}` and equivalent Stmt assertions.
- **Check** The module compiles with the three assertions. No runtime changes yet.

### V4-03 · Declarations and legal returns

**Ask** “Should `if false {return 1;}` at file scope be accepted?” No. Context is determined while parsing, even in an unexecuted branch.

- **0** First parse an empty top-level declaration using `Parse` and `block`. Then add parameters, duplicate detection and the body context flag. Finally parse a required return expression and semicolon.
- **1** If an inner block rejects a return, inspect where the flag resets. If a later outer return succeeds, inspect where it leaks. Only the function parser owns that flag.
- **2** Use section 12.1 Parser field, `Parse`, `statement`, `expect` and `function` hunks. Exclude primary and call for now.
- **Check** Parse `fn f(x){if true{return x;}}` into one declaration. Append `return 0;` and expect a parse error. Reject duplicate names and nested declarations. Check with `parseV4` for positive rows and direct `Parse` for negative ones.

### V4-04 · Calls in expressions

**Ask** “Who consumes the second closing parenthesis in `f(1,g())`?” Trace section 2.4.

- **0** After consuming an identifier, inspect the next token. Parse zero or more full arguments only when it is an opening parenthesis.
- **1** If a comparison or logical expression stops early, check the argument entry point. Leave each comma for the argument loop.
- **2** Use section 12.1 primary and `call` changes plus `TestV4Syntax`.
- **Check** Verify the nested AST and reject `print f(1,);`. Do not evaluate these trees using the old evaluator.

### V4-05 · Registration and lifetime

**Ask** “Why can `f` be called before its declaration while a later `let x` is still unavailable?” Registration records syntax without running bodies.

- **0** Build a per-run map from name to declaration and source index. Use a small helper accepting `[]Stmt` if convenient. Test registration in isolation before adding execution.
- **1** A print before a duplicate declaration must produce nothing. Find the first place an output write could happen during the scan.
- **2** Adapt section 12.3 definition and the first loop in `runLimited` into the helper. Return the map and error. Fold it into the runtime later or keep the helper.
- **Check** `print 1;fn f(){}fn f(){}` fails registration at the second name. A reference to a later unique declaration resolves to its actual index.

### V4-06 · Own the execution loop

**Ask** “If we want A then B on a last-in-first-out stack, which goes on first?” Push B first.

- **0** Create frame, action, machine, constructor, stack helpers and `drive` in a new file. Keep v3 connected. Start with dummy actions appending letters to a test string.
- **1** Remove the selected action before invoking it. Re-read the active frame every iteration, including after a push or pop.
- **2** Use section 12.3 through `finish` plus `drive`, `pop` and `fail`. Omit `runLimited` until statement scheduling exists. Include only used imports. See section 6 for the action test.
- **Check** Scheduling B, then A, with A scheduling C, yields ACB. An empty root completes at depth zero.

### V4-07 · Resume expressions

**Ask** “When the right child overwrites the result slot, where is the left child?” Trace section 3.

- **0** Schedule literals and lookups first, then unary and binary work. Save the completed left value in the waiting action. Schedule a logical right side only when required.
- **1** If `2+3*4` produces 24, inspect the saved left value. If a skipped name fails, inspect when the right side was queued.
- **2** Use section 12.3 `watch` and `expression`. Temporarily omit the CallExpr arm. Use the existing `applyBinary`. For a focused test, schedule the parsed print's expression and drive once.
- **Check** The new engine alone yields 14 for `2+3*4` and false for `false && missing`. The v3 entry point alone cannot prove this.

### V4-08 · Statements and loops

**Ask** “What should a loop schedule after the body?” A new condition test with the surrounding environment. Every executed block gets fresh locals.

- **0** Add sequencing and print, then declaration and assignment, then block, if and while. Test through `runLimited` directly. Reuse the registry pass.
- **1** If output is reversed, check the order used to queue the sequence. If a loop body redeclares a name on the second pass, inspect the allocation of the block environment.
- **2** Adapt section 12.3 `sequence`, `statement` and `runLimited`. Defer ReturnStmt to V4-10. Avoid switching production entry points until parity is demonstrated.
- **Check** `let i=0;while i<3 {let x=i;print x;i=i+1;}` prints 0, 1, 2 on separate lines. Test a failed assignment RHS preserves its old value.

### V4-09 · Prepare and enter a call

**Ask** “Which invocation owns the arguments of `pair(next(),next())`?” The caller evaluates them before the new pair frame exists.

- **0** Resolve and check arity, schedule entry, then queue argument evaluation and storage in reverse slot order. Bind values in a fresh environment whose parent is globals. Push a frame and schedule the body's statement list directly.
- **1** Trace one slot write. Pushing the new frame early misroutes the caller's actions. An extra body environment accidentally allows local redeclaration of a parameter.
- **2** Use section 12.3 `call` and its dispatch arm. Include the depth guard here. Test an intentionally falling-through body before return support.
- **Check** `fn f(a,b){print a;print b;}print f(3,4);` prints 3 then 4 and fails with missing return. `f(1/0)` with this same definition reports wrong arity first.

### V4-10 · Return and resume

**Ask** “Which pending operations must disappear when a return fires inside a loop?” Only work belonging to the returning invocation.

- **0** Schedule the return expression before the pop action runs. Keep its completed value intact. Resume by letting the dispatcher choose the caller.
- **1** If a later print executes, find which frame owns it. If the caller sees zero, inspect writes between the pop and the waiting action.
- **2** Use section 12.3 ReturnStmt, `pop` and the empty-frame case in `drive`. Preserve observer completion. Then connect section 12.2 entry points, retaining the original arithmetic helper.
- **Check** `fn f(){while true {if true{return 8;}print 99;}return 0;}print 2+f();` prints only 10. Run the old suites immediately after switching entry points.

### V4-11 · Scope and argument effects

**Ask** “Can a caller's parameter hide a global from another top-level function?” Use sections 2.3 and 2.5.

- **0** Add paired tests for lookup and shadowing, then a stateful two-argument test.
- **1** If `read()` sees 9, inspect the parent pointer. If the pair prints 21, inspect evaluation order and storage order separately.
- **2** Use the corresponding section 12.4 rows and section 12.3 `call`. Keep parameter bindings and outer body declarations in one scope.
- **Check** Observe 1 for lexical lookup, 12 then 2 for the pair example with `print n;` appended, and an unchanged caller variable after parameter reassignment.

### V4-12 · Recursion, depth and failures

**Ask** “Why can `id(id(1))` run at limit one while `down(1)` calling `down(0)` cannot?” Count simultaneous invocations.

- **0** First trace factorial, then test mutual recursion, limit boundaries and failure cleanup. Finish with the host-stack probe in section 12.4.
- **1** If the base case fails at the exact limit, check whether root was counted. If the backtrace is empty, inspect frames before cleanup. A name stack plus recursive execution fails architectural review.
- **2** Adapt section 12.3 `depth`, `fail` and entry guard plus `TestV4Depth` and the diagnostic rows.
- **Check** Factorial of 6 yields 720. A chain of 20,001 live calls with the test limit raised reaches its base with fewer than 128 captured Go frames under the reference test conditions. The next push beyond a small limit fails predictably. Keep the normal limit at 256.

### V4-13 · Workbench and inspection

**Ask** “After a forward call, does the last trace step have the highest statement number?” Use `print f(1);fn f(x){return x+1;}`.

- **0** Describe function, parameter, return and call trees. Tie each completion to its owning tree. Inspect the trace selector on a forward call and an uncalled declaration.
- **1** If highlighting jumps to the caller's tree during the body, inspect the frame's source index. A missing selector match must never produce index −1.
- **2** Use section 12.5 inspection and selector hunks plus `watch`, return completion and `TestV4Trace`.
- **Check** Every trace ID exists in its owning tree. The call completes after the return. A skipped call appears in the tree only. Manually inspect the workbench before claiming UI verification.

### V4-14 · Delivery

**Ask** “Which checks would still pass if the implementation secretly used recursive Go calls?” Explain the separate roles of output checks, the stack probe and code review.

- **0** Run section 6, add small examples using the repository's naming convention and update learner-facing documentation with grammar, decisions and limits.
- **1** Reproduce the first failure with the smallest input. Inspect the actual built executable for exit status.
- **2** Supply only the missing fixture, verification command or documentation paragraph. Use section 10 for the record.
- **Check** Record regressions, CLI evidence, report evidence, manual checks, architecture review and anything still unverified. End v4 here.


## 6. Verification plan

Use a single focused check during a teaching turn. Run the wider suite at integration boundaries. In the module, `go test -run '^TestV4Syntax$' -count=1` selects one test. Before the production switch, call the new machinery directly. These are optional instructor fixtures for intermediate milestones. Add only the relevant fixture and its imports, and adapt to any helper names the learner chose.

```go
func TestV4Actions(t *testing.T) {
    m := newMachine(NewEnvironment(nil), io.Discard, nil, 2)
    got := ""
    m.later(func() error { got += "B"; return nil })
    m.later(func() error {
        got += "A"
        m.later(func() error { got += "C"; return nil })
        return nil
    })
    if err := m.drive(); err != nil || got != "ACB" || m.depth() != 0 {
        t.Fatal(got, err, m.depth())
    }
}

func TestV4ExpressionOnly(t *testing.T) {
    for src, want := range map[string]string{
        "print 2+3*4;": "14", "print false && missing;": "false",
    } {
        m := newMachine(NewEnvironment(nil), io.Discard, nil, 2)
        x := parseV4(t, src)[0].(PrintStmt).expr
        m.expression(x, m.globals)
        if err := m.drive(); err != nil || m.value.String() != want {
            t.Fatal(src, m.value, err)
        }
    }
}

func TestV4Sequence(t *testing.T) {
    var b bytes.Buffer
    ss := parseV4(t, "let i=0;while i<3 {let x=i;print x;i=i+1;}")
    if err := runLimited(ss, &b, nil, 2); err != nil || b.String() != "0\n1\n2\n" {
        t.Fatal(b.String(), err)
    }
}
```

Use `testing` and `io` for the action test, add `parseV4` from section 12.4 for expression parsing, then `bytes` for the sequence. These fixtures can live in the same test file as section 12.4. At V4-09 substitute the packet's input, expected output and expected error in a separate sequence test.

### Final gate

1. Run `gofmt` on the files edited for this task. Review the diff for unrelated changes. Run `go test -count=1 -timeout 60s ./...`, `go vet ./...` and, where supported, `go test -race -count=1 -timeout 90s ./...`.
2. Build a temporary executable with `go build -o "$tmp/aml" .` after `tmp=$(mktemp -d)`. Save section 1 and section 4 examples in that temporary directory. Run from there with `./aml bad.aml` for the exact filename prefix. Check stdout, stderr and process status separately. Check a late parse error, unreadable path, wrong argument count and a valid empty file too.
3. Run `go run . --web` with the repository sample directory available. Check tokens, tree, trace and output for `TestV4Trace`. Select a declaration that never runs, step through a nested return, then run a second program to verify fresh globals. Stop the server after use. A report test alone does not verify browser rendering.
4. Review the call path. `drive → action → scheduling helper → return to drive` must be bounded in Go regardless of guest depth. The probe samples Go callers at a deep base case. Its threshold is a regression guard, not a universal Go runtime guarantee. Use the code review too.
5. Verify invalid inputs stop cleanly, prior completed lines survive runtime failure and a new invocation starts clean. Test `fn f(){return f();} print false && f();` with a small limit. It must print false. Do not use an unbounded loop for a depth test. A depth limit does not constrain arbitrary loops, integer growth or report size.

## 7. Debug the earliest mismatch

| Symptom | First thing to inspect |
|---|---|
| `fn2` starts with FN | End of name scan before keyword lookup |
| Nested call loses a comma | Cursor immediately after consuming inner closing parenthesis |
| Later function is missing | Registration pass and whether the map survives for the entire run |
| Duplicate definition prints first | Registration and execution accidentally interleaved |
| `f(x)` sees the wrong x | Environment used for arguments versus parent chosen for locals |
| Both arguments equal the last result | When the result slot was copied and which index was captured |
| Wrong arithmetic after recursion | Saved operand in the caller's waiting action |
| Loop continues after return | Pending actions still owned by an outer frame or recursive Go loop |
| Short-circuited call appears in trace | When its expression action was scheduled |
| Extra trace nodes on failure | Check active completions versus work queued but never begun |
| Depth leaks across calls | Root offset, pop path and per-run construction |
| Deep call works but Go grows with n | Look for nested drive, evaluate, execute or direct body calls |
| Trace highlights the wrong function | Declaration index, body child ID and selector range |

## 8. Session persistence

Use the project's existing progress format if present. Otherwise an optional `amlang-interpreter/AGENT_PROGRESS.md` entry can look like this. This is an example, never evidence of learner progress.

```text
Release: v4
Completed: V4-00 through V4-06
Active: V4-07 / stage 1 / binary continuation
Observed: action test passed. Expression test returned 24 for 2+3*4.
Understanding: unclear where to save the left operand.
Next: inspect the value captured before the right child starts.
Pending: expression parity and remaining v4 checks.
```

Save only observed facts. If time runs out during a trace, checkpoint the exact point and next question. On resume recheck relevant files and evidence. Preserve older milestones and any current unrelated work.

## 9. Optional concept prompts

Use one only when useful. Instructor answers follow each prompt.

- **Can we register variables alongside functions?** Doing so would change when an initializer runs or make an unexecuted binding visible. V4 registers function syntax only.
- **Why does pass-by-value work with a pointer inside Value?** Rebinding copies the value descriptor. Arithmetic allocates a fresh big integer. Mutating the shared pointed-to integer would violate the language rule.
- **Could an action be data instead of a Go closure?** Yes. A tagged action can carry the operator, saved operand and environment. A switch performs the action. This makes saved state easier to inspect but requires explicit variants.
- **What makes recursion terminate?** A reachable base case and progress toward it. The depth guard is a fallback for excessive active invocations.
- **Why two levels of stacks?** The outer stack orders invocations. Each frame's work stack orders operations within one invocation. Ordinary nested blocks share the frame, which is why a return can abandon them together.

## 10. Delivery handoff

Summarise the learner's working behaviour, files changed, exact checks and unresolved questions. Distinguish reference verification from what you observed in their checkout. Show one small sample the learner can change. Record any skipped UI or environment-dependent checks. Stop before SaaS design.

## 11. Autonomous mode

Only on explicit delegation for the remaining implementation, inspect current progress, make the smallest compatible changes in dependency order and run section 6. Keep unrelated changes intact. Report actual outcomes, limitations and the next unresolved issue if any. Resume GUIDED on request. A request to show the answer or edit one function does not delegate the rest.

## 12. Instructor reference · keep closed during ordinary turns

The reference is a complete v4 change set against the retrieved v3 module, with unchanged arithmetic, environment, value, CLI and web infrastructure supplied by that baseline. It is not a standalone replacement project. Read diff lines beginning with a single plus as additions and minus as removals. Context lines locate a change. Use the whole-file blocks as instructor material. Never paste diff prefixes into Go files. Inspect the learner's actual code before adapting anything.

**Staging rule.** A final file can depend on later packets. For a stage 2 answer, extract only the named portion, remove references to future cases, include required imports and run the current check. Keep the v3 production entry point until V4-10. The reference uses standard library packages only.


### 12.1 Syntax changes · V4-01 to V4-04

#### token.go

```diff
--- a/token.go
+++ b/token.go
@@ -57,3 +57,9 @@
 		message,
 	)
 }
+
+const (
+	FN     TokenKind = "fn"
+	RETURN TokenKind = "return"
+	COMMA  TokenKind = ","
+)
```


#### lexer.go

```diff
--- a/lexer.go
+++ b/lexer.go
@@ -53,6 +53,10 @@
 			}
 
 			switch term := string(source[start:idx]); term {
+			case "fn":
+				kind = FN
+			case "return":
+				kind = RETURN
 			case "let":
 				kind = LET
 			case "print":
@@ -98,7 +102,7 @@
 			idx++
 		case ch == '+' || ch == '-' || ch == '/' || ch == '*' ||
 			ch == '(' || ch == ')' || ch == ';' || ch == '}' ||
-			ch == '{':
+			ch == '{' || ch == ',':
 			kind = TokenKind(ch)
 
 		default:
```


#### ast.go

```diff
--- a/ast.go
+++ b/ast.go
@@ -75,3 +75,21 @@
 func (PrintStmt) isStmt()       {}
 func (IfStmt) isStmt()          {}
 func (WhileStmt) isStmt()       {}
+
+type FunctionStmt struct {
+	name   Token
+	params []Token
+	body   BlockStmt
+}
+type ReturnStmt struct {
+	keyword Token
+	expr    Expr
+}
+type CallExpr struct {
+	name Token
+	args []Expr
+}
+
+func (FunctionStmt) isStmt() {}
+func (ReturnStmt) isStmt()   {}
+func (CallExpr) isExpr()     {}
```


#### parser.go

```diff
--- a/parser.go
+++ b/parser.go
@@ -3,6 +3,7 @@
 import "fmt"
 
 type Parser struct {
+	inFunction bool
 	tokens     []Token
 	currentIdx int
 }
@@ -29,7 +30,11 @@
 func (p *Parser) primary() (Expr, error) {
 	switch tok := p.peek(); tok.Kind {
 	case IDENTIFIER: //	leaf
-		return NameExpr{token: p.advance()}, nil
+		name := p.advance()
+		if p.peek().Kind == LEFT_PARANTHESIS {
+			return p.call(name)
+		}
+		return NameExpr{token: name}, nil
 	case INTEGER: //	leaf
 		return IntegerExpr{token: p.advance()}, nil
 	case TRUE, FALSE: //	leaf
@@ -179,6 +184,21 @@
 func (p *Parser) statement() (Stmt, error) {
 	start := p.peek()
 	switch start.Kind {
+	case FN:
+		return nil, start.problem("function must be top-level")
+	case RETURN:
+		if !p.inFunction {
+			return nil, start.problem("return outside function")
+		}
+		p.advance()
+		x, err := p.LogicalOR()
+		if err != nil {
+			return nil, err
+		}
+		if _, err = p.expect(SEMI_COLON, "';'"); err != nil {
+			return nil, err
+		}
+		return ReturnStmt{start, x}, nil
 	case LEFT_BRACE:
 		return p.block()
 	case PRINT:
@@ -302,6 +322,14 @@
 	var statements []Stmt
 
 	for p.peek().Kind != EOF {
+		if p.peek().Kind == FN {
+			f, err := p.function()
+			if err != nil {
+				return nil, err
+			}
+			statements = append(statements, f)
+			continue
+		}
 		stmt, err := p.statement()
 		if err != nil {
 			return nil, err
@@ -350,3 +378,68 @@
 
 	return left, nil
 }
+
+func (p *Parser) expect(k TokenKind, label string) (Token, error) {
+	if p.peek().Kind != k {
+		return Token{}, p.peek().problem("expected " + label)
+	}
+	return p.advance(), nil
+}
+func (p *Parser) function() (FunctionStmt, error) {
+	p.advance()
+	var f FunctionStmt
+	name, err := p.expect(IDENTIFIER, "function name")
+	if err != nil {
+		return f, err
+	}
+	f.name = name
+	if _, err = p.expect(LEFT_PARANTHESIS, "'('"); err != nil {
+		return f, err
+	}
+	seen := map[string]bool{}
+	if p.peek().Kind != RIGHT_PARANTHESIS {
+		for {
+			t, e := p.expect(IDENTIFIER, "parameter")
+			if e != nil {
+				return f, e
+			}
+			if seen[t.Text] {
+				return f, t.problem("duplicate parameter " + t.Text)
+			}
+			seen[t.Text] = true
+			f.params = append(f.params, t)
+			if p.peek().Kind != COMMA {
+				break
+			}
+			p.advance()
+		}
+	}
+	if _, err = p.expect(RIGHT_PARANTHESIS, "')'"); err != nil {
+		return f, err
+	}
+	p.inFunction = true
+	defer func() { p.inFunction = false }()
+	f.body, err = p.block()
+	return f, err
+}
+func (p *Parser) call(name Token) (Expr, error) {
+	p.advance()
+	c := CallExpr{name: name}
+	if p.peek().Kind != RIGHT_PARANTHESIS {
+		for {
+			x, err := p.LogicalOR()
+			if err != nil {
+				return nil, err
+			}
+			c.args = append(c.args, x)
+			if p.peek().Kind != COMMA {
+				break
+			}
+			p.advance()
+		}
+	}
+	if _, err := p.expect(RIGHT_PARANTHESIS, "')'"); err != nil {
+		return nil, err
+	}
+	return c, nil
+}
```

### 12.2 Entry points and arithmetic

Complete file · `eval.go`

```go
package main

import (
	"io"
	"math/big"
)

type expressionObserver func(Expr, Value, error)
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

// Entry points retained for the CLI, reports and existing tests.
func execute(ss []Stmt, out io.Writer) error { return executeObserved(ss, out, nil) }
func executeObserved(ss []Stmt, out io.Writer, trace *[]evaluationStep) error {
	return runLimited(ss, out, trace, defaultDepth)
}
func evaluateObserved(x Expr, e *Environment, observe expressionObserver) (Value, error) {
	m := newMachine(e, io.Discard, nil, defaultDepth)
	m.observe = observe
	m.expression(x, e)
	err := m.drive()
	return m.value, err
}
func (r *execution) statement(s Stmt, e *Environment, id string) (Value, error) {
	m := newMachine(e, r.out, r.trace, defaultDepth)
	m.frame().top = r.top
	m.statement(s, e, id)
	err := m.drive()
	return m.value, err
}
```

### 12.3 Dispatcher, expressions, calls and statements

Complete file · `machine.go`

```go
package main

import (
	"fmt"
	"io"
	"math/big"
	"strings"
)

const defaultDepth = 256

type definition struct {
	fn  FunctionStmt
	top int
}
type action func() error
type frame struct {
	top    int
	site   Token
	todo   []action
	active []completion
}
type completion func(Value, error)
type machine struct {
	globals   *Environment
	functions map[string]definition
	frames    []*frame
	limit     int
	value     Value
	out       io.Writer
	trace     *[]evaluationStep
	observe   expressionObserver
}

func newMachine(e *Environment, out io.Writer, trace *[]evaluationStep, limit int) *machine {
	for e.parent != nil {
		e = e.parent
	}
	return &machine{globals: e, functions: make(map[string]definition), frames: []*frame{{}}, limit: limit, out: out, trace: trace}
}
func (m *machine) frame() *frame        { return m.frames[len(m.frames)-1] }
func (m *machine) depth() int           { return len(m.frames) - 1 }
func (m *machine) later(a action)       { f := m.frame(); f.todo = append(f.todo, a) }
func (m *machine) finish(v Value) error { m.value = v; return nil }

func runLimited(ss []Stmt, out io.Writer, trace *[]evaluationStep, limit int) error {
	m := newMachine(NewEnvironment(nil), out, trace, limit)
	for i, s := range ss {
		if fn, ok := s.(FunctionStmt); ok {
			if _, dup := m.functions[fn.name.Text]; dup {
				return fn.name.problem("duplicate function " + fn.name.Text)
			}
			m.functions[fn.name.Text] = definition{fn, i}
		}
	}
	for i, s := range ss {
		if _, ok := s.(FunctionStmt); ok {
			continue
		}
		m.frame().top = i
		m.statement(s, m.globals, topID(i))
		if err := m.drive(); err != nil {
			return err
		}
	}
	return nil
}

// Each iteration performs one pending action. Calls never invoke drive.
func (m *machine) drive() error {
	for {
		f := m.frame()
		i := len(f.todo) - 1
		if i < 0 {
			if m.depth() == 0 {
				return nil
			}
			return m.fail(f.site.problem("missing return in " + f.site.Text))
		}
		a := f.todo[i]
		f.todo[i] = nil
		f.todo = f.todo[:i]
		if err := a(); err != nil {
			return m.fail(err)
		}
	}
}
func (m *machine) pop() {
	i := len(m.frames) - 1
	m.frames[i] = nil
	m.frames = m.frames[:i]
}
func (m *machine) fail(err error) error {
	var stack strings.Builder
	for {
		f := m.frame()
		for i := len(f.active) - 1; i >= 0; i-- {
			f.active[i](Value{}, err)
		}
		if m.depth() == 0 {
			f.active = nil
			f.todo = nil
			break
		}
		fmt.Fprintf(&stack, "\n  at %s (%d:%d)", f.site.Text, f.site.Line, f.site.Column)
		m.pop()
	}
	m.value = Value{}
	if stack.Len() == 0 {
		return err
	}
	return fmt.Errorf("%w%s", err, stack.String())
}

// An active observer completes on normal exit, return or failure.
func (m *machine) watch(node treeNode, x Expr) {
	f := m.frame()
	top := f.top
	f.active = append(f.active, func(v Value, err error) {
		if x != nil && m.observe != nil {
			m.observe(x, v, err)
		}
		if m.trace != nil {
			*m.trace = append(*m.trace, makeStep(top, node, v, err))
		}
	})
	m.later(func() error {
		i := len(f.active) - 1
		f.active[i](m.value, nil)
		f.active[i] = nil
		f.active = f.active[:i]
		return nil
	})
}
func (m *machine) expression(x Expr, e *Environment) {
	m.later(func() error {
		if m.trace != nil || m.observe != nil {
			node, _ := describeExpression(x)
			m.watch(node, x)
		}
		switch n := x.(type) {
		case BooleanExpr:
			return m.finish(boolValue(n.token.Kind == TRUE))
		case IntegerExpr:
			z, ok := new(big.Int).SetString(n.token.Text, 10)
			if !ok {
				return n.token.problem("invalid integer")
			}
			return m.finish(intValue(z))
		case NameExpr:
			scope := e.owner(n.token.Text)
			if scope == nil {
				return n.token.problem("undefined name " + n.token.Text)
			}
			return m.finish(scope.bindings[n.token.Text])
		case UnaryExpr:
			m.later(func() error {
				v := m.value
				if n.token.Kind == NOT {
					if v.kind != boolKind {
						return n.token.problem("! requires a Boolean")
					}
					return m.finish(boolValue(!v.truth))
				}
				if v.kind != intKind {
					return n.token.problem("- requires an integer")
				}
				return m.finish(intValue(new(big.Int).Neg(v.number)))
			})
			m.expression(n.child, e)
		case BinaryExpr:
			m.later(func() error {
				left, op := m.value, n.token
				logical := op.Kind == AND || op.Kind == OR
				if logical {
					if left.kind != boolKind {
						return op.problem(op.Text + " requires a Boolean")
					}
					if left.truth == (op.Kind == OR) {
						return nil
					}
				}
				m.later(func() error {
					if logical {
						if m.value.kind != boolKind {
							return op.problem(op.Text + " requires a Boolean")
						}
						return nil
					}
					v, err := applyBinary(op, left, m.value)
					if err != nil {
						return err
					}
					return m.finish(v)
				})
				m.expression(n.rightChild, e)
				return nil
			})
			m.expression(n.leftChild, e)
		case CallExpr:
			return m.call(n, e)
		default:
			return fmt.Errorf("unexpected expression %T", x)
		}
		return nil
	})
}
func (m *machine) call(c CallExpr, e *Environment) error {
	d, ok := m.functions[c.name.Text]
	if !ok {
		return c.name.problem("undefined function " + c.name.Text)
	}
	if len(c.args) != len(d.fn.params) {
		return c.name.problem(fmt.Sprintf("%s expects %d arguments, got %d", c.name.Text, len(d.fn.params), len(c.args)))
	}
	args := make([]Value, len(c.args))
	m.later(func() error {
		if m.depth() >= m.limit {
			return c.name.problem("maximum call depth exceeded")
		}
		local := NewEnvironment(m.globals)
		for i, p := range d.fn.params {
			local.bindings[p.Text] = args[i]
		}
		m.frames = append(m.frames, &frame{site: c.name, top: d.top})
		m.sequence(d.fn.body.body, local, childID(topID(d.top), 0))
		return nil
	})
	for i := len(c.args) - 1; i >= 0; i-- {
		slot := i
		m.later(func() error { args[slot] = m.value; return nil })
		m.expression(c.args[i], e)
	}
	return nil
}
func (m *machine) sequence(ss []Stmt, e *Environment, id string) {
	for i := len(ss) - 1; i >= 0; i-- {
		m.statement(ss[i], e, childID(id, i))
	}
}
func (m *machine) statement(s Stmt, e *Environment, id string) {
	m.later(func() error {
		if m.trace != nil {
			m.watch(describeStatement(id, s), nil)
		}
		switch n := s.(type) {
		case DeclarationStmt:
			k := n.name.Text
			if _, ok := e.bindings[k]; ok {
				return n.name.problem("identifier " + k + " already declared")
			}
			m.later(func() error { e.bindings[k] = m.value; return nil })
			m.expression(n.initializer, e)
		case AssignmentStmt:
			m.later(func() error {
				scope := e.owner(n.name.Text)
				if scope == nil {
					return n.name.problem("undefined name " + n.name.Text)
				}
				scope.bindings[n.name.Text] = m.value
				return nil
			})
			m.expression(n.value, e)
		case PrintStmt:
			m.later(func() error { _, err := fmt.Fprintln(m.out, m.value); return err })
			m.expression(n.expr, e)
		case BlockStmt:
			m.later(func() error { return m.finish(Value{}) })
			m.sequence(n.body, NewEnvironment(e), id)
		case IfStmt:
			m.later(func() error {
				if m.value.kind != boolKind {
					return n.keyword.problem("if condition must be Boolean")
				}
				if m.value.truth {
					m.statement(n.thenBlock, e, childID(id, 0))
				} else if n.elseBlock != nil {
					m.statement(*n.elseBlock, e, childID(id, 1))
				}
				return m.finish(Value{})
			})
			m.expression(n.condition, e)
		case WhileStmt:
			var test action
			test = func() error {
				m.later(func() error {
					if m.value.kind != boolKind {
						return n.keyword.problem("while condition must be Boolean")
					}
					if m.value.truth {
						m.later(test)
						m.statement(n.body, e, childID(id, 0))
					}
					return m.finish(Value{})
				})
				m.expression(n.condition, e)
				return nil
			}
			m.later(test)
		case ReturnStmt:
			m.later(func() error {
				if m.depth() == 0 {
					return n.keyword.problem("return outside function")
				}
				f := m.frame()
				for i := len(f.active) - 1; i >= 0; i-- {
					if i == len(f.active)-1 {
						f.active[i](m.value, nil)
					} else {
						f.active[i](Value{}, nil)
					}
				}
				m.pop()
				return nil
			})
			m.expression(n.expr, e)
		default:
			return fmt.Errorf("unexpected statement %T", s)
		}
		return nil
	})
}
```

### 12.4 Syntax, behaviour, depth and report checks

Complete file · `v4_test.go`

```go
package main

import (
	"bytes"
	"io"
	"runtime"
	"strings"
	"testing"
)

func TestV4(t *testing.T) {
	for _, tc := range []struct{ src, out, problem string }{
		{"print f(); fn f(){return 7;}", "7\n", ""},
		{"fn unused(){print 9;}", "", ""},
		{"fn square(x){return x*x;} print 2+square(square(2))*3;", "50\n", ""},
		{"fn yes(x){return !x;} print yes(false || false);", "true\n", ""},
		{"fn f(n){if n<=1{return 1;}return n*f(n-1);} print f(6);", "720\n", ""},
		{"fn even(n){if n==0{return true;}return odd(n-1);} fn odd(n){if n==0{return false;}return even(n-1);} print even(11);", "false\n", ""},
		{"let x=1; fn read(){return x;} fn outer(x){return read();} print outer(9);", "1\n", ""},
		{"let x=2; fn inc(x){x=x+1; return x;} print inc(x); print x;", "3\n2\n", ""},
		{"fn s(x){{let x=3;print x;}return x;}print s(4);", "3\n4\n", ""},
		{"let n=0; fn next(){n=n+1;return n;}fn pair(a,b){return a*10+b;}print pair(next(),next()); print n;", "12\n2\n", ""},
		{"fn f(){while true {if true {{return 8;}} print 99;} return 0;} print 2+f();", "10\n", ""},
		{"fn bad(){print 88;return 1/0;} print false && bad();print true || missing();", "false\ntrue\n", ""},
		{"let f=2;fn f(){return f;}print f()+f;", "4\n", ""},
		{"print 1;fn f(a,a){}", "", "1:16: duplicate parameter a"},
		{"print 1;fn f(){}fn f(){}", "", "duplicate function f"},
		{"print 1;return 2;", "", "1:9: return outside function"},
		{"if false {fn f(){}}", "", "function must be top-level"},
		{"fn f(){return;}", "", "expected expression"},
		{"fn f(a,){}", "", "expected parameter"},
		{"print f(1,);", "", "expected expression"},
		{"fn f(x){let x=2;return x;}print f(1);", "", "already declared"},
		{"print f();let x=2;fn f(){return x;}", "", "undefined name x"},
		{"print unknown(1/0);", "", "1:7: undefined function unknown"},
		{"fn f(){}print f(1/0);", "", "expects 0 arguments, got 1"},
		{"fn f(b){if b{return 2;}}print f(true);print f(false);", "2\n", "missing return in f"},
		{"print 1;\nfn a(){return b();}\nfn b(){return 1/0;}\nprint a();", "1\n", "3:16: division by zero\n  at b (2:15)\n  at a (4:7)"},
	} {
		t.Run(tc.src, func(t *testing.T) {
			for _, report := range []*runReport{nil, {}} {
				var b bytes.Buffer
				err := runProgram([]byte(tc.src), &b, report)
				if b.String() != tc.out || (err == nil) != (tc.problem == "") || err != nil && !strings.Contains(err.Error(), tc.problem) {
					t.Fatalf("output %q err %v, want %q / %q", b.String(), err, tc.out, tc.problem)
				}
			}
		})
	}
}
func parseV4(t *testing.T, s string) []Stmt {
	t.Helper()
	ts, err := lex([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	ss, err := NewParser(ts).Parse()
	if err != nil {
		t.Fatal(err)
	}
	return ss
}
func TestV4Syntax(t *testing.T) {
	ts, err := lex([]byte("fn fn2,return returned"))
	if err != nil || len(ts) != 6 {
		t.Fatal(ts, err)
	}
	for i, k := range []TokenKind{FN, IDENTIFIER, COMMA, RETURN, IDENTIFIER, EOF} {
		if ts[i].Kind != k || ts[i].Column != []int{1, 4, 7, 8, 15, 23}[i] {
			t.Fatal(ts)
		}
	}
	ss := parseV4(t, "fn f(a,b){return a;}print -f(1,g())*2;")
	f := ss[0].(FunctionStmt)
	c := ss[1].(PrintStmt).expr.(BinaryExpr).leftChild.(UnaryExpr).child.(CallExpr)
	if len(f.params) != 2 || c.args[1].(CallExpr).name.Text != "g" {
		t.Fatal(f, c)
	}
}

type stackProbe struct{ count int }

func (p *stackProbe) Write(b []byte) (int, error) {
	p.count = runtime.Callers(0, make([]uintptr, 256))
	return len(b), nil
}
func TestV4Depth(t *testing.T) {
	for _, tc := range []struct {
		n     string
		limit int
		fail  bool
	}{{"0", 1, false}, {"1", 1, true}, {"20000", 20001, false}} {
		ss := parseV4(t, "fn down(n){if n==0{print 1;return 0;}return 1+down(n-1);}let result=down("+tc.n+");")
		var p stackProbe
		err := runLimited(ss, &p, nil, tc.limit)
		if tc.fail {
			if err == nil || !strings.Contains(err.Error(), "maximum call depth exceeded") || p.count != 0 {
				t.Fatal(err)
			}
		} else if err != nil || p.count == 0 || p.count >= 128 {
			t.Fatalf("Go frames %d, err %v", p.count, err)
		}
	}
	ss := parseV4(t, "fn id(x){return x;}print id(id(1));")
	if err := runLimited(ss, io.Discard, nil, 1); err != nil {
		t.Fatal(err)
	}
}
func TestV4Trace(t *testing.T) {
	var r runReport
	if err := runProgram([]byte("print f(1);fn f(x){return x+1;}print true||missing();"), io.Discard, &r); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	var visit func(treeNode, int)
	visit = func(n treeNode, i int) {
		ids[n.ID] = i
		for _, c := range n.Children {
			visit(c, i)
		}
	}
	for i, n := range r.Statements {
		visit(n, i+1)
	}
	var order []string
	for _, s := range r.Trace {
		if ids[s.NodeID] != s.Statement || s.Text == "missing" {
			t.Fatal(s)
		}
		order = append(order, s.Kind)
	}
	if strings.Join(order, ",") != "integer,name,integer,binary,return,call,print,boolean,binary,print" {
		t.Fatal(order)
	}
}
```

### 12.5 Inspector and workbench integration

#### inspection.go

```diff
--- a/inspection.go
+++ b/inspection.go
@@ -51,6 +51,12 @@
 	var token Token
 
 	switch stmt := stmt.(type) {
+	case FunctionStmt:
+		node.Kind = "function"
+		token = stmt.name
+	case ReturnStmt:
+		node.Kind = "return"
+		token = stmt.keyword
 	case DeclarationStmt:
 		node.Kind = "bind"
 		token = stmt.name
@@ -97,6 +103,8 @@
 	var token Token
 	var children []Expr
 	switch expr := expr.(type) {
+	case CallExpr:
+		kind, token, children = "call", expr.name, expr.args
 	case IntegerExpr:
 		kind, token = "integer", expr.token
 	case NameExpr:
@@ -149,6 +157,15 @@
 
 func buildStatementTree(id string, stmt Stmt) treeNode {
 	node := describeStatement(id, stmt)
+	switch n := stmt.(type) {
+	case FunctionStmt:
+		for i, t := range n.params {
+			node.Children = append(node.Children, treeNode{ID: fmt.Sprintf("%s.p%d", id, i+1), Kind: "parameter", Text: t.Text, Line: t.Line, Column: t.Column})
+		}
+		node.Children = append(node.Children, buildStatementTree(childID(id, 0), n.body))
+	case ReturnStmt:
+		node.Children = []treeNode{buildExpressionTree(n.expr)}
+	}
 
 	switch stmt := stmt.(type) {
 	case DeclarationStmt:
```


#### web/app.js

```diff
--- a/web/app.js
+++ b/web/app.js
@@ -368,9 +368,10 @@
     "Follow the executed expressions and statements.",
   );
   toolbar.append(statementSelector(focus.statement - 1, (index) => {
-    traceIndex = trace.findIndex((entry) => entry.statement === index + 1);
+    const match = trace.findIndex((entry) => entry.statement === index + 1);
+    if (match >= 0) traceIndex = match;
     renderStage("statement-select");
-  }, trace.at(-1).statement));
+  }, report.statements.length));
   stage.append(toolbar);
 
   const steps = element("div", "trace-steps");
```

### 12.6 Verification record

The instructor changes were exercised in a temporary copy of the retrieved module with Go 1.27.1 on macOS arm64. The fetched v3 suites passed before the changes. The v4 version passed those suites, the new function tests, Go vet and race-enabled tests. The built executable printed 720 for factorial of 6 and returned status 1 with the nested diagnostic from section 4 on the failure example. The JavaScript syntax check passed. Browser interaction remains a manual check. None of these results certifies a different checkout.

## 13. Last instruction to the tutor

Start with the earliest evidence-supported packet. Use one question, one concrete trace and one next action. Wait for the learner. If the reason remains unclear, stay with that idea even when the implementation already works.
