# Compile stops

How a compiler stop ends compilation in upstream DWScript, how go-dws implements it today,
and the broader target behind the fixture-backed compile-stop work. Line references are as of branch
`feat/compile-stop-model` (October 2026). Upstream references are to
`DWScript-Language-Server/DWScript/Source`.

## 1. Upstream model

DWScript compiles in **one pass**. The tokenizer is pulled lazily by the compiler, so lexing,
parsing, symbol resolution and type checking for a construct all happen at the same time, and
every message is appended to `TdwsCompileMessageList` in the order the compiler produced it.
`TdwsMessageList.AddMessage` (`dwsErrors.pas:433`) only appends, and nothing sorts the list
afterwards.

There are two kinds of error call (`dwsErrors.pas:762-874`):

| Call | Effect |
|---|---|
| `AddCompilerError` / `AddCompilerErrorFmt` | Appends a message. Compilation continues. |
| `AddCompilerHint` / `AddCompilerWarning` (+`Fmt`) | Appends if the hint level allows it or warnings are enabled. Compilation continues. |
| `AddCompilerStop` / `AddCompilerStopFmt` (`:841-874`) | Appends the error, sets `State := mlsStopped`, then **raises `ECompileError`** (`dwsErrors.pas:290`). |

`ECompileError` is caught in only three places:

- at the top of `TdwsCompiler.Compile` (`dwsCompiler.pas:1743`), which swallows it;
- in `RecompileInContext` (`:2262`), which does the same;
- in the `{$INCLUDE}` reader in `ReadInstrSwitch` (`:12631`), which re-raises it.

A stop therefore unwinds the whole compiler. Nothing after it is tokenized, parsed, resolved or
checked, so **no message after a stop exists**. That covers later syntax errors, later semantic
errors, and lexer messages beyond the stop point.

**Anchoring.** Most parser-shaped messages are anchored at `FTok.HotPos`
(`dwsTokenizer.pas:296`), the start of the token the compiler was looking at. Because emission
follows reading, an inner expression's error precedes the error of the expression containing it,
even when the outer error is displayed further left. A stop raised inside a call's argument list
still keeps every error already emitted for the arguments it finished reading
(`missing_parenthesis1`: `Invalid Operands` at 1:30 comes before `")" expected` at 1:35).

**Completion-point messages.** Some messages are emitted when a construct is *finished*, not
where it is declared:

- `ReadProcBody` raises `CPE_EndOfBlockExpected` as a stop (`dwsCompiler.pas:4155`) before it
  reaches `HintUnusedSymbols` / `HintUnusedResult` (`:4157-4158`). An unfinished routine body
  therefore never reports its unused locals (`block_unfinished2`), even though the declaration
  comes before the stop.
- `ReadBlocks` (`:4540`) and `ReadWith` (`:7022`) emit `HintUnusedSymbols` at block end, in the
  same way.
- `Compile` calls `HintUnusedPrivateSymbols` (`:1726`) and then `CurrentProg.Table.Initialize`
  (`:1729`) after `ReadScript` returns. `Initialize` reaches `CheckMethodsImplemented` and
  `CPE_ForwardNotImplemented` (`dwsSymbols.pas:3090`, `:4142`, `:6954`). A stop anywhere skips
  all of them.

The rule is not "drop what is positioned after the stop". It is **drop what would have been
emitted after the stop**. For a completion-point message, emission happens at the completion
point.

**Lexer and directives.** Tokenizer errors are raised while the compiler pulls tokens, so they
interleave with compiler messages. Malformed constants and invalid characters are stops
(`TTokenizer.AddCompilerStopFmtTokenBuffer`, `dwsTokenizer.pas:1305`, `:1520-1615`).
`{$FATAL 'msg'}` is `AddCompilerStop(switchPos, …, TCompilerErrorMessage)` in
`ReadInstrSwitch` (`dwsCompiler.pas:12767`). `{$ERROR}`, `{$WARNING}` and `{$HINT}` are ordinary
messages (`:12764-12766`). A directive after an earlier stop is never read.

## 2. go-dws today

go-dws runs lexer, parser and analyzer as separate passes. The lexer also runs ahead of the
parser. The parser marks what a stop cut short, the analyzer genuinely halts at its own stops,
and the frontend makes one position cut per source file, at the earliest stop of either phase,
before ordering the result.

### 2.1 Parser `stopped()`

