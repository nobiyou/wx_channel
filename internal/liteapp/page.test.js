const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function environment(deferControls = false) {
  const elements = new Map();
  const timers = new Map();
  const controlBindings = [];
  const exported = [];
  class TestURL extends URL {
    static createObjectURL(blob) { exported.push(blob); return 'blob:test'; }
    static revokeObjectURL() {}
  }
  let nextTimer = 0;
  class Element {
    constructor(tag = 'div') { this.tagName = tag; this.style = {}; this.attrs = {}; this.dataset = {}; this.isConnected = true; this.children = []; }
    setAttribute(k, v) { this.attrs[k] = v; }
    appendChild(e) { if(e.parentElement) e.parentElement.children = e.parentElement.children.filter(child => child !== e); this.children.push(e); e.parentElement = this; if (e.id) elements.set(e.id, e); }
    insertBefore(e, before) { this.appendChild(e); if(before && before !== e) { this.children.pop(); this.children.splice(this.children.indexOf(before),0,e); } }
    focus() { this.focused=true; }
    addEventListener(type, listener) { this['on' + type] = listener; }
    click() { this.onclick?.({isTrusted:false,preventDefault(){},stopPropagation(){}}); }
    get firstChild() { return this.children[0] || null; }
    get innerHTML() { return this.html || ''; }
    set innerHTML(value) {
      for (const child of [...this.children]) child.remove();
      this.html = value; this.text = '';
      const stack = [this];
      for (const token of value.match(/<[^>]+>|[^<]+/g) || []) {
        if (token.startsWith('</')) { if (stack.length > 1) stack.pop(); continue; }
        if (!token.startsWith('<')) { stack.at(-1).text = (stack.at(-1).text || '') + token; continue; }
        const tag = token.match(/^<([\w-]+)/)?.[1]; if (!tag) continue;
        const child = new Element(tag);
        for (const match of token.matchAll(/([\w-]+)="([^"]*)"/g)) { child.setAttribute(match[1], match[2]); if(match[1] === 'style') child.style.cssText = match[2]; else child[match[1]] = match[2]; }
        stack.at(-1).appendChild(child);
        if (!['input', 'img', 'br', 'hr'].includes(tag) && !token.endsWith('/>')) stack.push(child);
      }
    }
    querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
    querySelectorAll(selector) {
      const found = [], queue = [...this.children];
      for (const child of queue) { if (selector === child.tagName || selector === '#' + child.id || selector.startsWith('.') && (child.class || child.className || '').split(/\s+/).includes(selector.slice(1)) || selector === 'input[type="checkbox"]' && child.tagName === 'input' && child.type === 'checkbox') found.push(child); queue.push(...child.children); }
      return found;
    }
    get textContent() { return (this.text || '') + this.children.map(child => child.textContent).join(''); }
    set textContent(value) { this.text = value; this.children = []; }
    remove() { for(const child of [...this.children]) child.remove(); elements.delete(this.id); this.isConnected = false; if (this.parentElement) this.parentElement.children = this.parentElement.children.filter(e => e !== this); }
    getBoundingClientRect() { return { left: 0, top: 0, right: 800, bottom: 600, width: 800, height: 600 }; }
  }
  const app = new Element(); app._vnode = { children: [] }; elements.set('app', app);
  const header = new Element(), search = new Element(), toolbar = new Element(), actions = new Element(), tabs = new Element();
  const tabContainer=new Element(); tabContainer.appendChild(tabs);
  search.getBoundingClientRect = () => ({left:900,top:16,right:920,bottom:36,width:20,height:20});
  const window = {
    location: { origin: 'https://liteapp.weixin.qq.com', pathname: '/a/finder/wxalite28e098851253e34f4777f7ca024236fd/pages/lite/home' },
    innerHeight: 900, innerWidth: 1200,
    document: { visibilityState: 'visible', getElementById: id => elements.get(id), createElement: tag => new Element(tag), body: new Element(), addEventListener() {}, removeEventListener() {},
      querySelector(selector) { if(selector.includes('search-bar')) return search.isConnected ? search : null; if(selector.includes('opr-area')) return actions.isConnected ? actions : null; if(selector.includes('sub-tab')) return tabs.isConnected ? tabs : null; if(selector.includes('items-center')) return toolbar.isConnected ? toolbar : null; return null; } },
    setTimeout(fn, delay) { const id = ++nextTimer; if (delay === 100) { if (deferControls) controlBindings.push(fn); else fn(); } else timers.set(id, fn); return id; },
    clearTimeout(id) { timers.delete(id); },
    getComputedStyle(element) { return { display: element.style.display || 'block', visibility: element.style.visibility || 'visible' }; }
  };
  Object.assign(window, { URL:TestURL, Blob, Map, Set, console: {log(){},warn(){},error(){}}, navigator: {userAgent:'test'}, confirm:()=>true });
  const context = vm.createContext(window);
  vm.runInNewContext(fs.readFileSync(`${__dirname}/route.js`, 'utf8'), context);
  vm.runInNewContext(fs.readFileSync(`${__dirname}/../assets/inject/download_ui.js`, 'utf8'), context);
  vm.runInNewContext(fs.readFileSync(`${__dirname}/batch.js`, 'utf8')
    .replace('/*__WX_DOWNLOAD_JS__*/', fs.readFileSync(`${__dirname}/../assets/inject/download.js`, 'utf8'))
    .replace('/*__WX_BATCH_DOWNLOAD_JS__*/', fs.readFileSync(`${__dirname}/../assets/inject/batch_download.js`, 'utf8')), context);
  vm.runInNewContext(fs.readFileSync(`${__dirname}/comments.js`, 'utf8'), context);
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
  return { window, api: window.__wxChannelLiteAppPage, elements, timers, feed, card, header, search, toolbar, actions, tabs, controlBindings, exported };
}

