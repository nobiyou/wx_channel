'use strict';
// Observe only correlated Finder API responses. Never alter arguments, invoke
// APIs, evaluate page code, or parse JSON here (uint64 values must stay exact).
const runtime = Process.getModuleByName('flue.dll');
const entries = [
  [0x2869ca0, '4157415641554154565755534881ec380300000f29b42420'],
  [0x5b2c560, '41565657534881ecb80100004889d64889cf833d97152508']
];
for (const [rva, expected] of entries) {
  const address = runtime.base.add(rva), range = Process.findRangeByAddress(address);
  if (!range || !range.protection.includes('x')) throw new Error('unsupported-entry');
  const actual = Array.from(new Uint8Array(address.readByteArray(24)), v => v.toString(16).padStart(2, '0')).join('');
  if (actual !== expected) throw new Error('unsupported-entry');
}
function readable(p, size) {
  const r = Process.findRangeByAddress(p);
  return r && r.protection.includes('r') && p.add(size).compare(r.base.add(r.size)) <= 0;
}
function stringAt(p, limit) {
  if (!readable(p, 24)) return null;
  const marker = p.add(23).readS8();
  const length = marker >= 0 ? marker : Number(p.add(8).readU64().toString());
  if (!Number.isSafeInteger(length) || length < 0 || length > limit) return null;
  const data = marker >= 0 ? p : p.readPointer();
  return length === 0 ? '' : readable(data, length) ? data.readUtf8String(length) : null;
}
function field(p, key) {
  if (!p || !readable(p, 32) || p.add(24).readU8() !== 6) return null;
  const start = p.readPointer(), end = p.add(8).readPointer();
  const size = Number(end.sub(start).toString());
  if (!Number.isSafeInteger(size) || size < 0 || size % 32 || size > 8192 || (size && !readable(start, size))) return null;
  for (let offset = 0; offset < size; offset += 32) {
    const entry = start.add(offset);
    if (stringAt(entry, 160) === key) return entry.add(24).readPointer();
  }
  return null;
}
function variantString(p, limit) {
  return p && readable(p, 32) && p.add(24).readU8() === 4 ? stringAt(p, limit) : null;
}
const pending = new Map();
let failures = 0;
Interceptor.attach(runtime.base.add(entries[0][0]), {
  onEnter(args) {
    try {
      if (stringAt(args[2], 160) !== 'H5ExtTransfer' ||
          variantString(field(args[3], 'scope'), 160) !== 'pc_finder_liteapp') return;
      const path = variantString(field(args[3], 'url'), 512);
      if (!path || !/^\/cgi(?:-bin)?\/[A-Za-z0-9_./-]+$/.test(path) || !readable(args[4], 8)) return;
      const identity = args[4].readPointer();
      if (!identity.isNull() && pending.size < 1024) pending.set(identity.toString(), { path, at: Date.now() });
    } catch (_) { failures++; }
  }
});
Interceptor.attach(runtime.base.add(entries[1][0]), {
  onEnter(args) {
    try {
      if (!readable(args[0], 8)) return;
      const identity = args[0].readPointer().toString(), request = pending.get(identity);
      pending.delete(identity);
      if (!request || Date.now() - request.at > 120000) return;
      const raw = variantString(field(field(field(args[1], '__params'), 'jsapi_resp'), 'resp_json'), 2 << 20);
      if (raw) send({ kind: 'response', raw, observed_at: new Date().toISOString() });
    } catch (_) { failures++; }
  }
});
setInterval(() => {
  const now = Date.now();
  for (const [key, value] of pending) if (now - value.at > 120000) pending.delete(key);
  send({ kind: 'health', read_failures: failures, pending: pending.size });
}, 5000);
send({ kind: 'ready', pid: Process.id });