- `ParserError.Stop` (`internal/parser/error.go`) marks a stop. `recordStop`, `addStructuredStop`
  and the `addExpectedStop*` helpers (`expected.go`) set it.
- `stopped()` (`parser.go:274`) scans the error list for a stop that is not `Provisional`
  (§2.2). It derives the flag from the list rather than storing it, so restoring a speculative
  parse also undoes the stop.
- `recordError` (`parser.go:254`) drops every error once `stopped()` is true. It also drops
  `{$FATAL}` truncation artifacts at the synthetic end of input (`lexer.StoppedByFatal`).
- `p.stopped()` is called at 16 sites in 9 files (`classes.go`, `records.go`, `statements.go`,
  `parser.go`, `control_flow.go`, `declarations.go`, `expected.go`, `expressions_calls.go`,
  `helpers.go`). These sites bail out of loops, so the parser does not keep building nodes
  after a stop.
- A block cut short by a missing `END` is kept with `BlockStatement.Truncated`
  (`pkg/ast/ast.go`); the analyzer then skips the block's completion hints
  (`isTruncatedBlock`, `analyze_statements.go:1513`; `unused_warnings.go`).
- A stopped `try` retains its reached body and handlers. Handler type checks unwrap aliases
  and accept class types, as upstream `ReadExcept` does; a non-class type emits the ordinary
  `Class reference expected` error before the parser stop (`try_except1`). A stop in the
  protected body prevents the parser from reading handlers.
- A class header retains reached ancestry names and marks `ClassDecl.AncestryTruncated`
  when its list is interrupted. The analyzer validates reached interface names before
  returning, without parsing members or checking interface implementation (`class_error4`).
  A complete header is also validated before a later body stop.

### 2.2 Truncated calls: one carrier

Every call form keeps its node when a stop cuts its argument list short: `CallExpression`,
`NewExpression`, `MethodCallExpression` and `InheritedExpression` carry `Truncated bool`.
[`finishArgument`](../../internal/parser/parser.go) decides separately whether to
retain the current argument and whether to read another one. Both argument
readers keep completed arguments and a final interrupted call, including an
incomplete `DebugBreak` or a call in the last operand. An unclosed group can
return that child without constructing a successful grouping node. No sibling
after a stop enters the list. A record-literal-or-call list becomes a truncated
`CallExpression` (`buildTruncatedCallFromFields`, `expressions_calls.go`).

For a unit-qualified callee, [`bindTruncatedUnitCall`](../../internal/semantic/unit_receiver.go)
looks up the member before any arguments. An implicit unit uses its own exports.
A source unit uses its public declarations, including class names used for casts.
An unknown member stops there and suppresses later arguments and directives.
The analyzer's `analyzeTruncatedCall` then visits the retained arguments of
calls that reached the list. It skips arity, overload, argument-type and
end-of-program checks. `containsParserRecovery`
(`recovery_diagnostics.go:10`) treats a truncated call like an `InvalidExpression`.
`DebugBreakExpression.Incomplete` retains the intrinsic's casing hint.
[`stopAnalysis`](../../internal/semantic/compile_stop.go) unwinds the statement
after that hint, leaving the missing closer to the parser. This prevents a
parent operator from checking an operand that never returned a value.
Array elements and address expressions retain a stopped child too.
After a completed argument, both argument readers require `)` even
before an enclosing `end`. They leave the enclosing token unread.

**Statement-boundary calls.** An opening parenthesis followed by `;`, `end`
or EOF may start a reintroduced property read. This includes implicit and
inherited names in methods. [`callBoundary`](../../internal/parser/expressions_calls.go)
records a provisional `Expression expected` and leaves the boundary unread.
An interrupted named call carries [`CallInterruption`](../../pkg/ast/statements.go)
with the first token, fatal directive status and any unclosed grouping.
Explicit method calls retain `StopDeferred` for the semantic decision.
A later `)` may close an ordinary call. Implicit and inherited calls with
arguments retain the first token as well, since a reintroduced scalar
property checks only for an immediate `)`. The parser tracks surrounding
parentheses separately from the property's own opener.
A fatal directive owns its stop. An enclosing argument list confirms its
parser stop through `finishArgument`.

