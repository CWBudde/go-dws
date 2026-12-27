// Copied by smoke-npm.mjs into a temporary project for package resolution.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const mode = process.argv[2];
if (mode === 'cjs-bundled') {
    // Production bundles replace require.resolve with a numeric module id.
    const url = require('node:url');
    const { pathToFileURL } = url;
    url.pathToFileURL = () => pathToFileURL(700);
}
if (mode === 'cjs-no-url') {
    // Browser bundles have no url module.
    const Module = require('node:module');
    const load = Module._load;
    Module._load = function (request, ...args) {
        if (/^(node:)?url$/.test(request)) throw new Error('Cannot find module ' + request);
        return load.call(this, request, ...args);
    };
}
if (mode.startsWith('cjs-') && mode !== 'cjs-first') {
    const cjs = require('@cwbudde/dwscript');
    const first = cjs.ensureRuntimeReady();
    assert.ok(first instanceof Promise);
    const [handle, other] = await Promise.all([first, cjs.ensureRuntimeReady()]);
    assert.equal(other, handle);
    assert.equal(await cjs.isRuntimeInitialized(), true);
    const dws = await cjs.createDWScript();
    assert.equal(dws.eval('PrintLn(42);').output, '42\n');
    assert.equal(dws.dispose(), null);
    process.exit(0);
}

const {
    default: factory,
    createDWScript, ensureRuntimeReady, getDWScriptClass,
    isRuntimeInitialized, resetRuntimeForTesting, version,
} = await import('@cwbudde/dwscript');

const cjs = require('@cwbudde/dwscript');
assert.equal(factory, createDWScript);
assert.equal(cjs.default, cjs.createDWScript);
assert.equal(version, require('./node_modules/@cwbudde/dwscript/package.json').version);
assert.equal(cjs.version, version);
assert.equal(typeof resetRuntimeForTesting, 'function');
assert.equal(isRuntimeInitialized(), false);
// Exercise the first synchronous calls before awaiting any CommonJS helper.
if (mode === 'esm-first' || mode === 'cjs-first') await checkColdStart(mode);
const initialized = cjs.isRuntimeInitialized();
assert.ok(initialized instanceof Promise);
assert.equal(await initialized, false);

async function checkColdStart(order) {
    const attempted = [];
    const first = new Error('first');
    const second = new Error('second');
    function fail(error) {
        return {
            instantiate() {
                attempted.push(error.message);
                throw error;
            },
        };
    }

    const calls = order === 'esm-first'
        ? [
            ensureRuntimeReady(fail(first)),
            cjs.ensureRuntimeReady(fail(second)),
            cjs.createDWScript({ runtime: fail(second) }),
        ]
        : [
            cjs.createDWScript({ runtime: fail(first) }),
            ensureRuntimeReady(fail(second)),
            createDWScript({ runtime: fail(second) }),
        ];
    const results = await Promise.allSettled(calls);
    assert.deepEqual(attempted, ['first'], order);
    for (const result of results) {
        assert.equal(result.status, 'rejected');
        assert.equal(result.reason, first);
    }
    assert.equal(isRuntimeInitialized(), false);
}

async function checkRuntimeRetry() {
    let attempts = 0;
    let startFirst;
    let rejectFirst;
    const started = new Promise((resolve) => { startFirst = resolve; });
    const pending = new Promise((_, reject) => { rejectFirst = reject; });
    const failure = new Error('simulated instantiation failure');
    const failing = {
        instantiate() {
            attempts++;
            startFirst();
            return pending;
        },
    };
    const first = ensureRuntimeReady(failing);
    await started;
    const second = createDWScript({ runtime: failing });
    assert.equal(isRuntimeInitialized(), false);
    rejectFirst(failure);
    for (const result of await Promise.allSettled([first, second])) {
        assert.equal(result.status, 'rejected');
        assert.equal(result.reason, failure);
    }
    assert.equal(attempts, 1);
    assert.equal(isRuntimeInitialized(), false);

    // A synchronous call back into the loader from the hook must join the retry.
    let nested;
    const retry = ensureRuntimeReady({
        async instantiate({ go, wasmURL }) {
            attempts++;
            nested = ensureRuntimeReady(failing);
            return WebAssembly.instantiate(await readFile(wasmURL), go.importObject);
        },
    });
    const [handle, other] = await Promise.all([retry, cjs.ensureRuntimeReady(failing)]);
    assert.equal(other, handle);
    assert.equal(await nested, handle);
    assert.equal(isRuntimeInitialized(), true);
    assert.equal(await ensureRuntimeReady(), handle);
    assert.equal(attempts, 2);
    return handle;
}

async function checkRunFailures() {
    await assert.rejects(ensureRuntimeReady({
        readyDelay: 0,
        instantiate: () => ({ instance: {} }),
    }), /WebAssembly\.Instance expected/);
    assert.equal(isRuntimeInitialized(), false);

    await assert.rejects(ensureRuntimeReady({
        instantiate({ go }) {
            go.run = async () => {};
            return { instance: {} };
        },
    }), /exited before/);
    assert.equal(isRuntimeInitialized(), false);
}

async function checkInstanceFailures() {
    const ctor = getDWScriptClass();
    const error = Object.assign(new Error('constructor failed'), { type: 'InitializationError' });
    let disposed = 0;
    try {
        // A Go constructor can return an Error object even when called with new.
        globalThis.DWScript = function () { return error; };
        for (const autoInit of [false, true]) {
            await assert.rejects(createDWScript({ autoInit }), (reason) => reason === error);
        }

        globalThis.DWScript = function () {
            const dws = new ctor();
            const dispose = dws.dispose;
            dws.dispose = () => {
                disposed++;
                return dispose();
            };
            return dws;
        };
        await assert.rejects(cjs.createDWScript({ initOptions: { fs: {} } }),
            (reason) => reason instanceof Error && reason.type === 'ArgumentError');
        assert.equal(disposed, 1, 'failed init left a live instance');
    } finally {
        globalThis.DWScript = ctor;
    }
}

let runtime;
if (mode === 'retry') runtime = await checkRuntimeRetry();
else if (mode === 'early-exit') await checkRunFailures();
else assert.ok(['default', 'esm-first', 'cjs-first'].includes(mode));

for (const [name, create] of [
    ['ESM default', factory],
    ['ESM named', createDWScript],
    ['CommonJS default', cjs.default],
    ['CommonJS named', cjs.createDWScript],
]) {
    const dws = await create();
    try {
        runtime ??= await ensureRuntimeReady();
        assert.equal(await cjs.ensureRuntimeReady(), runtime, name + ' shared runtime');
        const program = dws.compile('PrintLn(6 * 7);');
        assert.equal(program.success, true, name + ' compile');
        const result = dws.run(program);
        assert.equal(result.success, true, name + ' run');
        assert.equal(result.output, '42\n', name + ' output');
        assert.equal(dws.release(program), null, name + ' release');
    } finally {
        assert.equal(dws.dispose(), null, name + ' dispose');
    }
}

assert.equal(isRuntimeInitialized(), true);
assert.equal(await cjs.isRuntimeInitialized(), true);
assert.equal(await ensureRuntimeReady(), runtime);
assert.equal(await cjs.getDWScriptClass(), getDWScriptClass());
if (mode === 'default') await checkInstanceFailures();
assert.equal(await ensureRuntimeReady(), runtime);
process.exit(0); // The Go runtime stays parked after initialization.
