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