Parse-only callers see the syntax fallback. Checked compilation restores
directives after provisional calls and indices up to the next definite
stop. The analyzer resolves the member first. An ordinary call stops at the
missing expression. A [reintroduced property](../../internal/semantic/property_interruption.go)
reports the missing closer and leaves the token for the enclosing reader.
A declaration requires a semicolon. An enclosing call or bracket requires
its own closer and can stop with the same rendered message as the preceding
recoverable error. `PreserveDuplicate` retains that independent check.
The usual stop cut removes later diagnostics, including restored directives.
Follow-up parser errors at the same deferred boundary keep their order
after the property diagnostic and before completion hints.

**Assignment values.** [The parser](../../internal/parser/statements.go)
keeps the first token after the operator on `AssignmentStatement`. This
preserves the opening parenthesis of a group and the first operand of a
binary expression. At `;`, `end` or EOF it defers the expression stop. The
frontend keeps any second stop for checked compilation only. An ordinary
write reaches the missing value and raises the expression stop. A
[read-only write](../../internal/semantic/recovery_diagnostics.go) returns
after the operator. Its display position is the property, and its emission
cursor is the operator. This distinction orders directive messages on
either side of `:=`. The enclosing statement list can consume its own
delimiter or stop at the untouched token. Synthetic property writers
have no value token. Nested `repeat`, `try`, `except` and `finally` lists
install their own legal terminators while analyzing the list.

### 2.3 Analyzer stops

- `addCompilerStop` (`internal/semantic/compile_stop.go`) records the diagnostic with `Stop`
  and raises the `compileStopSignal` sentinel panic. `analyzeUntilStop` recovers it at the
  units of work the analyzer runs in source order (top-level statements of a program or unit
  section, deferred routine and method bodies, signature registration), restoring the analysis
  context the unwinding skipped. `recoverCompileStop` ends an entry point. Deferred bodies
  declared before the stop still run (`insertionPrecedesStop`), because upstream compiled them
  first.
- Unit signature registration uses the same local stop recovery as program signatures.
  A later signature stop skips the interrupted and later declarations while still analyzing
  already registered bodies before that stop.
- Unused-symbol completion cleanup emits hints only on normal completion. Semantic-stop
  unwinding rethrows before hint emission across routines, methods, lambdas and blocks;
  earlier deferred bodies that complete normally still retain their hints.
- About 45 sites raise a stop, among them the unknown name in an expression (`ReadName`),
  `"(" expected`, `Not a method`, `Class reference expected`, member-not-found
  (`NewAccessibleMemberError`, `CPE_UnknownMemberForType`), cast targets and the deferred
  boundary call above (all through `addCompilerStop` / `addPunctuationStop` /
  `raiseCompileStop`).
- `SemanticError.Cursor` is the scanner position upstream had reached when it raised a stop,
  where that lies past the displayed position. Only `stopArrayLiteral`
  (`analyze_literals.go:292`) sets it: `AddElementExpr` displays its stop at the start of the
  element it has already read, so the element's own diagnostics come first although they are
  displayed after it (`array_of_proc2`).
- `compileStopped()` is true after a raised stop or when `skipEndOfProgramChecks` is set. It
  guards `reportPrivateMemberHints`, `reportUnimplementedForwards`,
  `validateForwardDeclarations` and `validateForwardMethods`. An ordinary
  error can coexist with all four checks. There is no count of permitted
  errors to reconcile with the analyzer's legacy diagnostic strings.
  `skipEndOfProgramChecks` is set by `SetCompileStopped` (`:719`, from the frontend when the
  parser stopped, for the program and every unit) and by `analyzeTruncatedCall`.
- `Program.End()` carries the final token's hint directive. The dictionary
  walk uses that setting even for an earlier declaration in an imported
  file. A private hint has its own semantic kind so a directive cannot
  sort behind it based on the declaration position. `mergeUnitDiagnostics`
  puts unit hints after main hints and before missing bodies. It emits
  deferred unit method and routine errors only after the main file reaches
  completion. The unit retains unresolved routine symbols before clearing
  the exported forward flags. A recoverable implementation error still
  permits analysis of the importer. A unit stop ends that work.
- `frontend.semanticDiagnostics` (`result.go:843`) collects every semantic diagnostic; it no
  longer stops at the first stop. Deferred bodies positioned after a stop never run
  (`insertionPrecedesStop`), so whatever else the analyzer emitted out of source order is left
  to the frontend's cut.

### 2.4 Frontend (`internal/frontend/result.go`)

At EOF the diagnostic displays the last real token. `ParserError.Cursor`
and `SemanticError.Cursor` record the scanner position separately when
needed. Use the cursor for stop cuts and directive order, keeping the
display position for rendering. This preserves a directive read after
the final token without admitting one after an earlier semantic stop.

