// Exercise the package's import and require conditions with a matching WASM build.
// Usage: node build/wasm/smoke-npm.mjs <path-to-dwscript.wasm> <path-to-wasm_exec.js>

import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFile, mkdir, mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const [, , wasmPath, wasmExecPath] = process.argv;
if (!wasmPath || !wasmExecPath) {
    console.error('usage: node smoke-npm.mjs <dwscript.wasm> <wasm_exec.js>');
    process.exit(2);
}

// Evaluate in the temporary consumer's directory so Node resolves both bare
// specifiers through package.json, without running npm's prepare script.
const consumer = String.raw`
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import factory, {
    createDWScript, ensureRuntimeReady, getDWScriptClass,
    isRuntimeInitialized, resetRuntimeForTesting, version,
} from '@cwbudde/dwscript';

const require = createRequire(import.meta.url);
const cjs = require('@cwbudde/dwscript');
assert.equal(factory, createDWScript);
assert.equal(cjs.default, cjs.createDWScript);
assert.equal(version, require('./node_modules/@cwbudde/dwscript/package.json').version);
assert.equal(cjs.version, version);
assert.equal(typeof resetRuntimeForTesting, 'function');
assert.equal(isRuntimeInitialized(), false);
const initialized = cjs.isRuntimeInitialized();
assert.ok(initialized instanceof Promise);
assert.equal(await initialized, false);

let runtime;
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
process.exit(0); // The Go runtime stays parked after initialization.
`;

const root = await mkdtemp(join(tmpdir(), 'dwscript-npm-'));
try {
    const pkg = join(root, 'node_modules', '@cwbudde', 'dwscript');
    await mkdir(pkg, { recursive: true });
    for (const file of ['package.json', 'index.js', 'index.cjs', 'loader.js']) {
        await copyFile(new URL('../../npm/' + file, import.meta.url), join(pkg, file));
    }
    await copyFile(wasmPath, join(pkg, 'dwscript.wasm'));
    await copyFile(wasmExecPath, join(pkg, 'wasm_exec.js'));

    const child = spawnSync(process.execPath, ['--input-type=module', '--eval', consumer], {
        cwd: root,
        stdio: 'inherit',
        timeout: 30_000,
        killSignal: 'SIGKILL',
    });
    if (child.error) throw child.error;
    assert.equal(child.status, 0, 'npm consumer failed' + (child.signal ? ' with ' + child.signal : ''));
} finally {
    await rm(root, { recursive: true, force: true });
}
console.log('all npm entry point smoke checks passed');
