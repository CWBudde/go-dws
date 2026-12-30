// Test-only reader for the trusted, checked-in UJSFilterTests corpus.
// One Chromium process per batch, one offline context per document.
'use strict';
const fs = require('node:fs');
const pin = require('./package.json').dependencies['playwright-core'];

async function observe(browser, html, millis, settled) {
    const context = await browser.newContext({
        offline: true,
        serviceWorkers: 'block',
        acceptDownloads: false,
    });
    let timer;
    try {
        let problem;
        const fail = msg => { problem ??= String(msg).slice(0, 2048); };
        await context.route('**/*', route => {
            fail('network access blocked');
            return route.abort('blockedbyclient');
        });
        await context.routeWebSocket('**/*', socket => {
            fail('network access blocked');
            return socket.close();
        });
        const page = await context.newPage();
        page.on('pageerror', err => fail(err.message));
        const deadline = new Promise((_, reject) => {
            timer = setTimeout(() => reject(new Error('page timeout')), millis);
        });

        // Mirror UJSTestChromium.LoadAndWait. Take the snapshot in the last
        // inline script, before document.close and before timers can run.
        const read = page.evaluate(async ({source, settled}) => {
            let text;
            document.open();
            const parsed = new Promise(resolve => {
                document.addEventListener('DOMContentLoaded', resolve, { once: true });
            });
            const marker = 'dws-result-' + Math.random().toString(36).slice(2);
            document.addEventListener(marker, () => {
                text = document.body ? document.body.innerText : '';
            }, { once: true });
            document.write(source + '<script>document.dispatchEvent(new Event("' + marker + '"))</script>');
            document.close();
            // A parser-blocking resource may defer the final inline script.
            // Wait for parsing to finish without sampling the body again.
            if (text === undefined) await parsed;
            if (text === undefined) throw new Error('missing body observation');
            if (text.length > 1048576 || new TextEncoder().encode(text).length > 1048576) {
                throw new Error('browser output limit exceeded');
            }
            const result = { Body: text };
            // Only a scheduling control supplies this completion promise.
            // Never delay or replace the upstream observation above.
            if (settled) {
                if (!(globalThis.testSettled instanceof Promise)) throw new Error('missing completion promise');
                await globalThis.testSettled;
                const after = document.body.innerText;
                if (new TextEncoder().encode(after).length > 1048576) throw new Error('browser output limit exceeded');
                result.Settled = after;
            }
            return result;
        }, {source: html, settled});
        const result = await Promise.race([read, deadline]);
        return problem ? { Error: problem } : result;
    } catch (e) {
        return { Error: e.message.slice(0, 2048) };
    } finally {
        clearTimeout(timer);
        await context.close();
    }
}

async function main() {
    if (require('playwright-core/package.json').version !== pin) {
        throw new Error('expected playwright-core@' + pin + ', run just filter-setup');
    }
    const { chromium } = require('playwright-core');
    const { Pages, Millis, Settled } = JSON.parse(fs.readFileSync(0, 'utf8'));
    const browser = await chromium.launch({ headless: true, timeout: 15000 });
    try {
        const results = [];
        for (const html of Pages) results.push(await observe(browser, html, Millis, Settled));
        process.stdout.write(JSON.stringify(results));
    } finally {
        await browser.close();
    }
}

main().catch(e => {
    console.error(e.message);
    process.exitCode = 1;
});
