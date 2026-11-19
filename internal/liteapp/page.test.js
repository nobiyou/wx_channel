const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function environment() {
  const elements = new Map();
  const timers = new Map();
  let nextTimer = 0;
  class Element {
    constructor() { this.style = {}; this.attrs = {}; this.isConnected = true; this.children = []; }
    setAttribute(k, v) { this.attrs[k] = v; }
    appendChild(e) { if(e.parentElement) e.parentElement.children = e.parentElement.children.filter(child => child !== e); this.children.push(e); e.parentElement = this; if (e.id) elements.set(e.id, e); }
    insertBefore(e, before) { this.appendChild(e); if(before && before !== e) { this.children.pop(); this.children.splice(this.children.indexOf(before),0,e); } }
    focus() { this.focused=true; }
    get firstChild() { return this.children[0] || null; }
    get textContent() { return (this.text || '') + this.children.map(child => child.textContent).join(''); }
    set textContent(value) { this.text = value; this.children = []; }
    remove() { elements.delete(this.id); this.isConnected = false; if (this.parentElement) this.parentElement.children = this.parentElement.children.filter(e => e !== this); }
    getBoundingClientRect() { return { left: 0, top: 0, right: 800, bottom: 600, width: 800, height: 600 }; }
  }
  const app = new Element(); app._vnode = { children: [] }; elements.set('app', app);
  const header = new Element(), search = new Element(), toolbar = new Element(), actions = new Element(), tabs = new Element();
  const tabContainer=new Element(); tabContainer.appendChild(tabs);
  search.getBoundingClientRect = () => ({left:900,top:16,right:920,bottom:36,width:20,height:20});
  const window = {
    location: { origin: 'https://liteapp.weixin.qq.com', pathname: '/a/finder/wxalite28e098851253e34f4777f7ca024236fd/pages/lite/home' },
    innerHeight: 900, innerWidth: 1200,
    document: { visibilityState: 'visible', getElementById: id => elements.get(id), createElement: () => new Element(), body: new Element(),
      querySelector(selector) { if(selector.includes('search-bar')) return search.isConnected ? search : null; if(selector.includes('opr-area')) return actions.isConnected ? actions : null; if(selector.includes('sub-tab')) return tabs.isConnected ? tabs : null; if(selector.includes('items-center')) return toolbar.isConnected ? toolbar : null; return null; } },
    setTimeout(fn) { const id = ++nextTimer; timers.set(id, fn); return id; },
    clearTimeout(id) { timers.delete(id); },
    getComputedStyle(element) { return { display: element.style.display || 'block', visibility: element.style.visibility || 'visible' }; }
  };
  const context={ globalThis: window, URL, Map, Set };
  vm.runInNewContext(fs.readFileSync(`${__dirname}/../assets/inject/download_ui.js`, 'utf8'), context);
  vm.runInNewContext(fs.readFileSync(`${__dirname}/page.js`, 'utf8'), context);
  function feed(id, active) {
    const media = { url: 'https://video.example/ordinary.mp4?', urlToken: 'token=value', decodeKey: '18446744073709551615', videoPlayLen: 7 };
    const value = { id, contact: { nickname: '作者' }, objectDesc: { mediaType: 4, description: `标题${id}`, media: [media] } };
    const element = new Element(); elements.set(`flow-feed-${id}`, element);
    const component = { type: { name: 'FlowFeed' }, props: { feed: value, active }, subTree: { el: element } };
    app._vnode.children.push({ component });
    return component;
  }
  function card(id, name = 'FinderFeedCard') {
    const component = feed(id, false); component.type.name = name;
    component.props = name === 'ProfileFeedPreviewCard' ? { obj: component.props.feed, mask: false } : { feed: component.props.feed };
    return component;
  }
  return { window, api: window.__wxChannelLiteAppPage, elements, timers, feed, card, header, search, toolbar, actions, tabs };
}

const click = element => element.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} });
const row = (env, id) => { const nodes=[env.elements.get('wx-liteapp-download-list')]; for(const element of nodes) { if(!element) continue; if(element.attrs['data-record-id']===id) return element; nodes.push(...element.children); } };

test('profile and collection lists download only the explicitly chosen loaded card', () => {
  for (const name of ['ProfileFeedPreviewCard', 'FinderFeedCard']) {
    const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/profile');
    env.card('15049519517188099393', name); const selected = env.card('13912414394506545282', name);
    env.api.tick([]); const button = env.elements.get('wx-liteapp-download');
    assert.equal(button.disabled, false); assert.match(button.textContent, /批量下载/);
    click(button); const item = row(env, '13912414394506545282'); assert.ok(item);
    click(item);
    const event = env.api.tick([]).events[0]; assert.equal(event.record_id, '13912414394506545282');
    assert.equal(JSON.parse(event.raw).objectDesc.description, selected.props.feed?.objectDesc.description || selected.props.obj.objectDesc.description);
    assert.equal(env.api.tick([]).events.length, 1);
  }
});

