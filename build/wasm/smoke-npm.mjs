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

const root = await mkdtemp(join(tmpdir(), 'dwscript-npm-'));
try {
    const pkg = join(root, 'node_modules', '@cwbudde', 'dwscript');
    await mkdir(pkg, { recursive: true });
    for (const file of ['package.json', 'index.js', 'index.cjs', 'loader.js']) {
        await copyFile(new URL('../../npm/' + file, import.meta.url), join(pkg, file));
    }
    await copyFile(wasmPath, join(pkg, 'dwscript.wasm'));
    await copyFile(wasmExecPath, join(pkg, 'wasm_exec.js'));

    // Resolve bare imports through the package exports without running npm prepare.
    const consumer = join(root, 'npm-consumer.mjs');
    await copyFile(new URL('./npm-consumer.mjs', import.meta.url), consumer);
    const modes = [
        'default', 'retry', 'early-exit', 'esm-first', 'cjs-first',
        'cjs-only', 'cjs-bundled', 'cjs-no-url',
    ];
    for (const mode of modes) {
        const child = spawnSync(process.execPath, [consumer, mode], {
            cwd: root,
            stdio: 'inherit',
            timeout: 30_000,
            killSignal: 'SIGKILL',
        });
        if (child.error) throw child.error;
        assert.equal(child.status, 0, 'npm ' + mode + ' failed' + (child.signal ? ' with ' + child.signal : ''));
    }
} finally {
    await rm(root, { recursive: true, force: true });
}
console.log('all npm entry point smoke checks passed');
