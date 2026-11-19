(function (root) {
  'use strict';
  const version = 3, key = '__wxChannelLiteAppPage';
  if (root[key]?.version === version) return;
  root[key]?.dispose();
  const document = root.document;
  const ui = root.__wxDownloadUI;
  const base = '/a/finder/wxalite28e098851253e34f4777f7ca024236fd';
  let button, label, status, panel, list, count, lease, buttonMode, pending = null, sequence = 0, events = [], feedback = '', feedbackID = '', pendingPage = '', lastPage = '';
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
  function hidePanel() { panel?.remove(); panel = list = count = null; rows.clear(); button?.setAttribute('aria-expanded','false'); }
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
      panel.style.cssText = ui.listStyle;
      const heading = document.createElement('div'); heading.style.cssText = 'display:flex;align-items:center;justify-content:space-between;padding:16px 20px;border-bottom:1px solid rgba(255,255,255,0.08);';
      const title = document.createElement('span'); title.textContent = '视频列表'; title.style.cssText = 'font-size:15px;font-weight:500;color:#fff;'; heading.appendChild(title);
      const close = document.createElement('button'); close.type = 'button'; close.textContent = '×'; close.setAttribute('aria-label','关闭视频列表');
      close.style.cssText = 'background:transparent;border:0;color:#999;font-size:20px;cursor:pointer;padding:0 4px;';
      close.onclick = event => { event.preventDefault(); event.stopPropagation(); hidePanel(); button.focus(); };
      heading.appendChild(close); panel.appendChild(heading);
      count = document.createElement('div'); count.style.cssText = 'padding:12px 20px;color:#999;font-size:12px;'; panel.appendChild(count);
      list = document.createElement('div'); list.style.cssText = 'display:flex;flex-direction:column;gap:8px;padding:0 20px 16px;overflow:auto;max-height:calc(80vh - 110px);'; panel.appendChild(list);
      panel.onkeydown = event => { if(event.key === 'Escape') { event.stopPropagation(); hidePanel(); button.focus(); } };
      document.body.appendChild(panel); close.focus();
    }
    count.textContent = '已加载 ' + cards.length + ' 个视频 · 滚动页面可加载更多';
    const ids = new Set(cards.map(card => card.feed.id));
    for (const [id, item] of rows) if (!ids.has(id)) { item.remove(); rows.delete(id); }
    for (const card of cards) {
      const { feed, component } = card, id = feed.id, selectedPage = pageKey();
      let item = rows.get(id);
      if (!item) {
        item = document.createElement('button'); item.type = 'button'; item.setAttribute('data-record-id', id);
        item.style.cssText = ui.rowStyle + 'width:100%;border:0;color:inherit;text-align:left;white-space:pre-line;overflow-wrap:anywhere;font-family:inherit;font-size:13px;';
        list.appendChild(item); rows.set(id, item);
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
  function placeButton(isList) {
    const collection = root.location.pathname.endsWith('/account/like');
    const actions = isList && (collection ? document.querySelector('[class*="sub-tab"]')?.parentElement : document.querySelector('.profile-info .opr-area'));
    const toolbar = !isList && root.location.pathname.endsWith('/feed') && document.querySelector('.home-header .pointer-events-auto.flex-initial.flex-shrink-0.pl-4 .flex.items-center');
    if(buttonMode !== isList) {
      buttonMode=isList;
      button.innerHTML = ui.icon(isList ? 16 : 20, isList ? 'h-4 w-4 flex-shrink-0' : 'h-full w-full wx-home-download-icon');
      button.appendChild(label); button.appendChild(status);
    }
    if(actions) {
      button.className = collection ? 'wx-like-download-btn flex cursor-pointer items-center justify-center border-0 border-b-2 border-solid pb-0.5 pt-[5px] text-sm' : 'weui-btn_default relative flex h-7 flex-shrink-0 cursor-pointer items-center justify-center rounded-md text-sm';
      button.style.cssText = collection ? 'display:inline-flex;align-items:center;gap:4px;margin-left:8px;background:transparent;color:inherit;border-color:transparent;flex-shrink:0;' : 'display:inline-flex;align-items:center;justify-content:center;gap:4px;min-width:96px;height:28px;padding:0 8px;margin-left:8px;border:0;border-radius:6px;background:rgba(255,255,255,0.1);color:inherit;font-size:14px;cursor:pointer;';
      if(button.parentElement !== actions) actions.appendChild(button);
      label.style.cssText = 'white-space:nowrap;';
    } else {
      button.className = 'relative h-5 w-5 flex-initial flex-shrink-0 cursor-pointer';
      button.style.cssText = (toolbar ? ui.toolbarIconStyle : ui.homeIconStyle) + ';border:0;padding:0;background:transparent;width:20px;height:20px;pointer-events:auto;overflow:visible;';
      const parent = toolbar || document.body;
      if(button.parentElement !== parent) parent.insertBefore(button,toolbar?.firstChild || null);
      if(!toolbar) ui.positionHome(button,root);
      label.style.cssText = 'position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap;';
    }
    status.style.cssText = 'position:absolute;right:0;top:28px;white-space:nowrap;border-radius:4px;padding:4px 8px;background:#2b2b2b;color:#e5e5e5;font:12px system-ui;';
    status.style.display = isList || !status.textContent ? 'none' : 'block';
  }
  function refresh() {
    if (pageKey() !== lastPage) { hidePanel(); feedback = ''; feedbackID = ''; lastPage = pageKey(); }
    const { feed, cards } = selection();
    if (feed || !cards.length) hidePanel();
    else if (panel) renderPanel(cards);
    button.disabled = !!pending || (!feed && !cards.length);
    const message = pending ? '下载中…' : feed && feedbackID === feed.id ? feedback : '';
    label.textContent = message || (cards.length ? '批量下载（' + cards.length + '）' : feed ? '下载当前视频' : '等待视频就绪');
    status.textContent = message;
    placeButton(!feed && (cards.length > 0 || /\/(profile|account\/like)$/.test(root.location.pathname)));
    button.setAttribute('aria-label', label.textContent);
    button.setAttribute('aria-expanded', String(!!panel));
    button.title = message || (feed ? '下载：' + (feed.contact?.nickname || '') + ' / ' + (feed.objectDesc.description || '').slice(0, 100) : cards.length ? '选择当前页已加载的视频；滚动页面可加载更多' : '请停留在一个普通视频，等待加载完成');
    button.style.opacity = button.disabled ? '0.65' : '1';
  }
  function dispose() {
    root.clearTimeout(lease); hidePanel(); button?.remove(); button = null; buttonMode = undefined; events = []; pending = null;
    if (root[key] === api) delete root[key];
  }
  function tick(acknowledgements) {
    if (!supported()) { dispose(); return { version, mounted: false, events: [] }; }
    if (!button) {
      button = document.createElement('button'); button.id = 'wx-liteapp-download'; button.type = 'button';
      label = document.createElement('span'); status = document.createElement('span');
      button.setAttribute('aria-label', '下载当前视频'); button.setAttribute('aria-live', 'polite');
      button.onmouseenter = () => { if(!button.disabled && !buttonMode) button.style.color = 'rgba(255,255,255,0.84)'; };
      button.onmouseleave = () => { button.style.color = buttonMode ? 'inherit' : 'rgba(255,255,255,0.5)'; };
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