`compileParsedResult` (`:303`) runs analysis, then for the main file:

1. `dropProvisional` removes the provisional parser stops of §2.2.
2. `dropDiagnosticsAfterStop` (`:377`) is the one position cut. It finds the earliest stop of
   either phase, by its cut position (`Cursor` when set, §2.3, else its display position), and
   drops every diagnostic of every phase positioned after it, directive diagnostics included.
   That covers semantic diagnostics the analyzer emitted *before* reaching the stop: go-dws
   checks a helper's visibility sections before analyzing its inline method bodies, so a
   redundant-specifier hint after a stop in such a body is emitted first, but upstream never
   reads it. At a tie the analyzer's stop wins and also cuts the parser diagnostics at its
   position, because the analyzer only reaches a parser stop's token through a carrier the
   parser left it to decide (an interrupted typed constant initializer, `const C: R = ;`, is a
   record constant's `"(" expected` upstream, not the parser's `Expression expected`).
3. `restoreStatementWarningOrder` (`diagnostic_boundary.go:10`) moves the semantic prefix ahead
   of the parser boundary for statement-boundary warnings.
4. `sortDiagnostics` (`:464`), a stable sort with roughly ten rules: directive vs. advisory,
   errors vs. hints, the deferred forward bucket, after-children stops, arity and static-class
   priority, parser order, phase, and specificity. `restoreDeclarationDiagnosticOrder`
   (`declaration_diagnostics.go:12`) runs between the two sorts.
   After each sort, `restoreParserStopDiagnosticOrder` moves a typed parser stop after
   ordinary semantic errors at the same displayed position in its own source. Private
   source identity distinguishes main-file and unit coordinates, including unnamed sources;
   the move preserves the relative order of all other diagnostics.
5. A merge with unit diagnostics, then `sortDiagnostics`, `filterDiagnostics` (`:894`) and
   `sortDiagnostics` again. `filterDiagnostics` is a set of **text filters**: `Name expected`
   dedup within 8 columns; `Expression expected before COLON`; the `must have either a type
   annotation` / `variable declaration requires a type` filter; `already declared` after
   `Dot "." expected`; unknown-type relocation onto `";" expected`; visible/accessible member
   dedup; `expected 'end' to close unit
   declaration` after a fatal.

### 2.5 Lexer cutoff and units

[`splitLexerDiagnostics`](../../internal/frontend/result.go) exposes directives
through the first parser stop to parse-only clients. It retains directives
between a provisional stop and the first definite stop for checked compilation.
Analyzer stops cut that combined stream in `dropDiagnosticsAfterStop`.

A unit that fails to parse fails to load (`internal/units/registry.go`), so a loaded unit's
stops come from its analyzer. `analyzeUnits` (`internal/frontend/units.go`) passes the unit's
directive diagnostics and its semantic diagnostics through `dropDiagnosticsAfterStop` together,
so the same cut applies per unit. A fatal unit directive still aborts before the unit is
analyzed.

`{$FATAL}` is not a frontend stop. `lexerDiagnostics` never sets `Stop`. The lexer ends
tokenization instead (`StoppedByFatal`), and the parser suppresses the truncation noise
(§2.1). Semantic diagnostics positioned after a `{$FATAL}` are not cut by position.

## 3. Target model

1. **One parser carrier.** Every call form keeps its node when the argument list is cut short:
   `CallExpression`, `NewExpression`, `MethodCallExpression`, `inherited`, and statement-boundary
   calls. One marker (for example `Truncated`) replaces `nil`, `Incomplete` and `DeferredCall`.
   The analyzer analyzes the **completed** children only: arguments whose parse finished before
   the stop. It never runs arity, overload, or property-vs-call checks on a truncated list.
   Property recovery reads the same marker. A deferred stop becomes an ordinary stop that the
   analyzer can withdraw by recording the property read.
2. **Real analyzer stops.** A stop is a typed event, a sentinel `panic` that `safeAnalyze`
   (`internal/frontend/result.go:401`) recovers. It halts analysis at the point it is raised,
   just as `ECompileError` unwinds. `compileStopped` and the `semanticDiagnostics` `break` go
   away. Every upstream `AddCompilerStop` site that go-dws mirrors raises it. That includes the
   unknown name in an expression, `"(" expected`, and `CPE_UnknownMemberForType` where upstream
   uses a stop. Because the halt skips them, the end-of-program checks need no guard.
