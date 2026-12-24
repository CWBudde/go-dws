# Test Status Tracking

> **Generated file — do not edit by hand.**
> Regenerate with `just fixture-update` (`FIXTURE_UPDATE_BASELINE=1 go test ./internal/interp -run TestDWScriptFixtures`).

**Generated**: 2026-12-24

## Overall

| Metric | Value |
|---|---|
| Categories | 61 |
| Fixtures (total) | 2041 |
| Passed | 1793 |
| Failed | 221 |
| Skipped (no applicable expectation) | 27 |
| **Scored pass rate** | **89.0%** (1793/2014) |

## Per-category

Pass% is over *scored* fixtures: a sibling `.txt`, or an empty expectation for output suites.
See [README.md](README.md#a-missing-txt-means-must-print-nothing-upstream) for exclusions.

| Category | Total | Pass | Fail | Skip | Pass% |
|---|---:|---:|---:|---:|---:|
| Algorithms | 53 | 53 | 0 | 0 | 100% |
| ArrayPass | 115 | 115 | 0 | 0 | 100% |
| AssociativeFail | 4 | 4 | 0 | 0 | 100% |
| AssociativePass | 27 | 27 | 0 | 0 | 100% |
| AttributesFail | 2 | 2 | 0 | 0 | 100% |
| AutoFormat | 10 | 0 | 0 | 10 | N/A |
| BigInteger | 16 | 0 | 16 | 0 | 0% |
| BuildScripts | 51 | 49 | 0 | 2 | 100% |
| COMConnector | 19 | 0 | 19 | 0 | 0% |
| COMConnectorFailure | 8 | 0 | 8 | 0 | 0% |
| ClassesLib | 12 | 0 | 12 | 0 | 0% |
| CryptoLib | 17 | 0 | 17 | 0 | 0% |
| DOMParser | 23 | 0 | 23 | 0 | 0% |
| DataBaseLib | 36 | 0 | 36 | 0 | 0% |
| DelegateLib | 14 | 0 | 13 | 1 | 0% |
| EncodingLib | 12 | 12 | 0 | 0 | 100% |
| External | 1 | 0 | 0 | 1 | N/A |
| FailureScripts | 542 | 529 | 0 | 13 | 100% |
| FunctionsByteBuffer | 19 | 19 | 0 | 0 | 100% |
| FunctionsDebug | 3 | 3 | 0 | 0 | 100% |
| FunctionsFile | 15 | 0 | 15 | 0 | 0% |
| FunctionsGlobalVars | 16 | 16 | 0 | 0 | 100% |
| FunctionsMath | 40 | 40 | 0 | 0 | 100% |
| FunctionsMath3D | 2 | 0 | 2 | 0 | 0% |
| FunctionsMathComplex | 6 | 0 | 6 | 0 | 0% |
| FunctionsRTTI | 6 | 0 | 6 | 0 | 0% |
| FunctionsString | 58 | 58 | 0 | 0 | 100% |
| FunctionsTime | 30 | 30 | 0 | 0 | 100% |
| FunctionsVariant | 10 | 10 | 0 | 0 | 100% |
| GenericsFail | 8 | 8 | 0 | 0 | 100% |
| GenericsPass | 23 | 23 | 0 | 0 | 100% |
| GraphicsLib | 4 | 0 | 4 | 0 | 0% |
| HelpersFail | 18 | 18 | 0 | 0 | 100% |
| HelpersPass | 27 | 27 | 0 | 0 | 100% |
| IniFileLib | 2 | 0 | 2 | 0 | 0% |
| InnerClassesFail | 1 | 1 | 0 | 0 | 100% |
| InnerClassesPass | 2 | 2 | 0 | 0 | 100% |
| InterfacesFail | 19 | 19 | 0 | 0 | 100% |
| InterfacesPass | 33 | 33 | 0 | 0 | 100% |
| JSFilterScripts | 2 | 2 | 0 | 0 | 100% |
| JSFilterScriptsFail | 1 | 1 | 0 | 0 | 100% |
| JSONConnectorFail | 9 | 9 | 0 | 0 | 100% |
| JSONConnectorPass | 82 | 82 | 0 | 0 | 100% |
| LambdaFail | 6 | 6 | 0 | 0 | 100% |
| LambdaPass | 6 | 6 | 0 | 0 | 100% |
| Linq | 7 | 0 | 7 | 0 | 0% |
| LinqJSON | 6 | 0 | 6 | 0 | 0% |
| Memory | 13 | 13 | 0 | 0 | 100% |
| OperatorOverloadFail | 6 | 6 | 0 | 0 | 100% |
| OperatorOverloadPass | 8 | 8 | 0 | 0 | 100% |
| OverloadsFail | 14 | 14 | 0 | 0 | 100% |
| OverloadsPass | 39 | 39 | 0 | 0 | 100% |
| PropertyExpressionsFail | 10 | 10 | 0 | 0 | 100% |
| PropertyExpressionsPass | 19 | 19 | 0 | 0 | 100% |
| SetOfFail | 14 | 14 | 0 | 0 | 100% |
| SetOfPass | 25 | 25 | 0 | 0 | 100% |
| SimpleScripts | 443 | 441 | 2 | 0 | 99.5% |
| SystemInfoLib | 3 | 0 | 3 | 0 | 0% |
| TabularLib | 16 | 0 | 16 | 0 | 0% |
| TimeSeriesLib | 5 | 0 | 5 | 0 | 0% |
| WebLib | 3 | 0 | 3 | 0 | 0% |
