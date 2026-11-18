(function (root) {
  'use strict';
  const version = 2, key = '__wxChannelLiteAppPage';
  if (root[key]?.version === version) return;
  root[key]?.dispose();
  const document = root.document;
  const base = '/a/finder/wxalite28e098851253e34f4777f7ca024236fd';
  let button, panel, lease, pending = null, sequence = 0, events = [], feedback = '', feedbackID = '', pendingPage = '', lastPage = '';
  const rows = new Map();
  const instance = Date.now().toString(36) + Math.random().toString(36).slice(2, 12);
  function supported() {
    return root.location.origin === 'https://liteapp.weixin.qq.com' &&
      ['home', 'feed', 'profile', 's', 'account/like'].some(page => root.location.pathname === base + '/pages/lite/' + page) &&
      !!document.getElementById('app')?._vnode;
  }
  function renderedBounds(element) {
    if (!element?.isConnected || typeof element.getBoundingClientRect !== 'function') return null;
    const rect = element.getBoundingClientRect(), style = root.getComputedStyle(element);
    return style.display !== 'none' && style.visibility !== 'hidden' && rect.width > 0 && rect.height > 0 ? rect : null;
  }
  function visible(element) {
    const rect = renderedBounds(element);
    return !!rect && rect.bottom > 0 && rect.right > 0 && rect.top < root.innerHeight && rect.left < root.innerWidth;
  }
  function pageKey() { return root.location.pathname + (root.location.search || '') + (root.location.hash || ''); }
  function downloadable(feed) {
    const desc = feed?.objectDesc, media = desc?.media?.[0];
    if (typeof feed?.id !== 'string' || !/^[0-9]{1,32}$/.test(feed.id) || desc?.mediaType !== 4 ||
      !media || typeof media.url !== 'string' || media.url.length > 16384 ||
      (media.decodeKey && typeof media.decodeKey !== 'string')) return false;
    try { return ['http:', 'https:'].includes(new URL(media.url).protocol); } catch (_) { return false; }
  }
  function selection() {
    const empty = { feed: null, cards: [] };
    if (!supported() || document.visibilityState !== 'visible') return empty;
    const candidates = new Map(), cards = new Map(), seen = new Set(), queue = [document.getElementById('app')._vnode];
    let hasPlayer = false;
    for (let at = 0; at < queue.length && seen.size < 5000; at++) {
      const node = queue[at];
      if (!node || typeof node !== 'object' || seen.has(node)) continue;
      seen.add(node);
      const component = node.component;
      if (component && !component.isDeactivated && !component.isUnmounted) {
        const name = component.type?.name || component.type?.__name;
        const feed = name === 'ProfileFeedPreviewCard' ? component.props?.obj : component.props?.feed;
        if ((name === 'FlowFeed' || name === 'VideoPlayer') && component.props?.active === true && visible(component.subTree?.el)) {
          hasPlayer = true;
          if (downloadable(feed) && visible(document.getElementById('flow-feed-' + feed.id))) candidates.set(feed.id, feed);
        }
        if ((name === 'ProfileFeedPreviewCard' || name === 'FinderFeedCard') && component.props?.mask !== true &&
          downloadable(feed) && renderedBounds(component.subTree?.el) && !cards.has(feed.id)) cards.set(feed.id, { feed, component });
        queue.push(component.subTree);
      }
      if (Array.isArray(node.children)) queue.push(...node.children);
    }
    // Exhaustion is ambiguous; never choose the first of several active feeds.
    if (seen.size >= 5000) return empty;
    if (hasPlayer) return { feed: candidates.size === 1 ? candidates.values().next().value : null, cards: [] };
    return { feed: null, cards: Array.from(cards.values()) };
  }
  function snapshot(feed) {
    const media = feed.objectDesc.media[0], part = {};
    for (const name of ['url', 'urlToken', 'decodeKey', 'videoPlayLen', 'width', 'height', 'fileSize', 'cdnFileSize', 'thumbUrl', 'coverUrl']) {
      if (media[name] !== undefined) part[name] = media[name];
    }
    const value = { id: feed.id, contact: { nickname: feed.contact?.nickname || '', username: feed.contact?.username || '' },
      objectDesc: { mediaType: 4, description: feed.objectDesc.description || '', media: [part] } };
    for (const name of ['likeCount', 'commentCount', 'favCount', 'forwardCount']) {
      if (feed[name] !== undefined) value[name] = feed[name];
    }
    return JSON.stringify(value);
  }
  function hidePanel() { panel?.remove(); panel = null; rows.clear(); }
  function request(feed) {
    const raw = snapshot(feed);
    feedbackID = feed.id; feedback = ''; pendingPage = pageKey();
    if (raw.length > 65536) { feedback = '数据过大，请在助手下载'; refresh(); return; }
    pending = instance + '-' + (++sequence);
    events.push({ request_id: pending, record_id: feed.id, raw }); refresh();
  }
  function renderPanel(cards) {
    if (!panel) {
      panel = document.createElement('section'); panel.id = 'wx-liteapp-download-list';
      panel.setAttribute('aria-label', '选择当前页已加载视频下载');
      panel.style.cssText = 'position:fixed;right:24px;bottom:136px;z-index:99998;width:min(330px,calc(100vw - 48px));max-height:55vh;overflow:auto;padding:12px;border-radius:12px;background:#202322;color:white;box-shadow:0 3px 18px #0006;font:14px system-ui;';
      const heading = document.createElement('div'); heading.textContent = '已加载视频 · 滚动页面可加载更多'; panel.appendChild(heading);
      const close = document.createElement('button'); close.type = 'button'; close.textContent = '关闭';
      close.onclick = event => { event.preventDefault(); event.stopPropagation(); hidePanel(); button.setAttribute('aria-expanded', 'false'); };
      panel.appendChild(close); document.body.appendChild(panel);
    }
    const ids = new Set(cards.map(card => card.feed.id));
    for (const [id, item] of rows) if (!ids.has(id)) { item.remove(); rows.delete(id); }
    for (const card of cards) {
      const { feed, component } = card, id = feed.id, selectedPage = pageKey();
      let item = rows.get(id);
      if (!item) {
        item = document.createElement('button'); item.type = 'button'; item.setAttribute('data-record-id', id);
        item.style.cssText = 'display:block;width:100%;margin-top:8px;padding:10px;border:1px solid #ffffff30;border-radius:8px;background:#ffffff0c;color:white;text-align:left;white-space:pre-line;overflow-wrap:anywhere;font:13px system-ui;cursor:pointer;';
        panel.appendChild(item); rows.set(id, item);
      }
      item.textContent = (feedbackID === id ? pending ? '下载中…' : feedback || '↓ 下载' : '↓ 下载') + ' · ' + (feed.contact?.nickname || '视频') + '\n' + (feed.objectDesc.description || '无标题视频').slice(0, 120);
      item.disabled = !!pending;
      item.onclick = event => {
        event.preventDefault(); event.stopPropagation();
        if (pending || !event.isTrusted || pageKey() !== selectedPage) return;
        const selected = selection().cards.find(candidate => candidate.feed.id === id && candidate.component === component);
        if (selected) request(selected.feed); else refresh();
      };
    }
  }
  function refresh() {
    if (pageKey() !== lastPage) { hidePanel(); feedback = ''; feedbackID = ''; lastPage = pageKey(); }
    const { feed, cards } = selection();
    if (feed || !cards.length) hidePanel();
    else if (panel) renderPanel(cards);
    button.disabled = !!pending || (!feed && !cards.length);
    button.textContent = pending ? '下载中…' : feed ? (feedbackID === feed.id && feedback) || '↓ 下载当前视频' : cards.length ? '↓ 选择视频下载（' + cards.length + '）' : '等待视频就绪';
    button.setAttribute('aria-label', feed ? '下载当前视频' : cards.length ? '选择视频下载' : '等待视频就绪');
    button.setAttribute('aria-expanded', String(!!panel));
    button.title = feed ? '下载：' + (feed.contact?.nickname || '') + ' / ' + (feed.objectDesc.description || '').slice(0, 100) : cards.length ? '选择当前页已加载的视频；滚动页面可加载更多' : '请停留在一个普通视频，等待加载完成';
    button.style.opacity = button.disabled ? '0.65' : '1';
  }
  function dispose() {
    root.clearTimeout(lease); hidePanel(); button?.remove(); button = null; events = []; pending = null;
    if (root[key] === api) delete root[key];
  }
  function tick(acknowledgements) {
    if (!supported()) { dispose(); return { version, mounted: false, events: [] }; }
    if (!button) {
      button = document.createElement('button'); button.id = 'wx-liteapp-download'; button.type = 'button';
      button.setAttribute('aria-label', '下载当前视频'); button.setAttribute('aria-live', 'polite');
      button.style.cssText = 'position:fixed;right:24px;bottom:86px;z-index:99997;border:1px solid rgba(255,255,255,.18);border-radius:18px;padding:9px 16px;background:#07a653;color:white;font:14px system-ui;cursor:pointer;box-shadow:0 2px 12px #0004;';
      button.onclick = event => {
        event.preventDefault(); event.stopPropagation();
        if (pending || !event.isTrusted) return;
        const { feed, cards } = selection();
        if (feed) request(feed);
        else if (cards.length) { if (panel) hidePanel(); else renderPanel(cards); refresh(); }
        else refresh();
      };
      document.body.appendChild(button);
    }
    const acknowledged = [];
    for (const ack of acknowledgements || []) {
      if (!pending || ack.request_id !== pending) continue;
      if (ack.state === 'accepted') { events = []; acknowledged.push(ack.request_id); }
      if (ack.state === 'completed' || ack.state === 'failed' || ack.state === 'busy') {
        acknowledged.push(ack.request_id);
        events = [];
        pending = null;
        feedback = pageKey() === pendingPage ? ack.state === 'completed' ? '✓ 已下载' : ack.state === 'busy' ? '助手忙，请重试' : '下载失败，点击重试' : '';
      }
    }
    refresh(); root.clearTimeout(lease); lease = root.setTimeout(dispose, 7000);
    const outgoing = events.slice();
    return { version, mounted: true, events: outgoing, acknowledged };
  }
  const api = { version, tick, dispose };
  root[key] = api;
})(globalThis);