3. **One cut.** The frontend takes the earliest stop of **any** origin (lexer `{$FATAL}` and
   malformed constants, parser, analyzer) and drops everything emitted after it, once, for the
   main file and for each unit. A completion-point message, such as unused locals, unused
   private members or unimplemented forwards, survives only if its *completion point* precedes
   the stop, not its display position. This is the `block_unfinished2` rule. The analyzer
   therefore has to carry the completion position alongside such a hint.
4. **Ordering only.** Whatever remains of `sortDiagnostics` only interleaves the parser and
   analyzer streams into single-pass order. `refineTypePunctuationDiagnostics`,
   `refineDeferredPropertyCallDiagnostics`, `dropDiagnosticsAfterStop` and the stop-related text
   filters in `filterDiagnostics` are deleted. `splitLexerDiagnostics` folds into the one cut.

**Status.** Steps 1 and 2 are in place for the call forms and the sites listed in §2.2–§2.3;
`refineTypePunctuationDiagnostics` and `refineDeferredPropertyCallDiagnostics` are deleted.
The `semanticDiagnostics` `break` and the class-body text filter are deleted; the main file's
cut now covers every phase. The measured fixture-backed §2.1 checklist is complete.
The broader target still differs in these respects; these are not additional fixture-backed
closure tasks:

- The statement-boundary call keeps a provisional parser error as the parse-only fallback,
  and `finishArgument` for nested lists.
- `{$FATAL}` and malformed constants are not stops in the cut, and the cut is by display
  position except for stops that carry a `Cursor`; the completion-point rule (step 3) covers
  blocks cut by a missing `END` and unused-symbol cleanup interrupted by a semantic stop.
- `dropDiagnosticsAfterStop` and `splitLexerDiagnostics` remain as two halves of the cut;
  the remaining text filters in `filterDiagnostics` remain.

## 4. Invariants

These come from an earlier plan text (`git show febda4cd:PLAN.md`, section 2.4). Any change here must
preserve them.

- **§1.3 enum lookup.** Snapshotting constant bindings must preserve source declaration order
  and the insertion points of routine-body diagnostics. Its symbol-table changes keep the
  compile-stop and forward-check behaviour described here.
- **§1.3 cast recovery.**
  - Restore speculative parser errors *and stops* before falling back to expression parsing. A
    stop is part of the error list (§2.1), so restoring the list restores the stop.
  - Keep semantic recovery types.
  - Keep true compiler stops ahead of later assignment and end-of-program diagnostics.
- **§1.3 record metatype.**
  - Record annotations and constants stay instance types.
  - Supplying-expression diagnostics survive through static and helper receivers.
  - Classifying type values follows the same recovery and stop rules.
- **§1.3 anonymous signatures.**
  - Nested callable types resolve from their AST nodes, keeping each node's modifiers and
    `of object` ownership.
  - Assignment recovery and implicit-call intent stay intact, without invoking a returned
    callable.
- **Unit diagnostics.** Positions only compare within one source, so the cut applies per file.

## 5. Fixture anchors

| Fixture | Role | Today |
|---|---|---|
| `FailureScripts/missing_parenthesis1` | Target (carrier, §3.1) | Passes |
| `HelpersFail/strict` | Target (analyzer stop, §3.2) | Passes |
| `FailureScripts/block_unfinished2` | Target (completion point, §3.3) | Passes |
| `FailureScripts/array_index_bracket_missing1` | Must keep passing | Passes: the truncated `[…]` is never analyzed |
| `FailureScripts/constructor_invalid_param` | Must keep passing | Passes: no arity check on the truncated `new TMyClass(1 1` |
| `FailureScripts/param_partial3` | Must keep passing | Passes: the unknown name is an analyzer stop, so the cut drops the unfinished class body |
| `FailureScripts/array_of_proc2` | Must keep passing | Passes: the array-element stop cuts at its `Cursor` (§2.3) |
| `FailureScripts/try_except1` | Reached handler type check before missing `END` | Passes |
| `FailureScripts/class_error4` | Reached interface check before missing `)` | Passes |
| `FailureScripts/static_methods` | Static method without Self | Passes. The field error recovers, then the implicit property stops compilation before `{$FATAL}` |

Run `--classify` after each step, and move the newly isolated first-diagnostic gaps into
Phase 1 or Phase 4.