const click = element => element.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} });
const row = (env, id) => env.elements.get('batch-list')?.children.find(item => item.querySelector('input').dataset.videoId === id);
const start = env => click(env.elements.get('batch-download-btn'));
const choosePrimary = env => click(env.elements.get('wx-download-menu').querySelector('.download-option'));

test('batch downloads pass the same explicit default format as the home menu', () => {
  for (const original of [false, true]) {
    const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/profile');
    const card = env.card('123'), media = card.props.feed.objectDesc.media[0];
    media.spec = [{fileFormat:'xWT98',bitRate:100,width:720,height:1280}, {fileFormat:'xWT111',bitRate:200,width:1080,height:1920}];
    if (original) media.fullUrl = 'https://video.example/original';
    env.api.tick([]); click(env.elements.get('wx-liteapp-download')); click(row(env, '123')); start(env);
    const request = env.api.tick([]).events[0];
    assert.equal(request.file_format, original ? 'original' : 'xWT111');
    assert.equal(request.action, 'video');
    env.api.tick([{request_id:request.request_id,state:'completed'}]);
  }
});

test('home and detail show correlated transfer progress until the file is actually completed', () => {
  for (const route of ['home', 'feed']) {
    const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/' + route);
    env.feed('123', true); env.api.tick([]); click(env.elements.get('wx-liteapp-download')); choosePrimary(env);
    const request = env.api.tick([]).events[0], button = env.elements.get('wx-liteapp-download');
    env.api.tick([{ request_id: 'other', state: 'progress', progress: { percentage: 90, downloaded: 9, total: 10, speed: 1 } }]);
    assert.doesNotMatch(button.textContent, /90/);
    let result = env.api.tick([{ request_id: request.request_id, state: 'progress', progress: { percentage: 50, downloaded: 1048576, total: 2097152, speed: 524288 } }]);
    assert.match(button.textContent, /50\.0%.*1\.0\/2\.0 MB/);
    assert.equal(result.events.length, 0, 'progress acknowledges admission and must stop resending the click');
    assert.equal(button.disabled, true);
    env.api.tick([{ request_id: request.request_id, state: 'progress', progress: { percentage: 100, downloaded: 2097152, total: 2097152, speed: 524288 } }]);
    assert.match(button.textContent, /处理中/); assert.doesNotMatch(button.textContent, /已下载/);
    env.api.tick([{ request_id: request.request_id, state: 'completed' }]);
    assert.match(button.textContent, /已下载/); assert.equal(button.disabled, false);
    env.api.tick([{ request_id: request.request_id, state: 'progress', progress: { percentage: 60, downloaded: 6, total: 10, speed: 1 } }]);
    assert.doesNotMatch(button.textContent, /60\.0%/);
  }
});

