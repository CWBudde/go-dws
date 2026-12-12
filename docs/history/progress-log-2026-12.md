# Progress log — December 2026

## 2026-12-12 — Deterministic unit order (PLAN 5.2a)

BuildScripts passed 7–9 drivers across twelve harness runs. The registry seeded its
topological queue and built its dependent lists by iterating maps. Initialization
and finalization could therefore choose different orders for the same program.

The registry now preserves registration order across cache loads and execution
clones. Dependencies still initialize first. Units that become ready together
enter the queue in reverse registration order. Recomputing the order for the same
graph now gives the same sequence, so finalization reliably reverses initialization.

The engine regression test runs each compiled driver three times. It reproduced
the failures of `init_order1` through `init_order5` before the fix and also covers
the existing `init_order6` dependency chain. Registry tests cover independent units,
a diamond, re-registration and clone isolation.

Twelve CLI runs and twelve Go harness runs agreed on the same 12 passes and 37
failures in BuildScripts (two skipped). The full in-scope comparison agreed on
1,438 passes and 357 failures. The five ordering drivers were the only changed
results relative to the old floor. `just fixture-update` raised BuildScripts from
7 to 12 with all other category floors unchanged.

## 2026-12-12 — FOR header diagnostics (PLAN 1.8)

The frontend regression test reproduced three empty-loop hints in place of
compiler stops and a step error anchored at the start of the loop. The analyzer
now checks the control variable before reading either bound. It tracks routine
boundaries so nested blocks can use a local counter even when it shadows a global.
The step type error remains recoverable, preserving the later missing expression.

After #472 merged, both runners agreed on 1,450 passes before this change and
1,454 afterward. Only `FailureScripts/for_var_usage3`, `for_var_usage4`, `for_loopvar1`
and `for_step` changed. The FailureScripts floor rose from 337 to 341.

## 2026-12-12 — Missing trailing call arguments (PLAN 4.2)

The parser accepted a trailing comma in both ordinary argument lists and calls
whose first identifier could introduce a record field. Both paths now require
an expression after the comma. The compiler stops at the closing parenthesis
and retains completed arguments on the truncated call. Record literals still
accept trailing separators.

The CLI and Go harness agreed on 1,457 in-scope passes and 338 failures. Only
`FailureScripts/special_funcs4`, `FailureScripts/default_params4` and
`OverloadsFail/overload_param_missing` changed. The first fixture preserves the
earlier string diagnostic and suppresses the later directive error. The fixture
floors rose from 341 to 343 for FailureScripts and from 3 to 4 for OverloadsFail.
