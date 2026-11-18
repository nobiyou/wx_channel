const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

test('any page ABI mismatch prevents all page hooks and native calls', () => {
  const source = fs.readFileSync(`${__dirname}/native_pages.js`, 'utf8');
  const signatures = [...source.matchAll(/\[(0x[0-9a-f]+), '([0-9a-f]{48})'\]/g)];
  assert.equal(signatures.length, 6);
  for (const failed of signatures) {
    let effects = 0;
    const bytes = new Map(signatures.map(row => [Number(row[1]), Buffer.from(row[2], 'hex')]));
    bytes.set(Number(failed[1]), Buffer.alloc(24));
    const context = {
      runtime: { base: { add: rva => ({ readByteArray: () => bytes.get(rva) }) } },
      liteappPageSource: '',
      Process: { findRangeByAddress: () => ({ protection: 'r-x' }) },
      Interceptor: { attach() { effects++; } },
      NativeFunction: function () { effects++; }
    };
    assert.throws(() => vm.runInNewContext(source, context), /unsupported-page-entry/);
    assert.equal(effects, 0);
  }
});