test('native batch reuses the legacy progress bar and size text including unknown content length', async () => {
  const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/profile');
  env.card('123'); env.api.tick([]); click(env.elements.get('wx-liteapp-download')); click(row(env, '123')); start(env);
  const request = env.api.tick([]).events[0];
  env.api.tick([{ request_id: request.request_id, state: 'progress', progress: { percentage: 50, downloaded: 1048576, total: 2097152, speed: 524288 } }]);
  assert.match(env.elements.get('batch-progress-text').textContent, /0\/1.*50\.0%.*1\.0\/2\.0 MB/);
  assert.equal(env.elements.get('batch-progress-bar').style.width, '50%');
  env.api.tick([{ request_id: request.request_id, state: 'progress', progress: { percentage: 0, downloaded: 1048576, total: 0, speed: 524288 } }]);
  assert.match(env.elements.get('batch-progress-text').textContent, /1\.0 MB/);
  assert.doesNotMatch(env.elements.get('batch-progress-text').textContent, /50\.0%|100\.0%|NaN|Infinity/);
  env.api.tick([{ request_id: request.request_id, state: 'completed' }]);
  await Promise.resolve(); await Promise.resolve();
  assert.match(env.elements.get('batch-progress-text').textContent, /1\/1/);
});

test('new batch items and videos never inherit another request progress', async () => {
  const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/profile');
  env.card('123'); env.card('456'); env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  click(row(env, '123')); click(row(env, '456')); start(env);
  const first = env.api.tick([]).events[0];
  env.api.tick([{ request_id: first.request_id, state: 'completed' }]);
  await Promise.resolve(); await Promise.resolve();
  const next = env.api.tick([]).events[0]; assert.notEqual(next.request_id, first.request_id);
  env.api.tick([{ request_id: first.request_id, state: 'progress', progress: { percentage: 90, downloaded: 9, total: 10, speed: 1 } }]);
  assert.doesNotMatch(env.elements.get('batch-progress-text').textContent, /90\.0%/);
  env.api.tick([{ request_id: next.request_id, state: 'progress', progress: { percentage: 20, downloaded: 2, total: 10, speed: 1 } }]);
  assert.match(env.elements.get('batch-progress-text').textContent, /1\/2.*20\.0%/);
  env.api.tick([{ request_id: next.request_id, state: 'failed' }]);
  await Promise.resolve(); await Promise.resolve();
  const single = environment(), before = single.feed('123', true), after = single.feed('456', false);
  single.api.tick([]); click(single.elements.get('wx-liteapp-download')); choosePrimary(single);
  const request = single.api.tick([]).events[0];
  before.props.active = false; after.props.active = true;
  single.api.tick([{ request_id: request.request_id, state: 'progress', progress: { percentage: 60, downloaded: 6, total: 10, speed: 1 } }]);
  assert.doesNotMatch(single.elements.get('wx-liteapp-download').textContent, /60\.0%/);
});

test('activity reports only the visible unique player with bounded metadata and no media credentials', () => {
  const env = environment(), first = env.feed('18446744073709551615', true);
  const next = env.feed('18446744073709551613', false);
  first.props.feed.objectDesc.description = '  <em>当前视频</em>  ';
  first.props.feed.objectNonceId = 'private-nonce';
  env.window.location.search = '?token=private-query';
  let result = env.api.tick([]);
  assert.equal(result.activity.record_id, first.props.feed.id);
  assert.equal(result.activity.title, '当前视频');
  assert.equal(result.activity.author, '作者');
  assert.equal(result.events.length, 0, 'activity must not create a download');
  const serialized = JSON.stringify(result.activity);
  for (const secret of ['decodeKey', 'urlToken', 'ordinary.mp4', 'private-nonce', 'private-query']) assert.equal(serialized.includes(secret), false);
  first.props.active = false; next.props.active = true;
  assert.equal(env.api.tick([]).activity.record_id, next.props.feed.id);
  first.props.active = true;
  assert.equal(env.api.tick([]).activity, null, 'ambiguous players must not become a browse claim');
  next.props.active = false; env.window.document.visibilityState = 'hidden';
  assert.equal(env.api.tick([]).activity, null, 'hidden page must not report a browse');
  env.window.document.visibilityState = 'visible'; first.props.feed.objectDesc.description = '长'.repeat(10000);
  first.props.feed.contact.nickname = '作'.repeat(10000);
  result = env.api.tick([]);
  assert.ok(result.activity.title.length <= 300 && result.activity.author.length <= 120);
});

