(function (root) {
  'use strict';
  const key = '__wxChannelLiteAppSearch', version = 1;
  if (root[key]?.version === version) return;
  root[key]?.dispose();
  const runs = new Map();
  let api, lease, disposed = false;
  function supported() {
    return root.location.origin === 'https://liteapp.weixin.qq.com' &&
      root.location.pathname.startsWith('/a/finder/wxalite28e098851253e34f4777f7ca024236fd/pages/lite/') &&
      !!root.document.getElementById('app')?.__vue_app__;
  }
  function resolveAPI() {
    if (api) return true;
    const queue = root.webpackChunk, factory = queue?.map?.(chunk => chunk[1]?.[87318]).find(Boolean);
    // This is the observed Finder package's exported API, not an inferred
    // object found by traversing arbitrary application memory.
    if (typeof factory !== 'function' || !String(factory).includes('finderSearch') ||
      !String(factory).includes('/cgi-bin/micromsg-bin/pc_findersearch')) return false;
    let exports;
    const entry = [['wx-channel-search-' + Date.now()], {}, require => { exports = require(87318); }];
    queue.push(entry); if (queue.at(-1) === entry) queue.pop();
    if (typeof exports?.u8?.finderSearch !== 'function') return false;
    api = exports.u8; return true;
  }
  function dispose() {
    disposed = true; root.clearTimeout(lease); runs.clear(); api = null;
    if (root[key] === control) delete root[key];
  }
  function tick(commands, cancelled) {
    if (disposed || !supported()) { dispose(); return { ready: false, responses: [] }; }
    root.clearTimeout(lease); lease = root.setTimeout(dispose, 7000);
    const ready = resolveAPI(), now = Date.now(), responses = [];
    for (const id of cancelled || []) runs.delete(id);
    for (const [id, run] of runs) {
      if (run.result) { responses.push(run.result); runs.delete(id); break; }
      if (run.deadline <= now) { runs.delete(id); responses.push({ request_id: id, error: 'timeout' }); break; }
    }
    for (const command of commands || []) {
      const id = command?.request_id;
      if (!ready || typeof id !== 'string' || !/^[a-zA-Z0-9-]{1,100}$/.test(id) || runs.has(id)) continue;
      if (runs.size >= 8 || typeof command.keyword !== 'string' || !command.keyword || Array.from(command.keyword).length > 100 ||
        ![1,3].includes(command.type) || typeof (command.next_marker || '') !== 'string' || (command.next_marker || '').length > 8192 ||
        !Number.isFinite(command.timeout_ms) || command.timeout_ms <= 0 || command.timeout_ms > 60000) {
        responses.push({ request_id: id, error: 'invalid_request' }); continue;
      }
      const run = { deadline: now + command.timeout_ms };
      runs.set(id, run);
      Promise.resolve().then(() => {
        if (disposed || runs.get(id) !== run) return null;
        const cursor = command.next_marker ? decodeURIComponent(command.next_marker) : '';
        const payload = { query: command.keyword, scene: command.type === 3 ? 19 : 13,
          requestId: String(Date.now()), lastBuffer: cursor, lastBuff: cursor };
        return api.finderSearch(payload).then(value => ({ ...value, payload }));
      }).then(value => {
        if (disposed || runs.get(id) !== run) return;
        const raw = JSON.stringify(value);
        run.result = typeof raw === 'string' && raw.length <= (2 << 20) ? { request_id: id, raw } : { request_id: id, error: 'response_too_large' };
      }).catch(() => {
        if (!disposed && runs.get(id) === run) run.result = { request_id: id, error: 'query_failed' };
      });
    }
    return { ready, responses };
  }
  const control = { version, tick, dispose };
  root[key] = control;
})(globalThis);
