// Local and CI entry point for the browser checks. Keep both
// the npm installation and browser cache outside the source tree.
'use strict';
const { execFileSync, spawnSync } = require('node:child_process');
const { copyFileSync, existsSync, mkdirSync, readdirSync } = require('node:fs');
const { homedir } = require('node:os');
const { join, resolve } = require('node:path');
const pin = require('./package.json').dependencies['playwright-core'];
const root = resolve(__dirname, '../../..');
const cache = process.env.XDG_CACHE_HOME || join(homedir(), '.cache');
const deps = join(cache, 'go-dws', 'filter-tests-' + pin);
const modules = join(deps, 'node_modules');

function setup(withDeps) {
    mkdirSync(deps, { recursive: true });
    for (const file of ['package.json', 'package-lock.json']) {
        copyFileSync(join(__dirname, file), join(deps, file));
    }
    execFileSync('npm', ['ci', '--ignore-scripts', '--no-fund', '--no-audit', '--cache', join(cache, 'npm')],
        { cwd: deps, stdio: 'inherit' });
    const args = [join(modules, 'playwright-core', 'cli.js'), 'install', 'chromium', '--only-shell'];
    if (withDeps) args.push('--with-deps');
    execFileSync(process.execPath, args, {
        stdio: 'inherit', env: { ...process.env, PLAYWRIGHT_SKIP_BROWSER_GC: '1' },
    });
}

function drivers(suite, count) {
    const names = readdirSync(join(root, 'testdata/fixtures', suite))
        .filter(file => file.endsWith('.dws')).map(file => file.slice(0, -4));
    if (names.length !== count) throw new Error(suite + ': expected ' + count + ' drivers, found ' + names.length);
    return names;
}

// Go pins the fixture inventory. Compare it with the tests that actually ran,
// including the release replay. A successful process can still skip a suite.
function coverage(expected, events) {
    const passed = new Set();
    for (const { Action, Test } of events) {
        if (Action === 'fail' || Action === 'skip') throw new Error(Action + ': ' + (Test || 'filter tests'));
        if (Action !== 'pass' || !Test || !Test.includes('/')) continue;
        const [suite, name, extra] = Test.split('/');
        if (!expected.has(suite)) continue;
        if (extra || !expected.get(suite).includes(name)) throw new Error('unexpected driver ' + Test);
        if (passed.has(Test)) throw new Error('duplicate result ' + Test);
        passed.add(Test);
    }
    return Array.from(expected, ([suite, names]) => {
        for (const name of names) {
            if (!passed.has(suite + '/' + name)) throw new Error('missing result ' + suite + '/' + name);
        }
        return suite + ' ' + names.length + '/' + names.length;
    });
}

function check() {
    execFileSync(process.execPath, [join(__dirname, 'check.test.cjs')], { stdio: 'inherit' });
    const manifest = join(modules, 'playwright-core', 'package.json');
    if (!existsSync(manifest) || require(manifest).version !== pin) {
        throw new Error('expected playwright-core@' + pin + ', run just filter-setup');
    }
    const js = drivers('JSFilterScripts', 57);
    const expected = new Map([
        ['TestHTMLFilterScripts', drivers('HTMLFilterScripts', 10)],
        ['TestJSFilterScripts', js],
        ['TestJSFilterScriptsRelease', js],
        ['TestJSFilterScriptsFail', drivers('JSFilterScriptsFail', 5)],
    ]);
    const result = spawnSync('go', ['test', '-json', '-count=1', '-tags=filterbrowser', './internal/testutil/filtertest'], {
        cwd: root, env: { ...process.env, NODE_PATH: modules }, encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'inherit'], maxBuffer: 16 * 1024 * 1024,
    });
    if (result.error) throw result.error;
    const events = result.stdout.split('\n').filter(Boolean).map(line => JSON.parse(line));
    for (const { Output } of events) {
        if (Output) process.stdout.write(Output);
    }
    if (result.status !== 0) throw new Error('filter tests failed');
    for (const summary of coverage(expected, events)) console.log(summary);
}

if (require.main === module) {
    try {
        const flags = process.argv.slice(2).join(' ');
        switch (flags) {
        case 'setup':
        case 'setup --with-deps':
            setup(flags.endsWith('--with-deps'));
            break;
        case 'check':
            check();
            break;
        default:
            throw new Error('usage: node check.cjs setup [--with-deps] | check');
        }
    } catch (e) {
        console.error(e.message);
        process.exitCode = 1;
    }
}

module.exports = { coverage };