test('activity reports list navigation without treating preview cards or loading players as viewed videos', () => {
  const loading = environment();
  assert.equal(loading.api.tick([]).activity, null);
  const env = environment();
  env.window.location.pathname = env.window.location.pathname.replace('/home', '/profile');
  env.card('18446744073709551615', 'ProfileFeedPreviewCard');
  const result = env.api.tick([]);
  assert.equal(result.activity.record_id, '');
  assert.equal(result.activity.title, '');
  assert.ok(result.activity.source_url.endsWith('/profile'));
  assert.equal(result.events.length, 0);
});

test('detail restores comment export beside download with exact clicked identity and independent receipts', () => {
  const env=environment(); env.window.location.pathname=env.window.location.pathname.replace('/home','/feed');
  const active=env.feed('18446744073709551615',true); active.props.feed.objectNonceId='nonce-exact';
  active.props.feed.objectDesc.media[0].fullUrl='https://example.test/original';
  env.api.tick([]); const icon=env.elements.get('wx-feed-comment-icon'); assert.ok(icon); assert.equal(icon.parentElement,env.toolbar);
  icon.onclick({isTrusted:false,preventDefault(){},stopPropagation(){}}); assert.equal(env.api.tick([]).events.length,0);
  click(icon); const outgoing=env.api.tick([]).events; assert.equal(outgoing.length,1);
  const request=outgoing[0]; assert.equal(request.action,'comments'); assert.equal(request.record_id,active.props.feed.id);
  assert.equal(JSON.parse(request.raw).objectNonceId,'nonce-exact');
  click(env.elements.get('wx-liteapp-download')); choosePrimary(env);
  assert.equal(env.api.tick([]).events.length,2,'comment export must not block video download');
  env.api.tick([{request_id:request.request_id,state:'accepted'}]); assert.match(icon.title,/导出中/);
  env.api.tick([{request_id:request.request_id,state:'completed'}]); assert.match(icon.title,/评论已保存/);
});

test('comment controls require a nonce and never apply stale completion to the next video', () => {
  const env=environment(); const first=env.feed('1',true);
  env.api.tick([]); assert.equal(env.elements.get('wx-feed-comment-icon'),undefined);
  env.window.location.pathname=env.window.location.pathname.replace('/home','/feed');
  env.api.tick([]); assert.equal(env.elements.get('wx-feed-comment-icon').disabled,true);
  first.props.feed.objectNonceId='nonce'; env.api.tick([]); click(env.elements.get('wx-feed-comment-icon'));
  const request=env.api.tick([]).events[0]; first.props.active=false; const next=env.feed('2',true);next.props.feed.objectNonceId='next';
  env.api.tick([{request_id:request.request_id,state:'completed'}]);
  assert.equal(env.elements.get('wx-feed-comment-icon').title,'获取评论');
  click(env.elements.get('wx-feed-comment-icon')); const nextRequest=env.api.tick([]).events[0];
  env.api.tick([{request_id:nextRequest.request_id,state:'failed'}]);assert.match(env.elements.get('wx-feed-comment-icon').title,/失败/);
  assert.equal(env.elements.get('wx-feed-comment-icon').disabled,false);
  env.api.dispose(); assert.equal(env.elements.get('wx-feed-comment-icon'),undefined);
});

test('download snapshot preserves the plain title used by legacy filenames', () => {
  const env = environment(), component = env.feed('123', true);
  component.props.feed.objectDesc.media[0].fullUrl = 'https://example.test/original';
  component.props.feed.objectDesc.description = '  <em>原始标题</em>  ';
  env.api.tick([]); click(env.elements.get('wx-liteapp-download')); choosePrimary(env);
  const event = env.api.tick([]).events[0];
  assert.equal(JSON.parse(event.raw).objectDesc.description, '原始标题');
});

