// Usage: node build/wasm/smoke-errors.mjs <dwscript.wasm> <wasm_exec.js>
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';

const [, , wasmPath, wasmExecPath] = process.argv;
if (!wasmPath || !wasmExecPath) {
    console.error('usage: node smoke-errors.mjs <dwscript.wasm> <wasm_exec.js>');
    process.exit(2);
}

await import(pathToFileURL(wasmExecPath).href);
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(await readFile(wasmPath), go.importObject);
go.run(instance); // parks on a channel after registering DWScript

function checkError(error, type) {
    assert.ok(error instanceof Error);
    assert.equal(error.type, type);
    assert.ok(error.message.length > 0);
}

function checkResult(result, success, output) {
    assert.equal(result.success, success);
    assert.equal(result.output, output);
    assert.ok(Number.isFinite(result.executionTime) && result.executionTime >= 0);
    assert.equal('error' in result, !success);
}

// Fail construction of the JS instance object before any methods are bound.
const originalObject = globalThis.Object;
let failed;
try {
    globalThis.Object = new Proxy(originalObject, {
        construct() { throw new Error('test construction failure'); },
    });
    failed = new globalThis.DWScript();
} finally {
    globalThis.Object = originalObject;
}
checkError(failed, 'InitializationError');

const dws = new globalThis.DWScript();
assert.equal(typeof dws.version().version, 'string');
assert.equal(await dws.init(), null);
assert.equal(await dws.init(undefined), null);
assert.equal(await dws.init({ fs: null }), null);

const errors = [];
const outputs = [];
assert.equal(await dws.init({
    onError: (error) => errors.push(error),
    onOutput: (text) => outputs.push(text),
}), null);
checkResult(dws.eval('PrintLn(42);'), true, '42\n');
assert.deepEqual(outputs.splice(0), ['42\n']);
assert.deepEqual(errors, []);

function checkReported(error, type) {
    checkError(error, type);
    assert.equal(errors.length, 1, 'expected exactly one script error event');
    assert.equal(errors.pop(), error, 'the listener must receive the returned Error object');
}

function checkCompilation(source, message, line, column) {
    function checkDiagnostic(error) {
        checkReported(error, 'CompileError');
        assert.equal(error.source, source);
        assert.equal(error.message, message);
        assert.equal(error.line, line);
        assert.equal(error.column, column);
    }
    checkDiagnostic(dws.compile(source));
    const evaluated = dws.eval(source);
    checkResult(evaluated, false, '');
    checkDiagnostic(evaluated.error);
    assert.equal(evaluated.error.executionTime, evaluated.executionTime);
    assert.deepEqual(outputs, []);
}

const source = "PrintLn('partial');\n raise Exception.Create('boom');";
const program = dws.compile(source);
assert.equal(program.success, true);

function checkExecution(result) {
    checkResult(result, false, 'partial\n');
    assert.deepEqual(outputs.splice(0), ['partial\n']);
    checkReported(result.error, 'RuntimeError');
    assert.equal(result.error.message, 'runtime error: ERROR: User defined exception: boom [line: 2, column: 32]');
    assert.equal(result.error.executionTime, result.executionTime);
    assert.equal(result.error.line, undefined);
    assert.equal(result.error.column, undefined);
}

function checkScriptErrors() {
    checkCompilation(
        'PrintLn(42);\n  var x := ;',
        'parsing error: error at 2:12: Expression expected [E_INVALID_EXPRESSION]',
        2, 12,
    );
    // Retain every diagnostic in the message, but locate the first error.
    checkCompilation(
        "{$HINT 'first'}\n  Foo;",
        'type checking errors (2):\n  - hint at 1:3: first\n  - error at 2:3: Unknown name "Foo" [generic]\n',
        2, 3,
    );
    checkExecution(dws.run(program));
    const evaluated = dws.eval(source);
    checkExecution(evaluated);
    assert.equal(evaluated.error.source, source);
}

checkScriptErrors();
// Replacing the listener with one that throws must preserve the script error.
assert.equal(dws.on('error', (error) => {
    errors.push(error);
    throw new Error('listener failure');
}), null);
checkScriptErrors();

const revoked = Proxy.revocable({}, {});
revoked.revoke();
for (const options of [
    revoked.proxy,
    null, 42, 1n, [], 'bad', { onOutput: null }, { onInput: false }, { onError: 'bad' }, { fs: {} },
    { get onOutput() { throw null; } },
    { onOutput: () => {}, onError: () => {}, fs: {} },
    { get fs() { throw new Error('unreadable'); } },
]) {
    await assert.rejects(dws.init(options), (error) => {
        checkError(error, 'ArgumentError');
        return true;
    });
}

// Rejected options must leave both listeners in place.
checkExecution(dws.run(program));

for (const method of ['compile', 'eval']) {
    checkError(dws[method](), 'ArgumentError');
    for (const invalid of [undefined, null, 42, 1n, false, {}, []]) {
        checkError(dws[method](invalid), 'ArgumentError');
    }
}
checkError(dws.on(), 'ArgumentError');
checkError(dws.on('error', false), 'ArgumentError');
checkError(dws.on('unknown', () => {}), 'ArgumentError');
checkError(dws.setFileSystem(), 'ArgumentError');
checkError(dws.setFileSystem({}), 'ArgumentError');
assert.equal(dws.setFileSystem(null), null);
assert.equal(dws.setFileSystem(undefined), null);
assert.equal(dws.release(program), null);
for (const method of ['run', 'release']) {
    checkError(dws[method](null), 'ArgumentError');
    checkError(dws[method](program), 'ProgramError');
}
assert.deepEqual(outputs, []);
assert.deepEqual(errors, [], 'invalid calls must not fire script error events');

// A host exception during output is a direct error. The instance survives.
assert.equal(dws.on('output', () => { throw null; }), null);
checkError(dws.eval('PrintLn(1);'), 'InternalError');
// Both listeners throw. The original script error and output still win.
const collision = dws.eval(source);
checkResult(collision, false, 'partial\n');
checkReported(collision.error, 'RuntimeError');
assert.equal(dws.on('output', (text) => outputs.push(text)), null);
checkResult(dws.eval('PrintLn(2);'), true, '2\n');
assert.deepEqual(outputs, ['2\n']);
assert.equal(dws.dispose(), null);

console.log('all error contract smoke checks passed');
process.exit(0);
