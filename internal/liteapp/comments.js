(function (root) {
  'use strict';
  root.__wxChannelCreateCommentControl = function (callbacks) {
    const document = root.document, ui = root.__wxDownloadUI;
    const instance = 'comments-' + Date.now().toString(36) + Math.random().toString(36).slice(2,10);
    let button, status, pending, target, targetPage, events = [], feedback = '', feedbackID = '', sequence = 0;
    function refresh() {
      const route = root.__wxChannelLiteAppRoute?.resolve(root.location), feed = callbacks.selection().feed;
      const toolbar = route?.page === 'feed' && document.visibilityState === 'visible' &&
        document.querySelector('.home-header .pointer-events-auto.flex-initial.flex-shrink-0.pl-4 .flex.items-center');
      if (!toolbar || !feed) { button?.remove(); button = null; return; }
      if (!button) {
        button = document.createElement('button'); button.id = 'wx-feed-comment-icon'; button.type = 'button';
        button.className = 'relative h-5 w-5 flex-initial flex-shrink-0 cursor-pointer';
        button.style.cssText = ui.toolbarIconStyle + ';position:relative;border:0;padding:0;background:transparent;width:20px;height:20px;overflow:visible;';
        button.innerHTML = '<svg class="h-full w-full" xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 24 24" fill="none"><path d="M6.85 18.825L3 20.1l1.275-3.85A7.95 7.95 0 0 1 4 14.15c0-4.28 3.57-7.75 8-7.75s8 3.47 8 7.75-3.57 7.75-8 7.75c-.73 0-1.44-.1-2.1-.3a8.23 8.23 0 0 1-3.05-1.775Z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"></path></svg>';
        status = document.createElement('span'); status.setAttribute('role','status');
        status.style.cssText = 'position:absolute;right:0;top:56px;white-space:nowrap;padding:4px 8px;border-radius:4px;background:#2b2b2b;color:#e5e5e5;font:12px system-ui;';
        button.appendChild(status);
        button.onmouseenter = () => { button.style.color = 'rgba(255,255,255,0.82)'; };
        button.onmouseleave = () => { button.style.color = 'rgba(255,255,255,0.5)'; };
        button.onclick = event => {
          event.preventDefault(); event.stopPropagation();
          const active = callbacks.selection().feed;
          if (!event.isTrusted || pending || !active || !nonce(active) || root.__wxChannelLiteAppRoute?.resolve(root.location)?.page !== 'feed') return;
          const raw = callbacks.snapshot(active);
          if (raw.length > 65536) { feedbackID = active.id; feedback = '数据过大，无法获取评论'; refresh(); return; }
          pending = instance + '-' + (++sequence); target = active.id; targetPage = callbacks.pageKey(); feedback = '';
          events = [{ request_id: pending, record_id: target, action: 'comments', raw, source_url: root.__wxChannelLiteAppRoute.resolve(root.location).url }];
          refresh();
        };
      }
      if (button.parentElement !== toolbar) toolbar.insertBefore(button,toolbar.firstChild);
      const message = pending && feed.id === target ? '评论导出中…' : feedbackID === feed.id ? feedback : '';
      button.disabled = !!pending || !nonce(feed);
      button.title = message || (nonce(feed) ? '获取评论' : '缺少当前视频信息，暂时无法获取评论');
      button.setAttribute('aria-label',button.title); button.setAttribute('aria-busy',String(!!pending));
      button.style.opacity = button.disabled ? '0.65' : '1';
      status.textContent = message; status.style.display = message ? 'block' : 'none';
    }
    function nonce(feed) { return typeof feed.objectNonceId === 'string' && feed.objectNonceId.length > 0 && feed.objectNonceId.length <= 512; }
    function tick(acks) {
      const acknowledged = [];
      for (const ack of acks || []) {
        if (!pending || ack.request_id !== pending) continue;
        if (ack.state === 'accepted') { events = []; acknowledged.push(pending); }
        if (['completed','failed','busy','cancelled'].includes(ack.state)) {
          acknowledged.push(pending); events = []; pending = null;
          feedbackID = target;
          feedback = callbacks.pageKey() === targetPage ? ack.state === 'completed' ? '✓ 评论已保存' : ack.state === 'busy' ? '助手忙，点击重试' : ack.state === 'cancelled' ? '已取消' : '评论导出失败，点击重试' : '';
        }
      }
      refresh(); return { events: events.slice(), acknowledged };
    }
    function dispose() { button?.remove(); button = null; events = []; pending = null; }
    return { tick, dispose };
  };
})(globalThis);