test('home and detail open the legacy options menu before choosing a video format or cover', () => {
  for (const route of ['home', 'feed']) {
    const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/' + route);
    const component = env.feed('18446744073709551615', true), media = component.props.feed.objectDesc.media[0];
    media.spec = [{fileFormat:'xWT111',width:1080,height:1920,videoBitrate:2000},{fileFormat:'xWT98',width:720,height:1280,videoBitrate:1000}];
    media.thumbUrl = 'https://example.test/cover.jpg';
    env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
    assert.equal(env.api.tick([]).events.length, 0, 'opening options must not download');
    const menu = env.elements.get('wx-download-menu'); assert.ok(menu);
    assert.match(menu.style.cssText, /background:#2b2b2b/);
    assert.match(menu.textContent, /xWT111.*1080x1920/s);
    assert.match(menu.textContent, /xWT98.*720x1280/s);
    assert.match(menu.textContent, /下载封面/);
    click(menu.querySelectorAll('.download-option')[2]);
    const event = env.api.tick([]).events[0];
    assert.equal(event.file_format, 'xWT98'); assert.equal(event.action, 'video');
    assert.equal(JSON.parse(event.raw).objectDesc.media[0].spec.length, 2);
  }
});

test('cover actions and explicit originals retain their own type and completion feedback', () => {
  for (const action of ['cover','original']) {
    const env=environment(), component=env.feed('18446744073709551615',true);
    component.props.feed.objectDesc.media[0].fullUrl='https://example.test/original';
    env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
    const menu=env.elements.get('wx-download-menu');
    if(action==='cover') click(menu.querySelector('.download-cover')); else choosePrimary(env);
    const event=env.api.tick([]).events[0];
    assert.equal(event.action,action==='cover'?'cover':'video');
    assert.equal(event.file_format,action==='cover'?'':'original');
    env.api.tick([{request_id:event.request_id,state:'completed'}]);
    assert.match(env.elements.get('wx-liteapp-download').textContent,action==='cover'?/封面已下载/:/已下载/);
  }
});

test('stale and synthetic options cannot download a different video; Escape restores focus', () => {
  for (const mode of ['slide','route','hidden','synthetic','escape']) {
    const env=environment(), old=env.feed('1',true), next=env.feed('2',false);
    env.api.tick([]); const button=env.elements.get('wx-liteapp-download'); click(button);
    const menu=env.elements.get('wx-download-menu'), choice=menu.querySelector('.download-option');
    if(mode==='slide') {old.props.active=false; next.props.active=true;}
    if(mode==='route') env.window.location.pathname+='/changed';
    if(mode==='hidden') env.window.document.visibilityState='hidden';
    if(mode==='escape') menu.onkeydown({key:'Escape',preventDefault(){},stopPropagation(){}});
    choice.onclick({isTrusted:mode!=='synthetic',preventDefault(){},stopPropagation(){}});
    assert.equal(env.api.tick([]).events.length,0,mode);
    if(mode!=='synthetic') assert.equal(env.elements.has('wx-download-menu'),false,mode);
    if(mode==='escape') assert.equal(button.focused,true);
  }
});

test('profile and collection lists download only the explicitly chosen loaded card', () => {
  for (const name of ['ProfileFeedPreviewCard', 'FinderFeedCard']) {
    const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/profile');
    env.card('15049519517188099393', name); const selected = env.card('13912414394506545282', name);
    env.api.tick([]); const button = env.elements.get('wx-liteapp-download');
    assert.equal(button.disabled, false); assert.match(button.textContent, /批量下载/);
    click(button); const item = row(env, '13912414394506545282'); assert.ok(item);
    click(item); assert.equal(env.api.tick([]).events.length, 0); start(env);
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
  click(button); click(row(env, '13912414394506545282')); start(env);
  const event = env.api.tick([]).events[0]; assert.equal(event.record_id, '13912414394506545282');
  env.api.tick([{request_id:event.request_id,state:'completed'}]);
  env.card('15047332344195321148', 'ProfileFeedPreviewCard');
  const hidden = env.card('15057427781354331079', 'ProfileFeedPreviewCard'); hidden.subTree.el.style.display = 'none';
  const live = env.card('15057476606392475199', 'ProfileFeedPreviewCard'); live.props.obj.objectDesc.mediaType = 9;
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
    item.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} });
    env.elements.get('batch-download-btn').onclick({ isTrusted: mode !== 'synthetic', preventDefault() {}, stopPropagation() {} });
    assert.equal(env.api.tick([]).events.length, 0, mode);
  }
});

