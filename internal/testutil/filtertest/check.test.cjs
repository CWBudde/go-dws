'use strict';
const assert = require('node:assert/strict');
const test = require('node:test');
const { coverage } = require('./check.cjs');

const pass = Test => ({ Action: 'pass', Test });
const expected = new Map([
    ['TestOrdinary', ['alpha', 'beta']],
    ['TestRelease', ['alpha', 'beta']],
]);
const complete = ['TestOrdinary/alpha', 'TestOrdinary/beta', 'TestRelease/alpha', 'TestRelease/beta'].map(pass);

test('count exact driver names separately for each profile', () => {
    const events = [pass('TestOrdinary'), pass('TestControl/alpha'), { Action: 'run', Test: 'TestOrdinary/alpha' },
        ...complete.toReversed(), { Action: 'pass' }];
    assert.deepEqual(coverage(expected, events), ['TestOrdinary 2/2', 'TestRelease 2/2']);
});

test('reject incomplete or ambiguous results, even if go test succeeded', () => {
    const partial = complete.slice(1);
    for (const [events, reason] of [
        [[], /missing.*alpha/i],
        [partial, /missing.*TestOrdinary\/alpha/i],
        [[...partial, pass('TestOrdinary/gamma')], /unexpected.*gamma/i],
        [[...complete, pass('TestRelease/beta')], /duplicate.*beta/i],
        [[...complete, { Action: 'skip', Test: 'TestOther' }], /skip.*TestOther/i],
        [[...complete, { Action: 'fail', Test: 'TestOrdinary/alpha' }], /fail.*alpha/i],
    ]) {
        assert.throws(() => coverage(expected, events), reason);
    }
});
