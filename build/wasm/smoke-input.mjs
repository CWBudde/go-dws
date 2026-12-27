// Usage: node --unhandled-rejections=strict build/wasm/smoke-input.mjs <dwscript.wasm> <wasm_exec.js>
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { setImmediate } from 'node:timers/promises';
import { pathToFileURL } from 'node:url';
import { runInNewContext } from 'node:vm';

const [, , wasmPath, wasmExecPath] = process.argv;
if (!wasmPath || !wasmExecPath) {
    console.error('usage: node smoke-input.mjs <dwscript.wasm> <wasm_exec.js>');
    process.exit(2);
}

await import(pathToFileURL(wasmExecPath).href);
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(await readFile(wasmPath), go.importObject);
go.run(instance); // parks on a channel after registering DWScript

const dws = new globalThis.DWScript();
const outputs = [];
const errors = [];
assert.equal(await dws.init({
    onOutput: (text) => outputs.push(text),
    onError: (error) => errors.push(error),
}), null);

function checkSuccess(result, expected) {
    assert.equal(result.success, true, result.error?.message ?? result.message);
    assert.equal(result.output, expected);
    assert.deepEqual(errors, []);
}

const source = "PrintLn('before'); PrintLn(ReadLine()); PrintLn('after');";
function checkFailure(result, output, ...patterns) {
    assert.equal(result.success, false);
    assert.equal(result.output, output);
    assert.deepEqual(outputs.splice(0), output ? [output] : []);
    assert.ok(result.error instanceof Error);
    assert.equal(result.error.type, 'RuntimeError');
    assert.equal(errors.length, 1);
    assert.equal(errors.pop(), result.error);
    assert.match(result.error.message, /input/i);
    for (const pattern of patterns) assert.match(result.error.message, pattern);
}

// Scripts without reads need no input handler. Even a reader can compile before registration.
checkSuccess(dws.eval('PrintLn(42);'), '42\n');
assert.deepEqual(outputs.splice(0), ['42\n']);
const program = dws.compile(source);
assert.equal(program.success, true, program.message);
checkFailure(dws.run(program), 'before\n', /no .*callback|not (registered|configured)|missing/i);

const other = new globalThis.DWScript();
assert.equal(other.on('input', () => 'other'), null);
for (const register of [
    (fn) => dws.init({ onInput: fn }),
    (fn) => dws.on('input', fn),
]) {
    const prompts = [];
    const lines = ['  café ☕  ', '', 'third'];
    assert.equal(await register((...args) => {
        prompts.push(args);
        return lines.shift();
    }), null);
    checkSuccess(dws.eval('PrintLn(ReadLine()); PrintLn(ReadLine());'), '  café ☕  \n\n');
    checkSuccess(other.eval('PrintLn(ReadLine());'), 'other\n');

    // Invalid registrations must leave the previous callback in place.
    await assert.rejects(dws.init({ onInput: () => 'unused', fs: {} }), { type: 'ArgumentError' });
    assert.equal(dws.on('input', null).type, 'ArgumentError');
    checkSuccess(dws.run(program), 'before\nthird\nafter\n');
    assert.deepEqual(prompts, [[''], [''], ['']]);
    assert.deepEqual(outputs.splice(0), ['  café ☕  \n\n', 'before\nthird\nafter\n']);

    for (const value of [undefined, null, false, 42, 1n, Symbol(), {}, new String('boxed')]) {
        assert.equal(await register(() => value), null);
        checkFailure(dws.run(program), 'before\n', /string/i);
    }
    assert.equal(await register(() => { throw new Error('host read failed'); }), null);
    checkFailure(dws.eval(source), 'before\n', /host read failed/);
    const caught = dws.eval("try PrintLn(ReadLine()); except on E: EHost do PrintLn('caught'); end;");
    checkSuccess(caught, 'caught\n');
    assert.deepEqual(outputs.splice(0), ['caught\n']);
    assert.equal(await register(() => { throw null; }), null);
    checkFailure(dws.run(program), 'before\n');

    for (const callback of [
        async () => 'late',
        () => {
            // Forwarding this value into a child Promise would read its new then getter.
            const value = {};
            const promise = Promise.resolve(value);
            Object.defineProperty(value, 'then', {
                get() { throw new Error('re-read unexpected then'); },
            });
            return promise;
        },
        () => Promise.reject(new Error('rejected input')),
        async () => {
            await setImmediate();
            throw new Error('delayed rejection');
        },
        () => runInNewContext("Promise.reject(new Error('other realm'))"),
        () => new Promise(() => {}),
    ]) {
        assert.equal(await register(callback), null);
        checkFailure(dws.run(program), 'before\n', /synchronous/i, /promise/i);
        // Give Node a turn to report any unhandled rejection before exiting.
        await setImmediate();
    }
}

// The first failed read must stop evaluation and preserve the input diagnostic.
for (const expression of [
    "PrintLn('Hello, ' + ReadLine());",
    'PrintLn(ReadLine() + ReadLine());',
    'PrintLn(ReadLine(), ReadLine());',
]) {
    let calls = 0;
    assert.equal(dws.on('input', () => {
        calls++;
        return Promise.reject(new Error('rejected input'));
    }), null);
    const result = dws.eval(expression);
    await setImmediate();
    assert.equal(calls, 1, expression);
    checkFailure(result, '', /synchronous/i, /promise/i);
}

// A host can re-enter the same instance while the outer script is between prints.
let nested;
assert.equal(dws.on('input', () => {
    nested = dws.eval("PrintLn('inner');");
    return 'outer';
}), null);
checkSuccess(dws.run(program), 'before\nouter\nafter\n');
checkSuccess(nested, 'inner\n');
assert.deepEqual(outputs, ['inner\n', 'before\nouter\nafter\n']);
assert.equal(dws.release(program), null);
assert.equal(other.dispose(), null);
assert.equal(dws.dispose(), null);

console.log('all input callback smoke checks passed');
process.exit(0);
