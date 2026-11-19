const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

test('the native execution gate uses dynamic Finder routes before mounting page and search controls', () => {
  const source = fs.readFileSync(`${__dirname}/native_pages.js`, 'utf8');
  const start = source.indexOf('      const source = stopped ?');
  const end = source.indexOf('\n      const code =', start);
  assert.ok(start >= 0 && end > start);
  const code = vm.runInNewContext(source.slice(start, end) + '\nsource;', {
    stopped: false, routeSource: fs.readFileSync(`${__dirname}/route.js`, 'utf8'),
    pageSource: 'globalThis.__wxChannelLiteAppPage={tick:()=>({mounted:true})};',
    searchSource: 'globalThis.__wxChannelLiteAppSearch={tick:()=>({ready:true,responses:[]})};',
    acks: [], commands: [], cancelled: []
  });
  for (const app of ['wxalite28e098851253e34f4777f7ca024236fd', 'wxaliteclient_v2-2026']) {
    const root = { location: { origin: 'https://liteapp.weixin.qq.com', pathname: `/a/finder/${app}/pages/lite/home` } };
    const result = vm.runInNewContext('(()=>{' + code + '})()', root);
    assert.equal(result.mounted, true, app);
    assert.equal(result.search.ready, true, app);
  }
  for (const location of [
    { origin: 'https://example.com', pathname: '/a/finder/wxaliteclient_v2-2026/pages/lite/home' },
    { origin: 'https://liteapp.weixin.qq.com', pathname: '/a/other/wxaliteclient_v2-2026/pages/lite/home' }
  ]) {
    let disposed = 0;
    const root = { location, __wxChannelLiteAppPage: { dispose() { disposed++; } }, __wxChannelLiteAppSearch: { dispose() { disposed++; } } };
    assert.equal(vm.runInNewContext('(()=>{' + code + '})()', root).mounted, false);
    assert.equal(disposed, 2);
  }
});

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

test('bounded scans eventually discover later pages and retain earlier valid pages', () => {
  const source = fs.readFileSync(`${__dirname}/native_pages.js`, 'utf8');
  const base = 0x180000000n, pool = 0x400000000n, memory = new Map(), intervals = [], output = [], scanned = [];
  const signatures = new Map([...source.matchAll(/\[(0x[0-9a-f]+), '([0-9a-f]{48})'\]/g)].map(row => [base + BigInt(row[1]), Buffer.from(row[2], 'hex')]));
  class Pointer {
    constructor(value) { this.value = BigInt(value); }
    add(value) { return new Pointer(this.value + BigInt(value)); }
    and(value) { return new Pointer(this.value & value.value); }
    isNull() { return this.value === 0n; }
    equals(value) { return this.value === value.value; }
    compare(value) { return this.value < value.value ? -1 : this.value > value.value ? 1 : 0; }
    readPointer() { return new Pointer(memory.get(this.value) || 0n); }
    readByteArray() { return signatures.get(this.value); }
    toString() { return '0x' + this.value.toString(16); }
    toMatchPattern() { return this.toString(); }
  }
  const pointer = value => new Pointer(value), size = 256 * 1024 * 1024;
  const ranges = [pool + 0x1000000n, pool + 0x11000000n].map(value => ({ base: pointer(value), size, protection: 'rw-' }));
  const pages = ranges.map((range, index) => {
    const inner = range.base.value + 0x1000n, contents = pool + 0x1000n + BigInt(index * 0x100);
    memory.set(inner, base + 0xbdcecb0n); memory.set(inner + 0x18n, contents); memory.set(inner + 0x88n, contents);
    memory.set(contents, base + 0xbec18b8n); return inner;
  });
  memory.set(base + 0xdc81488n, pool);
  let now = 20000;
  const context = {
    runtime: { base: pointer(base) }, liteappPageSource: '', ptr: pointer, rpc: { exports: {} },
    readable: value => value && !value.isNull(), stringAt: () => null, Date: { now: () => now },
    NativeFunction: function () { return () => {}; }, Interceptor: { attach() {} }, send: value => output.push(value),
    setInterval: (fn, ms) => intervals.push({ fn, ms }),
    Process: {
      findRangeByAddress: () => ({ protection: 'r-x' }), enumerateThreads: () => [], enumerateRanges: () => ranges,
      getModuleByName: () => ({ getExportByName: () => pointer(1) })
    },
    Memory: { scanSync(address, bytes) { scanned.push(bytes); const inner = pages.find(value => value >= address.value && value < address.value + BigInt(bytes)); return inner ? [{ address: pointer(inner) }] : []; } }
  };
  vm.runInNewContext(source, context);
  const scan = intervals.find(item => item.ms === 1000).fn, health = intervals.find(item => item.ms === 5000).fn;
  scan(); health(); assert.equal(output.at(-1).candidates, 1);
  now += 16000; const before = scanned.length; scan(); health();
  assert.equal(output.at(-1).candidates, 2);
  assert.ok(scanned.slice(before).reduce((a, b) => a + b, 0) <= 256 * 1024 * 1024);
  memory.delete(pages[0]); now += 16000; scan(); health(); assert.equal(output.at(-1).candidates, 1);
});
