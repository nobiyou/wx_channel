(function (root) {
  'use strict';
  const version = 1, key = '__wxChannelLiteAppPage';
  if (root[key]?.version === version) return;
  root[key]?.dispose();
  const document = root.document;
  const base = '/a/finder/wxalite28e098851253e34f4777f7ca024236fd';
  let button, lease, pending = null, sequence = 0, events = [], feedback = '', lastID = '';
  const instance = Date.now().toString(36) + Math.random().toString(36).slice(2, 12);
  function supported() {
    return root.location.origin === 'https://liteapp.weixin.qq.com' &&
      root.location.pathname.startsWith(base + '/') && !!document.getElementById('app')?._vnode;
  }
  function visible(element) {
    if (!element?.isConnected || typeof element.getBoundingClientRect !== 'function') return false;
    const rect = element.getBoundingClientRect(), style = root.getComputedStyle(element);
    return style.display !== 'none' && style.visibility !== 'hidden' && rect.width > 0 && rect.height > 0 &&
      rect.bottom > 0 && rect.right > 0 && rect.top < root.innerHeight && rect.left < root.innerWidth;
  }
  function current() {
    if (!supported() || document.visibilityState !== 'visible') return null;
    const candidates = new Map(), seen = new Set(), queue = [document.getElementById('app')._vnode];
    for (let at = 0; at < queue.length && seen.size < 5000; at++) {
      const node = queue[at];
      if (!node || typeof node !== 'object' || seen.has(node)) continue;
      seen.add(node);
      const component = node.component;
      if (component && !component.isDeactivated && !component.isUnmounted) {
        const name = component.type?.name || component.type?.__name;
        const feed = component.props?.feed;
        if ((name === 'FlowFeed' || name === 'VideoPlayer') && component.props?.active === true &&
          typeof feed?.id === 'string' && /^[0-9]{1,32}$/.test(feed.id) &&
          visible(component.subTree?.el) && visible(document.getElementById('flow-feed-' + feed.id))) candidates.set(feed.id, feed);
        queue.push(component.subTree);
      }
      if (Array.isArray(node.children)) queue.push(...node.children);
    }
    // Exhaustion is ambiguous; never choose the first of several active feeds.
    if (seen.size >= 5000 || candidates.size !== 1) return null;
    const feed = candidates.values().next().value, desc = feed.objectDesc, media = desc?.media?.[0];
    if (desc?.mediaType !== 4 || !media || typeof media.url !== 'string' || media.url.length > 16384 ||
      (media.decodeKey && typeof media.decodeKey !== 'string')) return null;
    try { if (!['http:', 'https:'].includes(new URL(media.url).protocol)) return null; } catch (_) { return null; }
    return feed;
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
  function refresh() {
    const feed = current();
    if (feed?.id !== lastID) { feedback = ''; lastID = feed?.id || ''; }
    button.disabled = !!pending || !feed;
    button.textContent = pending ? '下载中…' : feedback || (feed ? '↓ 下载当前视频' : '等待视频就绪');
    button.title = feed ? '下载：' + (feed.contact?.nickname || '') + ' / ' + (feed.objectDesc.description || '').slice(0, 100) : '请停留在一个普通视频，等待加载完成';
    button.style.opacity = button.disabled ? '0.65' : '1';
  }
  function dispose() {
    root.clearTimeout(lease); button?.remove(); button = null; events = []; pending = null;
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
        const feed = current();
        if (!feed) { refresh(); return; }
        const raw = snapshot(feed);
        if (raw.length > 65536) { feedback = '数据过大，请在助手下载'; refresh(); return; }
        pending = instance + '-' + (++sequence);
        events.push({ request_id: pending, record_id: feed.id, raw }); refresh();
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
        feedback = ack.state === 'completed' ? '✓ 已下载' : ack.state === 'busy' ? '助手忙，请重试' : '下载失败，点击重试';
      }
    }
    refresh(); root.clearTimeout(lease); lease = root.setTimeout(dispose, 7000);
    const outgoing = events.slice();
    return { version, mounted: true, events: outgoing, acknowledged };
  }
  const api = { version, tick, dispose };
  root[key] = api;
})(globalThis);
