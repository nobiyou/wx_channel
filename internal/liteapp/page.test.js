const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function environment() {
  const elements = new Map();
  const timers = new Map();
  let nextTimer = 0;
  class Element {
    constructor() { this.style = {}; this.attrs = {}; this.isConnected = true; }
    setAttribute(k, v) { this.attrs[k] = v; }
    appendChild(e) { elements.set(e.id, e); }
    remove() { elements.delete(this.id); this.isConnected = false; }
    getBoundingClientRect() { return { left: 0, top: 0, right: 800, bottom: 600, width: 800, height: 600 }; }
  }
  const app = new Element(); app._vnode = { children: [] }; elements.set('app', app);
  const window = {
    location: { origin: 'https://liteapp.weixin.qq.com', pathname: '/a/finder/wxalite28e098851253e34f4777f7ca024236fd/pages/lite/home' },
    innerHeight: 900, innerWidth: 1200,
    document: { visibilityState: 'visible', getElementById: id => elements.get(id), createElement: () => new Element(), body: new Element() },
    setTimeout(fn) { const id = ++nextTimer; timers.set(id, fn); return id; },
    clearTimeout(id) { timers.delete(id); },
    getComputedStyle() { return { display: 'block', visibility: 'visible' }; }
  };
  vm.runInNewContext(fs.readFileSync(`${__dirname}/page.js`, 'utf8'), { globalThis: window, URL, Map, Set });
  function feed(id, active) {
    const media = { url: 'https://video.example/ordinary.mp4?', urlToken: 'token=value', decodeKey: '18446744073709551615', videoPlayLen: 7 };
    const value = { id, contact: { nickname: '作者' }, objectDesc: { mediaType: 4, description: `标题${id}`, media: [media] } };
    const element = new Element(); elements.set(`flow-feed-${id}`, element);
    const component = { type: { name: 'FlowFeed' }, props: { feed: value, active }, subTree: { el: element } };
    app._vnode.children.push({ component });
    return component;
  }
  return { window, api: window.__wxChannelLiteAppPage, elements, timers, feed };
}

test('click selects the active component now, preserving uint64 strings', () => {
  const env = environment();
  const old = env.feed('15057476606392475199', true);
  const next = env.feed('15057427781354331079', false);
  env.api.tick([]);
  const button = env.elements.get('wx-liteapp-download');
  old.props.active = false; next.props.active = true;
  button.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} });
  const result = env.api.tick([]);
  assert.equal(result.events.length, 1);
  const selected = JSON.parse(result.events[0].raw);
  assert.equal(selected.id, next.props.feed.id);
  assert.equal(selected.objectDesc.media[0].decodeKey, '18446744073709551615');
  assert.equal(button.disabled, true);
});

test('ambiguous, hidden, detached, non-video and rounded IDs never queue a download', () => {
  for (const mode of ['ambiguous', 'hidden', 'detached', 'image', 'unsafe-id']) {
    const env = environment();
    const active = env.feed('15057476606392475199', true);
    if (mode === 'ambiguous') env.feed('15057427781354331079', true);
    if (mode === 'hidden') env.window.document.visibilityState = 'hidden';
    if (mode === 'detached') active.subTree.el.isConnected = false;
    if (mode === 'image') active.props.feed.objectDesc.mediaType = 2;
    if (mode === 'unsafe-id') active.props.feed.id = 15057476606392475199;
    env.api.tick([]);
    env.elements.get('wx-liteapp-download')?.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} });
    assert.equal(env.api.tick([]).events.length, 0, mode);
  }
});

test('re-injection, acknowledgement, duplicate click and lease expiry are bounded', () => {
  const env = environment(); env.feed('15057476606392475199', true); env.api.tick([]);
  vm.runInNewContext(fs.readFileSync(`${__dirname}/page.js`, 'utf8'), { globalThis: env.window, URL, Map, Set });
  assert.equal(env.window.__wxChannelLiteAppPage, env.api);
  const button = env.elements.get('wx-liteapp-download');
  const click = () => button.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} });
  click(); click();
  const { events } = env.api.tick([]); assert.equal(events.length, 1);
  env.api.tick([{ request_id: 'unrelated', state: 'completed' }]); assert.equal(button.disabled, true);
  env.api.tick([{ request_id: events[0].request_id, state: 'failed' }]); assert.equal(button.disabled, false);
  assert.match(button.textContent, /重试/);
  for (const expire of env.timers.values()) expire();
  assert.equal(env.elements.has('wx-liteapp-download'), false);
});

test('click remains deliverable until acknowledged; receipt never claims completion', () => {
  const env = environment(); env.feed('15057476606392475199', true); env.api.tick([]);
  const button = env.elements.get('wx-liteapp-download');
  button.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} });
  const first = env.api.tick([]).events[0];
  assert.equal(env.api.tick([]).events[0].request_id, first.request_id);
  assert.equal(env.api.tick([{request_id:first.request_id,state:'accepted'}]).events.length,0);
  assert.equal(button.disabled,true);
  assert.match(button.textContent,/下载中/);
  env.api.tick([{request_id:first.request_id,state:'completed'}]);
  assert.equal(button.disabled,false);
  assert.match(button.textContent,/已下载/);
});
