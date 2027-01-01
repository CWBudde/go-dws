# Standalone JavaScript

`dwscript compile --target js` produces a standalone program for Node.js.
The [production comparison](../decisions/compiler-backends.md#javascript-fixture-scores)
uses DWScript expectations. The [template compiler](templates.md) has its own
browser host and release settings.

## Upstream compiler profiles

The `js` fixture target follows [UJSCodeGenTests](../../testdata/fixtures/UJSCodeGenTests.pas).
Each row starts with assertions, a symbol dictionary, lexical contexts,
closures, and restricted `var` arguments. These options also apply to imported
units. The driver receives its basename as `%MAINFILE%`. Includes search
SimpleScripts then BuildScripts, and units come from BuildScripts `.pas` files.

| Profile | Optimize | Inline builtins | Other generator settings |
| --- | --- | --- | --- |
| `CompilationNormal` | yes | yes | Compile only |
| `CompilationWithMapAndSymbols` | yes | no | Compile only |
| `ExecutionNonOptimized` | no | no | Default report, upstream verbose |
| `ExecutionNonOptimizedWithInlineMagics` | no | yes | |
| `ExecutionOptimized` | yes | no | |
| `ExecutionOptimizedWithInlineMagics` | yes | yes | |
| `ExecutionOptimizedAndSmartLinked` | yes | yes | Smart linking and devirtualization |
| `ExecutionOptimizedAndObfuscated` | yes | yes | Obfuscation |
| `ExecutionOptimizedObfuscatedSmartLinked` | yes | yes | Obfuscation, smart linking and size reduction |

All rows define `CONDITION` and `JS_CODEGEN`. Only execution with inlining
adds `INLINE_MAGICS`. Compilation uses pedantic hints in every folder.
Execution switches to strict hints for Algorithms and the four Functions
folders. DWScript's verbose setting describes generated text and has no
effect on the expected console output.
