const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const source = fs.readFileSync(`${__dirname}/native.js`, 'utf8');

test('both native entries are verified before installing any hook', () => {
    for (const failingIndex of [0, 1]) {
        let hooks = 0;
        let reads = 0;
        const expected = [
            '4157415641554154565755534881ec380300000f29b42420',
            '41565657534881ecb80100004889d64889cf833d97152508'
        ];
        const pointer = {
            add() { return this; },
            readByteArray() {
                const index = reads++;
                return index === failingIndex ? new Uint8Array(24).buffer : Uint8Array.from(Buffer.from(expected[index], 'hex')).buffer;
            }
        };
        assert.throws(() => vm.runInNewContext(source, {
            Process: { getModuleByName() { return { base: pointer }; }, findRangeByAddress() { return { protection: 'r-x' }; } },
            Interceptor: { attach() { hooks++; } }
        }), /unsupported-entry/);
        assert.equal(hooks, 0);
    }
});