test('an active player takes priority over list cards; ambiguity never becomes a list download', () => {
  const env = environment(); const active = env.feed('15049519517188099393', true); env.card('13912414394506545282');
  env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  choosePrimary(env);
  const event = env.api.tick([]).events[0]; assert.equal(event.record_id, active.props.feed.id);
  assert.equal(env.elements.has('wx-batch-download-ui'), false);
  const other = environment(); other.feed('15049519517188099393', true); other.feed('13912414394506545282', true); other.card('15047332344195321148');
  other.api.tick([]); assert.equal(other.elements.get('wx-liteapp-download').disabled, true);
});

test('a previous video completion never marks the newly selected video as downloaded', () => {
  const env = environment(), old = env.feed('15049519517188099393', true), next = env.feed('13912414394506545282', false);
  env.api.tick([]); click(env.elements.get('wx-liteapp-download')); choosePrimary(env); const event = env.api.tick([]).events[0];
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
  choosePrimary(env);
  const result = env.api.tick([]);
  assert.equal(result.events.length, 1);
  const selected = JSON.parse(result.events[0].raw);
  assert.equal(selected.id, next.props.feed.id);
  assert.equal(selected.objectDesc.media[0].decodeKey, '18446744073709551615');
  assert.equal(button.disabled, true);
});

