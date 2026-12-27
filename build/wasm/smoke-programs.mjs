// Node smoke test for program ownership in pkg/wasm/api.go.
// Usage: node build/wasm/smoke-programs.mjs <path-to-dwscript.wasm> <path-to-wasm_exec.js>

import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';

const [, , wasmPath, wasmExecPath] = process.argv;
if (!wasmPath || !wasmExecPath) {
    console.error('usage: node smoke-programs.mjs <dwscript.wasm> <wasm_exec.js>');
    process.exit(2);
}

await import(pathToFileURL(wasmExecPath).href);
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(await readFile(wasmPath), go.importObject);
go.run(instance); // parks on a channel after registering DWScript

// A write records execution even if run() suppresses the output callback.
const writes = [];
const outputs = [];
async function createOwner(name) {
    const dws = new globalThis.DWScript();
    await dws.init({
        onOutput: (text) => outputs.push([name, text]),
        fs: {
            writeFile: (path) => writes.push([name, path]),
            readFile: () => new Uint8Array(),
            listDir: () => [],
            delete: () => {},
            exists: () => false,
        },
    });
    return dws;
}

const a = await createOwner('A');
const b = await createOwner('B');
const fromA = a.compile("SaveTextToFile('/42', 'ran'); PrintLn(42);");
const fromB = b.compile("SaveTextToFile('/10', 'ran'); PrintLn(10);");
assert.equal(fromA.success, true);
assert.equal(fromB.success, true);
assert.equal(fromA.id, fromB.id);

function rejectHandle(owner, type, ...args) {
    for (const method of ['run', 'release']) {
        const result = owner[method](...args);
        assert.deepEqual(writes, [], `rejected ${method} executed a script`);
        assert.deepEqual(outputs, [], `rejected ${method} fired an output callback`);
        assert.ok(result instanceof Error);
        assert.equal(result.type, type);
    }
}

function checkRun(owner, handle, name, value) {
    const result = owner.run(handle);
    assert.equal(result.success, true);
    assert.equal(result.output, value + '\n');
    assert.deepEqual(writes.splice(0), [[name, '/' + value]]);
    assert.deepEqual(outputs.splice(0), [[name, result.output]]);
}

rejectHandle(b, 'ProgramError', fromA);
rejectHandle(a, 'ProgramError', fromB);
checkRun(a, fromA, 'A', '42');
checkRun(b, fromB, 'B', '10');

rejectHandle(b, 'ProgramError', { ...fromB });
rejectHandle(b, 'ProgramError', { id: 999 });
const changed = b.compile("PrintLn(99);");
changed.id = fromB.id;
rejectHandle(b, 'ProgramError', changed);

rejectHandle(b, 'ArgumentError');
const throwing = {
    get id() {
        throw new Error('bad id');
    },
};
const throwingPrimitive = {
    get id() {
        throw null;
    },
};
for (const malformed of [undefined, null, 1, 1n, '1', {}, [], throwing, throwingPrimitive]) {
    rejectHandle(b, 'ArgumentError', malformed);
}
for (const id of [null, true, '1', 1n, {}, 0, -1, 1.5, NaN, Infinity, Number.MAX_SAFE_INTEGER + 1]) {
    rejectHandle(b, 'ArgumentError', { id });
}

// Reading id twice could validate the victim and delete the survivor.
const victim = b.compile("SaveTextToFile('/99', 'ran'); PrintLn(99);");
assert.equal(victim.success, true);
const original = victim.id;
let reads = 0;
Object.defineProperty(victim, 'id', {
    configurable: true,
    get: () => (++reads === 1 ? original : fromB.id),
});
assert.equal(b.release(victim), null);
assert.equal(reads, 1);
assert.deepEqual(writes, []);
assert.deepEqual(outputs, []);
Object.defineProperty(victim, 'id', { value: original });
rejectHandle(b, 'ProgramError', victim);
checkRun(b, fromB, 'B', '10');

const replacement = b.compile("PrintLn('new');");
assert.equal(replacement.success, true);
assert.notEqual(replacement.id, original);
rejectHandle(b, 'ProgramError', victim);
assert.equal(b.release(replacement), null);

a.dispose();
rejectHandle(b, 'ProgramError', fromA);
checkRun(b, fromB, 'B', '10');
b.dispose();

console.log('all program ownership smoke checks passed');
process.exit(0);