test('list counts remain stable while scrolling and increase only for newly loaded downloadable cards', () => {
  const env = environment(), first = env.card('15049519517188099393', 'ProfileFeedPreviewCard');
  const below = env.card('13912414394506545282', 'ProfileFeedPreviewCard');
  below.subTree.el.getBoundingClientRect = () => ({ left: 0, right: 200, top: 1200, bottom: 1400, width: 200, height: 200 });
  env.api.tick([]); const button = env.elements.get('wx-liteapp-download'); assert.match(button.textContent, /（2）/);
  first.subTree.el.getBoundingClientRect = () => ({ left: 0, right: 200, top: -300, bottom: -100, width: 200, height: 200 });
  env.api.tick([]); assert.match(button.textContent, /（2）/);
  click(button); click(row(env, '13912414394506545282'));
  const event = env.api.tick([]).events[0]; assert.equal(event.record_id, '13912414394506545282');
  env.api.tick([{request_id:event.request_id,state:'completed'}]);
  env.card('15047332344195321148', 'ProfileFeedPreviewCard');
  const hidden = env.card('15057427781354331079', 'ProfileFeedPreviewCard'); hidden.subTree.el.style.display = 'none';
  const image = env.card('15057476606392475199', 'ProfileFeedPreviewCard'); image.props.obj.objectDesc.mediaType = 2;
  env.api.tick([]); assert.match(button.textContent, /（3）/);
});

test('stale list controls cannot download reused, hidden, detached, masked or previous-page cards', () => {
  for (const mode of ['reused', 'hidden', 'detached', 'masked', 'route', 'synthetic']) {
    const env = environment(), card = env.card('15049519517188099393', 'ProfileFeedPreviewCard');
    env.api.tick([]); click(env.elements.get('wx-liteapp-download')); const item = row(env, card.props.obj.id); assert.ok(item);
    if (mode === 'reused') card.props.obj = { ...card.props.obj, id: '13912414394506545282' };
    if (mode === 'hidden') env.window.document.visibilityState = 'hidden';
    if (mode === 'detached') card.subTree.el.isConnected = false;
    if (mode === 'masked') card.props.mask = true;
    if (mode === 'route') env.window.location.pathname += '/changed';
    item.onclick({ isTrusted: mode !== 'synthetic', preventDefault() {}, stopPropagation() {} });
    assert.equal(env.api.tick([]).events.length, 0, mode);
  }
});

test('an active player takes priority over list cards; ambiguity never becomes a list download', () => {
  const env = environment(); const active = env.feed('15049519517188099393', true); env.card('13912414394506545282');
  env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  const event = env.api.tick([]).events[0]; assert.equal(event.record_id, active.props.feed.id);
  assert.equal(env.elements.has('wx-liteapp-download-list'), false);
  const other = environment(); other.feed('15049519517188099393', true); other.feed('13912414394506545282', true); other.card('15047332344195321148');
  other.api.tick([]); assert.equal(other.elements.get('wx-liteapp-download').disabled, true);
});

test('a previous video completion never marks the newly selected video as downloaded', () => {
  const env = environment(), old = env.feed('15049519517188099393', true), next = env.feed('13912414394506545282', false);
  env.api.tick([]); click(env.elements.get('wx-liteapp-download')); const event = env.api.tick([]).events[0];
  old.props.active = false; next.props.active = true; env.api.tick([]);
  env.api.tick([{request_id:event.request_id,state:'completed'}]);
  assert.doesNotMatch(env.elements.get('wx-liteapp-download').textContent, /已下载/);
});

test('ordinary-video controls never mount on live or unrelated Finder pages', () => {
  for (const path of ['/live', '/liveReplay', '/account/follow']) {
    const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', path);
    env.feed('15049519517188099393', true);
    assert.equal(env.api.tick([]).mounted, false, path);
    assert.equal(env.elements.has('wx-liteapp-download'), false);
  }
});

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

test('home and detail reuse the legacy header icon and keep it during download feedback', () => {
  for(const route of ['home','feed']) {
    const env=environment(); env.window.location.pathname=env.window.location.pathname.replace('/home','/'+route);
    env.feed('15049519517188099393',true); env.api.tick([]);
    const button=env.elements.get('wx-liteapp-download');
    assert.match(button.innerHTML,/viewBox="0 0 24 24"/);
    assert.doesNotMatch(button.style.cssText,/bottom:86px|#07a653/);
    if(route === 'home') { assert.equal(button.style.left,'872px'); assert.equal(button.style.top,'16px'); }
    else assert.equal(button.parentElement,env.toolbar);
    const icon=button.innerHTML.match(/<svg.*?<\/svg>/)[0];
    click(button); const event=env.api.tick([]).events[0];
    env.api.tick([{request_id:event.request_id,state:'failed'}]);
    assert.equal(button.innerHTML.match(/<svg.*?<\/svg>/)[0],icon);
    assert.match(button.attrs['aria-label'],/重试/);
  }
});

test('profile and collections reuse the legacy inline entry and dark list panel', () => {
  for(const route of ['profile','account/like']) {
    const env=environment(); env.window.location.pathname=env.window.location.pathname.replace('/home','/'+route);
    env.card('15049519517188099393'); env.api.tick([]);
    const button=env.elements.get('wx-liteapp-download');
    assert.equal(button.parentElement,route === 'profile' ? env.actions : env.tabs.parentElement);
    assert.match(button.textContent,/批量下载/);
    click(button); const panel=env.elements.get('wx-liteapp-download-list');
    assert.match(panel.style.cssText,/background:#2b2b2b/);
    assert.match(panel.style.cssText,/width:450px/);
    assert.equal(env.api.tick([]).events.length,0);
  }
});

test('the list panel supports keyboard dismissal and restores focus to its entry', () => {
  const env=environment(); env.card('15049519517188099393'); env.api.tick([]);
  const button=env.elements.get('wx-liteapp-download'); click(button);
  const panel=env.elements.get('wx-liteapp-download-list');
  panel.onkeydown({key:'Escape',stopPropagation(){}});
  assert.equal(env.elements.has('wx-liteapp-download-list'),false);
  assert.equal(button.attrs['aria-expanded'],'false');
  assert.equal(button.focused,true);
  assert.equal(env.api.tick([]).events.length,0);
});
