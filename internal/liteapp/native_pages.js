// Loaded only after the helper verifies the supported flue.dll SHA256.
// Commands and results stay on the private helper pipe; no localhost endpoint.
(function (pageSource, searchSource, routeSource) {
  'use strict';
  const signatures = [
    [0x2864a20, '415741564154565755534881eca00200000f29b424900200'],
    [0x2ada380, '56574883ec384c89ce4889d7488b052dce130b4831e04889'],
    [0x58076b0, '40534883ec20488bd9eb0f488bcbe8ed7a010085c0741348'],
    [0x5b010f0, '56574883ec58488b05c36011084831e04889442450c64424'],
    [0x5a8be70, '4885c9740aba28000000e991c937fec356574883ec284885'],
    [0x3e0c2d0, '89d0c3cccccccccccccccccccccccccc803d5d62f709010f']
  ];
  // Verify the entire execution surface before adding any page hook.
  for (const [rva, expected] of signatures) {
    const address = runtime.base.add(rva), range = Process.findRangeByAddress(address);
    if (!range?.protection.includes('x')) throw new Error('unsupported-page-entry');
    const actual = Array.from(new Uint8Array(address.readByteArray(24)), v => v.toString(16).padStart(2, '0')).join('');
    if (actual !== expected) throw new Error('unsupported-page-entry');
  }
  const execute = new NativeFunction(runtime.base.add(0x2ada380), 'void', ['pointer', 'pointer', 'uint8', 'pointer']);
  const allocate = new NativeFunction(runtime.base.add(0x58076b0), 'pointer', ['uint64']);
  const innerType = runtime.base.add(0xbdcecb0), contentsType = runtime.base.add(0xbec18b8);
  const token = Date.now().toString(36) + Math.random().toString(36).slice(2);
  const pages = new Map(), calls = new Map(), acknowledgements = new Map();
  const searches = new Map();
  // The supported constructor checks this PartitionAlloc pool base before
  // retaining browser objects. Read it rather than caching an observed address.
  const allocationMask = ptr('0xfffffffc00000000');
  let owner = readable(runtime.base.add(0xdc81488), 8) ? runtime.base.add(0xdc81488).readPointer() : null;
  if (owner && (owner.isNull() || !owner.and(allocationMask).equals(owner))) owner = null;
  let mainThread = Process.enumerateThreads().find(t => t.name === 'CrBrowserMain')?.id || 0;
  let stopped = false, executing = false, nextCall = 0, lastScan = 0, failures = 0, scanCursor = null;
  function valid(inner) {
    return readable(inner, 0x90) && inner.readPointer().equals(innerType) &&
      readable(inner.add(0x18).readPointer(), 8) && inner.add(0x18).readPointer().readPointer().equals(contentsType) &&
      readable(inner.add(0x88).readPointer(), 8);
  }
  function scan() {
    if (!owner || stopped || Date.now() - lastScan < 15000) return;
    lastScan = Date.now();
    // Bounded read-only scan of the observed runtime's allocation area.
    const prefix = owner.and(ptr('0xffffffff00000000')), segments = [];
    for (const [id, page] of pages) if (!valid(page.inner)) pages.delete(id);
    for (const range of Process.enumerateRanges({ protection: 'rw-', coalesce: true })) {
      if (!range.base.and(ptr('0xffffffff00000000')).equals(prefix)) continue;
      // Pointer-sized signatures are aligned. Splitting at 64 MiB boundaries
      // also lets a single large allocation fit the per-round budget.
      for (let offset = 0; offset < range.size; offset += 64 * 1024 * 1024) {
        segments.push({ base: range.base.add(offset), size: Math.min(range.size - offset, 64 * 1024 * 1024) });
      }
    }
    let start = scanCursor ? segments.findIndex(range => range.base.compare(scanCursor) >= 0) : 0;
    if (start < 0) start = 0;
    scanCursor = null;
    let bytes = 0;
    for (let at = 0; at < segments.length; at++) {
      const range = segments[(start + at) % segments.length];
      if (bytes + range.size > 256 * 1024 * 1024) { scanCursor = range.base; break; }
      bytes += range.size;
      try {
        for (const hit of Memory.scanSync(range.base, range.size, innerType.toMatchPattern())) {
          if (pages.size >= 32 || !valid(hit.address)) continue;
          const id = hit.address.toString();
          if (!pages.has(id)) pages.set(id, { inner: hit.address, due: 0, active: false });
          else if (!pages.get(id).active) pages.get(id).due = 0;
        }
      } catch (_) { failures++; }
    }
    // A partial scan says nothing about pages in the unvisited segments.
  }
  rpc.exports.pageAck = ack => {
    if (ack && typeof ack.request_id === 'string' && ack.request_id.length <= 100 &&
      ['accepted', 'completed', 'failed', 'busy', 'cancelled'].includes(ack.state) && acknowledgements.size < 64) {
      acknowledgements.set(ack.request_id, { request_id: ack.request_id, state: ack.state });
    }
  };
  rpc.exports.searchRequest = command => {
    const id = command?.request_id;
    if (stopped || typeof id !== 'string' || !/^[a-zA-Z0-9-]{1,100}$/.test(id)) return;
    if (searches.has(id)) return;
    if (searches.size >= 8 || typeof command.keyword !== 'string' || !command.keyword || Array.from(command.keyword).length > 100 ||
      ![1,3].includes(command.type) || typeof command.next_marker !== 'string' || command.next_marker.length > 8192 ||
      !Number.isFinite(command.timeout_ms) || command.timeout_ms <= 0 || command.timeout_ms > 60000) {
      send({ kind: 'search_response', request_id: id, error: 'invalid_request' }); return;
    }
    searches.set(id, { command, deadline: Date.now() + command.timeout_ms, page: null });
  };
  rpc.exports.searchCancel = id => {
    const job = searches.get(id), page = job && pages.get(job.page);
    if (page) { (page.cancelled ||= new Set()).add(id); page.due = 0; }
    searches.delete(id);
  };
  rpc.exports.stopPages = () => { stopped = true; for (const page of pages.values()) page.due = 0; };
  Interceptor.attach(runtime.base.add(0x5b010f0), {
    onEnter(args) {
      try {
        if (!readable(args[1], 32) || args[1].add(24).readU8() !== 4) return;
        const raw = stringAt(args[1], 8 << 20);
        if (!raw || !raw.startsWith('{"wxChannelPage":' + JSON.stringify(token))) return;
        const response = JSON.parse(raw), call = calls.get(response.call);
        if (!call) return;
        calls.delete(response.call);
        const page = pages.get(call.page);
        if (page) {
          page.active = response.result?.mounted === true;
          page.searchReady = response.result?.search?.ready === true;
          page.searchSeen = Date.now();
          page.due = Date.now() + (page.active || page.searchReady ? 700 : 15000);
        }
        for (const result of (response.result?.search?.responses || []).slice(0,8)) {
          const job = searches.get(result.request_id);
          if (!job || job.page !== call.page) continue;
          searches.delete(result.request_id);
          if (typeof result.raw === 'string' && result.raw.length <= (2 << 20) && !result.error) {
            send({ kind: 'search_response', request_id: result.request_id, raw: result.raw });
          } else send({ kind: 'search_response', request_id: result.request_id, error: 'query_failed' });
        }
        for (const id of response.result?.acknowledged || []) {
          const sent = call.acks.find(ack => ack.request_id === id);
          if (sent && acknowledgements.get(id)?.state === sent.state) acknowledgements.delete(id);
        }
        if (stopped || !response.result?.mounted) return;
        const events = response.result.events;
        if (!Array.isArray(events) || events.length > 1) return;
        for (const event of events) {
          if (typeof event.request_id !== 'string' || event.request_id.length > 100 ||
            typeof event.record_id !== 'string' || !/^[0-9]{1,32}$/.test(event.record_id) ||
            typeof event.raw !== 'string' || event.raw.length > 65536) continue;
          send({ kind: 'page_download', request_id: event.request_id, record_id: event.record_id, raw: event.raw,
            force_redownload: event.force_redownload === true, cancel: event.cancel === true,
            source_url: typeof event.source_url === 'string' && event.source_url.length <= 2048 ? event.source_url : '' });
        }
      } catch (_) { failures++; }
    }
  });
  function pump() {
    if (executing || !mainThread || Process.getCurrentThreadId() !== mainThread) return;
    const now = Date.now();
    for (const [id, job] of searches) if (job.deadline <= now || (job.page && !pages.has(job.page))) {
      rpc.exports.searchCancel(id);
      send({ kind: 'search_response', request_id: id, error: 'timeout' });
    }
    for (const [id, call] of calls) if (now - call.at > 5000) calls.delete(id);
    if (calls.size >= 32) return;
    for (const [id, page] of pages) {
      if (page.due > now || !valid(page.inner)) continue;
      page.due = now + 4000;
      const call = ++nextCall, acks = Array.from(acknowledgements.values());
      const commands = [], cancelled = Array.from(page.cancelled || []);
      if (!stopped && page.searchReady && now - page.searchSeen < 6000) {
        for (const job of searches.values()) if (!job.page) {
          job.page = id;
          commands.push({ ...job.command, timeout_ms: Math.max(1,job.deadline - now) });
          break;
        }
      }
      page.cancelled?.clear();
      const source = stopped ? 'globalThis.__wxChannelLiteAppPage?.dispose();globalThis.__wxChannelLiteAppSearch?.dispose();return {mounted:false};' :
        routeSource + '\nif(!globalThis.__wxChannelLiteAppRoute?.resolve(location)){globalThis.__wxChannelLiteAppPage?.dispose();globalThis.__wxChannelLiteAppSearch?.dispose();return {mounted:false};}' +
        pageSource + '\n' + searchSource +
        '\nconst page=globalThis.__wxChannelLiteAppPage?.tick(' + JSON.stringify(acks) + ')||{mounted:false};' +
        'return {...page,search:globalThis.__wxChannelLiteAppSearch?.tick(' + JSON.stringify(commands) + ',' + JSON.stringify(cancelled) + ')||{ready:false,responses:[]}};';
      const code = 'JSON.stringify({wxChannelPage:' + JSON.stringify(token) + ',call:' + call + ',result:(()=>{' + source + '})()})';
      // Same UTF16 string and no-op callback ownership as TabWrapper's own ABI.
      const data = Memory.allocUtf16String(code), value = Memory.alloc(24), holder = Memory.alloc(8);
      value.writeByteArray(new Uint8Array(24)); value.writePointer(data); value.add(8).writeU64(code.length);
      value.add(16).writeU64(uint64(code.length + 1).or(uint64('0x8000000000000000')));
      const callback = allocate(40); callback.writeByteArray(new Uint8Array(40)); callback.writeU32(1);
      callback.add(8).writePointer(runtime.base.add(0x5b010f0)); callback.add(16).writePointer(runtime.base.add(0x5a8be70));
      callback.add(24).writePointer(runtime.base.add(0x3e0c2d0)); holder.writePointer(callback);
      calls.set(call, { page: id, at: now, acks });
      executing = true;
      try { execute(page.inner, value, 0, holder); } catch (_) { calls.delete(call); failures++; }
      finally { executing = false; }
      break;
    }
  }
  Interceptor.attach(runtime.base.add(0x2864a20), {
    onEnter(args) {
      if (owner) return;
      const candidate = args[0].sub(0x50), tid = Process.getCurrentThreadId();
      if (!readable(candidate, 0x90) || !candidate.readPointer().equals(runtime.base.add(0xbf53270)) ||
        !Process.enumerateThreads().some(t => t.id === tid && t.name === 'CrBrowserMain')) return;
      owner = candidate; mainThread = tid;
    },
    onLeave() { pump(); }
  });
  // Idle pages may stop issuing Finder calls. Reuse the browser UI message
  // pump for delivery; this hook neither creates a timer nor changes messages.
  Interceptor.attach(Process.getModuleByName('user32.dll').getExportByName('PeekMessageW'), {
    onLeave() { pump(); }
  });
  setInterval(scan, 1000);
  setInterval(() => send({ kind: 'page_health', mounted: Array.from(pages.values()).filter(p => p.active).length,
    candidates: pages.size, executions: nextCall, read_failures: failures,
    search_ready: Array.from(pages.values()).filter(p => p.searchReady && Date.now() - p.searchSeen < 6000 && valid(p.inner)).length }), 5000);
})(liteappPageSource, typeof liteappSearchSource === 'string' ? liteappSearchSource : '', typeof liteappRouteSource === 'string' ? liteappRouteSource : '');