test('ambiguous, hidden, detached, unsupported-type and rounded IDs never queue a download', () => {
  for (const mode of ['ambiguous', 'hidden', 'detached', 'unsupported-type', 'unsafe-id']) {
    const env = environment();
    const active = env.feed('15057476606392475199', true);
    if (mode === 'ambiguous') env.feed('15057427781354331079', true);
    if (mode === 'hidden') env.window.document.visibilityState = 'hidden';
    if (mode === 'detached') active.subTree.el.isConnected = false;
    if (mode === 'unsupported-type') active.props.feed.objectDesc.mediaType = 9;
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
  const click = () => { button.onclick({ isTrusted: true, preventDefault() {}, stopPropagation() {} }); if (env.elements.has('wx-download-menu')) choosePrimary(env); };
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
  choosePrimary(env);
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
    click(button); choosePrimary(env); const event=env.api.tick([]).events[0];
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
    click(button); const panel=env.elements.get('wx-batch-download-ui');
    assert.match(panel.style.cssText,/background:#2b2b2b/);
    assert.match(panel.style.cssText,/width:450px/);
    assert.equal(env.api.tick([]).events.length,0);
  }
});

test('the list panel supports keyboard dismissal and restores focus to its entry', () => {
  const env=environment(); env.card('15049519517188099393'); env.api.tick([]);
  const button=env.elements.get('wx-liteapp-download'); click(button);
  const panel=env.elements.get('wx-batch-download-ui');
  panel.onkeydown({key:'Escape',stopPropagation(){}});
  assert.equal(env.elements.has('wx-batch-download-ui'),false);
  assert.equal(button.attrs['aria-expanded'],'false');
  assert.equal(button.focused,true);
  assert.equal(env.api.tick([]).events.length,0);
});

test('the complete legacy list renders covers, metadata, selection and working pagination', () => {
  const env = environment(); env.window.location.pathname = env.window.location.pathname.replace('/home', '/profile');
  for(let i=1;i<=51;i++) { const card=env.card(String(i)); const feed=card.props.feed; feed.objectDesc.media[0].thumbUrl='https://example.test/cover'+i+'.jpg'; feed.createtime=1700000000; }
  env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  const list=env.elements.get('batch-list');
  assert.equal(list.children.length,50); assert.equal(list.querySelector('img').src,'https://example.test/cover1.jpg');
  assert.match(list.children[0].textContent,/0:07/); assert.match(list.children[0].textContent,/@作者/);
  for(const id of ['batch-prev-page','batch-next-page','batch-select-all','batch-download-btn','batch-force-redownload','batch-export-btn','batch-clear-btn']) assert.ok(env.elements.get(id),id);
  const select=env.elements.get('batch-select-all'); select.checked=true; select.onchange();
  assert.match(env.elements.get('batch-selected-count').textContent,/50/);
  click(env.elements.get('batch-next-page')); assert.equal(list.children.length,1);
  assert.equal(env.elements.get('batch-current-page').textContent,'2');
  assert.match(env.elements.get('batch-selected-count').textContent,/50/);
  assert.equal(env.api.tick([]).events.length,0,'selection and pagination never download');
  env.card('52'); env.api.tick([]); assert.equal(env.elements.get('batch-current-page').textContent,'2');
  assert.match(env.elements.get('batch-selected-count').textContent,/50/);
});

test('selected downloads advance only on terminal receipts and preserve force/cancellation', async () => {
  const env=environment(); env.card('1'); env.card('2'); env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  const all=env.elements.get('batch-select-all'); all.checked=true; all.onchange();
  const force=env.elements.get('batch-force-redownload'); force.checked=true; force.onchange(); start(env);
  const first=env.api.tick([]).events[0]; assert.equal(first.record_id,'1'); assert.equal(first.force_redownload,true);
  env.api.tick([{request_id:first.request_id,state:'accepted'}]); await Promise.resolve();
  assert.equal(env.api.tick([]).events.length,0);
  env.api.tick([{request_id:first.request_id,state:'completed'}]); await Promise.resolve(); await Promise.resolve();
  const second=env.api.tick([]).events[0]; assert.equal(second.record_id,'2');
  click(env.elements.get('batch-cancel-btn'));
  assert.equal(env.api.tick([]).events[0].cancel,true);
  env.api.tick([{request_id:second.request_id,state:'cancelled'}]); await Promise.resolve(); await Promise.resolve(); await Promise.resolve();
  assert.equal(env.api.tick([]).events.length,0);
  assert.match(env.elements.get('batch-progress-text').textContent,/1\/2/);
});

test('late legacy bindings preserve trusted start and newly loaded cards remain selectable', () => {
  const env=environment(true); env.card('1'); env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  env.controlBindings.shift()(); // The original component binds controls after 100 ms.
  env.card('2'); env.api.tick([]); click(row(env,'2'));
  env.elements.get('batch-download-btn').onclick({isTrusted:false,preventDefault(){},stopPropagation(){}});
  assert.equal(env.api.tick([]).events.length,0);
  start(env); assert.equal(env.api.tick([]).events[0].record_id,'2');
});

test('clear and page changes never resurrect old selections or continue a previous batch', async () => {
  const env=environment(); env.card('1'); env.card('2'); env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  click(env.elements.get('batch-clear-btn')); env.api.tick([]);
  assert.equal(env.elements.get('batch-list').querySelectorAll('input').length,0);
  env.card('3'); env.api.tick([]);
  assert.equal(env.elements.get('batch-list').querySelectorAll('input').length,1);
  click(row(env,'3')); start(env); const first=env.api.tick([]).events[0];
  env.window.location.search='?username=another'; env.api.tick([]);
  const cancel=env.api.tick([]).events[0]; assert.equal(cancel.cancel,true);
  env.api.tick([{request_id:first.request_id,state:'cancelled'}]); await Promise.resolve(); await Promise.resolve();
  assert.equal(env.api.tick([]).events.length,0);
});

test('list metadata is text and runtime-only cyclic fields never enter the shared component', () => {
  const env=environment(), card=env.card('1');
  card.props.feed.runtime={feed:card.props.feed};
  card.props.feed.contact.nickname='<img src=x onerror="bad()">';
  env.api.tick([]); click(env.elements.get('wx-liteapp-download'));
  assert.equal(env.elements.get('batch-list').querySelectorAll('img').length,0);
  assert.match(env.elements.get('batch-list').textContent,/<img src=x/);
  click(row(env,'1')); start(env);
  assert.equal(JSON.parse(env.api.tick([]).events[0].raw).runtime,undefined);
});

test('large profile grids and thumbnail preview players do not hide the batch entry', () => {
  for(const mode of ['large-grid','thumbnail-preview']) {
    const env=environment(); env.window.location.pathname=env.window.location.pathname.replace('/home','/profile');
    for(let id=1;id<=100;id++) {
      const card=env.card(String(id),'ProfileFeedPreviewCard');
      card.subTree.children=mode === 'large-grid' ? Array.from({length:60},()=>({children:[]})) :
        [{component:{type:{name:'VideoPlayer'},props:{feed:card.props.obj,active:true},subTree:{el:card.subTree.el}}}];
    }
    env.api.tick([]); const button=env.elements.get('wx-liteapp-download');
    assert.equal(button.disabled,false,mode); assert.match(button.textContent,/（100）/);
    click(button); assert.equal(env.elements.get('batch-total-pages').textContent,'2');
  }
});

test('the legacy export control retains the complete signed URL and exact string IDs', async () => {
  const env=environment(), card=env.card('18446744073709551615');
  card.props.feed.objectDesc.media[0].urlToken='token=value%2Fkept%26foo%3Dbar';
  env.api.tick([]); click(env.elements.get('wx-liteapp-download')); click(env.elements.get('batch-export-btn'));
  const entries=JSON.parse(await env.exported[0].text());
  assert.equal(entries[0].id,'18446744073709551615');
  assert.equal(entries[0].key,'18446744073709551615');
  assert.equal(entries[0].url,'https://video.example/ordinary.mp4?token=value%2Fkept&foo=bar');
  assert.equal(env.api.tick([]).events.length,0);
});

test('download controls discover different Finder application IDs and bind clicks to the actual page', () => {
  for (const app of ['wxalite0123456789abcdef0123456789abcdef', 'wxaliteclient_v2-2026']) {
    for (const route of ['home','feed','profile','account/like']) {
      const env=environment();
      env.window.location.pathname=`/a/finder/${app}/pages/lite/${route}`;
      if (route==='home'||route==='feed') env.feed('18446744073709551615',true);
      else env.card('18446744073709551615');
      assert.equal(env.api.tick([]).mounted,true,app+'/'+route);
      const button=env.elements.get('wx-liteapp-download'); assert.equal(button.disabled,false);
      click(button);
      if(route==='profile'||route==='account/like') { click(row(env,'18446744073709551615')); start(env); }
      else choosePrimary(env);
      assert.equal(env.api.tick([]).events[0].source_url,env.window.location.origin+env.window.location.pathname);
    }
  }
});

test('a change of Finder application cannot reuse previously selected list items', () => {
  const env=environment(); env.card('1'); env.api.tick([]); click(env.elements.get('wx-liteapp-download')); click(row(env,'1'));
  const oldStart=env.elements.get('batch-download-btn');
  env.window.location.pathname=env.window.location.pathname.replace(/wxalite[^/]+/,'wxaliteanother_app');
  click(oldStart); assert.equal(env.api.tick([]).events.length,0);
});

test('picture feeds with background music expose bundle download option and preserve all images and musicInfo', () => {
  const env = environment();
  const active = env.feed('15072504235561392284', true);
  active.props.feed.objectDesc.mediaType = 2;
  active.props.feed.objectDesc.description = '图文标题';
  active.props.feed.objectDesc.media = [
    { url: 'https://finder.example/img1.jpg', thumbUrl: 'https://finder.example/thumb1.jpg', width: 1152, height: 2048 },
    { url: 'https://finder.example/img2.jpg', thumbUrl: 'https://finder.example/thumb2.jpg', width: 1150, height: 2048 }
  ];
  active.props.feed.objectDesc.followPostInfo = {
    musicInfo: {
      name: '时光书屋62的背景声音',
      artist: '时光书屋62',
      mediaStreamingUrl: 'https://finder.example/audio.mp3'
    }
  };
  env.api.tick([]);
  const button = env.elements.get('wx-liteapp-download');
  assert.equal(button.disabled, false);
  click(button);
  const menu = env.elements.get('wx-download-menu');
  assert.ok(menu);
  assert.match(menu.innerHTML, /打包下载图文 \(2张图片 \+ 音频\)/);
  assert.match(menu.innerHTML, /时光书屋62的背景声音/);
  assert.doesNotMatch(menu.innerHTML, /复制解密播放链接/);
  choosePrimary(env);
  const { events } = env.api.tick([]);
  assert.equal(events.length, 1);
  const snapshot = JSON.parse(events[0].raw);
  assert.equal(snapshot.objectDesc.mediaType, 2);
  assert.equal(snapshot.objectDesc.media.length, 2);
  assert.equal(snapshot.objectDesc.followPostInfo.musicInfo.mediaStreamingUrl, 'https://finder.example/audio.mp3');
});
