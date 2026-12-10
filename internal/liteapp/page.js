(function (root) {
  'use strict';
  const version = 12, key = '__wxChannelLiteAppPage';
  if (root[key]?.version === version) return;
  root[key]?.dispose();
  const document = root.document;
  const ui = root.__wxDownloadUI;
  const batch = root.__wxChannelLiteAppBatch;
  const commentControl = root.__wxChannelCreateCommentControl({selection,pageKey,snapshot});
  let button, label, status, lease, buttonMode, pending = null, pendingRecord, resolveDownload, sequence = 0, events = [], feedback = '', feedbackID = '', pendingPage = '', lastPage = '';
  const instance = Date.now().toString(36) + Math.random().toString(36).slice(2, 12);
  let menu, menuFeed = '', menuPage = '', pendingAction = '', pendingProgress = null;
  function supported() {
    const route = root.__wxChannelLiteAppRoute?.resolve(root.location);
    return !!route && ['home', 'feed', 'profile', 's', 'account/like'].includes(route.page) &&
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
    const mediaType = desc?.mediaType;
    if (typeof feed?.id !== 'string' || !/^[0-9]{1,32}$/.test(feed.id) || (mediaType !== 4 && mediaType !== 2) ||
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
        // A profile card owns a thumbnail preview, not the page's active player.
        // Its visual subtree also grows with every loaded grid item.
        if (name === 'ProfileFeedPreviewCard') continue;
        queue.push(component.subTree);
      }
      if (Array.isArray(node.children)) queue.push(...node.children);
    }
    // Exhaustion is ambiguous; never choose the first of several active feeds.
    if (seen.size >= 5000) return empty;
    if (hasPlayer) return { feed: candidates.size === 1 ? candidates.values().next().value : null, cards: [] };
    return { feed: null, cards: Array.from(cards.values()) };
  }
  function feedTitle(feed) {
    // Match WXU.format_feed's title cleanup before passing it to the backend.
    const title = document.createElement('template');
    title.innerHTML = feed.objectDesc.description || '';
    return (title.content?.textContent || title.textContent || title.innerText || '').trim();
  }
  function pageActivity(feed) {
    const route = root.__wxChannelLiteAppRoute?.resolve(root.location);
    if (!route || document.visibilityState !== 'visible' || (!feed && ['home','feed'].includes(route.page))) return null;
    return { record_id: feed?.id || '', title: feed ? feedTitle(feed).slice(0,300) : '',
      author: feed ? String(feed.contact?.nickname || '').slice(0,120) : '', source_url: route.url };
  }
  function snapshot(feed) {
    const mediaType = feed?.objectDesc?.mediaType === 2 ? 2 : 4;
    const rawMedia = Array.isArray(feed?.objectDesc?.media) ? feed.objectDesc.media : [];
    const pickMedia = (m) => {
      const item = {};
      for (const name of ['url', 'urlToken', 'decodeKey', 'videoPlayLen', 'width', 'height', 'fileSize', 'cdnFileSize', 'thumbUrl', 'coverUrl', 'fullUrl', 'fullURL', 'fullThumbUrl', 'fullWidth', 'fullHeight', 'fullFileSize', 'spec']) {
        if (m && m[name] !== undefined) item[name] = m[name];
      }
      item.thumbUrl = m?.thumbUrl || m?.coverUrl || feed.thumbUrl || feed.coverUrl || '';
      return item;
    };
    const mediaList = mediaType === 2 ? rawMedia.slice(0, 64).map(pickMedia) : [pickMedia(rawMedia[0] || {})];
    const contact = {
      nickname: feed.contact?.nickname || '',
      username: feed.contact?.username || '',
      headUrl: feed.contact?.headUrl || feed.contact?.head_url || '',
      signature: feed.contact?.signature || feed.contact?.desc || ''
    };
    if (feed.contact?.authInfo) contact.authInfo = feed.contact.authInfo;
    if (feed.contact?.authProfession) contact.authProfession = feed.contact.authProfession;
    if (feed.contact?.coverImgUrl || feed.contact?.cover_img_url) contact.coverImgUrl = feed.contact.coverImgUrl || feed.contact.cover_img_url;

    const objectDesc = { mediaType, description: feedTitle(feed), media: mediaList };
    if (feed.objectDesc?.extReading) objectDesc.extReading = feed.objectDesc.extReading;
    else if (feed.objectDesc?.ext_reading) objectDesc.extReading = feed.objectDesc.ext_reading;
    if (feed.objectDesc?.topic) objectDesc.topic = feed.objectDesc.topic;
    else if (feed.objectDesc?.topics) objectDesc.topic = feed.objectDesc.topics;
    if (feed.objectDesc?.audioInfo) objectDesc.audioInfo = feed.objectDesc.audioInfo;
    else if (feed.objectDesc?.audio_info) objectDesc.audioInfo = feed.objectDesc.audio_info;
    if (feed.objectDesc?.followPostInfo) objectDesc.followPostInfo = feed.objectDesc.followPostInfo;
    else if (feed.objectDesc?.follow_post_info) objectDesc.followPostInfo = feed.objectDesc.follow_post_info;

    const value = { id: feed.id, contact, objectDesc };
    for (const name of ['likeCount', 'commentCount', 'favCount', 'forwardCount', 'createtime']) {
      if (feed[name] !== undefined) value[name] = feed[name];
    }
    value.createtime = feed.createtime || feed.createTime || feed.create_time || 0;
    if (typeof feed.objectNonceId === 'string' && feed.objectNonceId.length <= 512) value.objectNonceId = feed.objectNonceId;
    return JSON.stringify(value);
  }
  function hidePanel() { batch?.dispose(); button?.setAttribute('aria-expanded','false'); }
  function cancelDownload() {
    if (pending) events = [{ request_id: pending, record_id: pendingRecord, raw: '', cancel: true }];
  }
  function hideMenu() { menu?.close(); menu = null; menuFeed = ''; }
  function showMenu(feed) {
    hideMenu();
    const selectedPage = pageKey(), selectedID = feed.id, details = batch.describe(snapshot(feed));
    const home = root.__wxChannelLiteAppRoute.resolve(root.location).page === 'home';
    const tabName = home ? document.querySelector('[role="tab"][aria-selected="true"]')?.textContent?.trim().slice(0,16) : '';
    const isPicture = feed.objectDesc?.mediaType === 2;
    let description = tabName ? '可下载当前' + tabName + (isPicture ? '图文' : '视频') : (isPicture ? '图文作品' : '');
    const musicInfo = feed.objectDesc?.followPostInfo?.musicInfo || feed.objectDesc?.follow_post_info?.music_info;
    const audio = feed.objectDesc?.audioInfo || feed.objectDesc?.audio_info;
    const song = musicInfo?.name || musicInfo?.songName || audio?.songName || audio?.song_name || audio?.name;
    if (song) description += (description ? ' · ' : '') + '🎵 音频: ' + String(song).slice(0, 24);
    menuFeed = selectedID; menuPage = selectedPage;
    function current() { const active = selection().feed; return pageKey() === selectedPage && active?.id === selectedID ? active : null; }
    function download(action, fileFormat = '') {
      const active = current();
      if (active && !pending) request(active, false, { action, file_format: fileFormat });
      else refresh();
    }
    menu = ui.showOptions({ ...details, anchor: button, trustedOnly: true,
      title: tabName ? tabName + ' 下载选项' : '下载选项', description,
      onVideo: spec => download('video', spec?.fileFormat || details.primaryFormat),
      onCover: () => download('cover'),
      onCopyVideoLink() {
        const active = current(); if (!active) return;
        const activeDetails = batch.describe(snapshot(active));
        const urlToCopy = (typeof root.__wx_channels_get_original_video_url__ === 'function' ? root.__wx_channels_get_original_video_url__(activeDetails.profile) : '') || activeDetails.profile?.url || '';
        if (urlToCopy) {
          ui.copyText(urlToCopy).then(() => {
            feedbackID = active.id; feedback = '✅ 视频链接已复制'; refresh();
          }).catch(() => {
            feedbackID = active.id; feedback = '❌ 复制失败'; refresh();
          });
        } else {
          feedbackID = active.id; feedback = '⚠️ 未找到视频链接'; refresh();
        }
      },
      onCopyPageLink() {
        const active = current(); if (!active) return;
        const activeDetails = batch.describe(snapshot(active));
        const pageUrl = ui.getVideoPageUrl(activeDetails.profile || active);
        if (pageUrl) {
          ui.copyText(pageUrl).then(() => {
            feedbackID = active.id; feedback = '✅ 页面链接已复制'; refresh();
          }).catch(() => {
            feedbackID = active.id; feedback = '❌ 复制失败'; refresh();
          });
        } else {
          feedbackID = active.id; feedback = '⚠️ 未找到页面链接'; refresh();
        }
      },
      onCopyLink() {
        const active = current(); if (!active) return;
        const activeDetails = batch.describe(snapshot(active));
        const urlToCopy = (typeof root.__wx_channels_get_original_video_url__ === 'function' ? root.__wx_channels_get_original_video_url__(activeDetails.profile) : '') || activeDetails.profile?.url || '';
        if (urlToCopy) {
          ui.copyText(urlToCopy).then(() => {
            feedbackID = active.id; feedback = '✅ 视频链接已复制'; refresh();
          }).catch(() => {
            feedbackID = active.id; feedback = '❌ 复制失败'; refresh();
          });
        } else {
          feedbackID = active.id; feedback = '⚠️ 未找到视频链接'; refresh();
        }
      },
      onExport() {
        const active = current(); if (!active) return;
        const url = URL.createObjectURL(new Blob([snapshot(active)], {type:'application/json'}));
        const link = document.createElement('a'); link.href = url; link.download = active.id + '_raw.json'; link.click(); URL.revokeObjectURL(url);
      },
      onClose() { button?.setAttribute('aria-expanded','false'); }
    });
    button.setAttribute('aria-expanded','true');
  }
  function request(feed, force = false, options = {}) {
    const raw = snapshot(feed);
    feedbackID = feed.id; feedback = ''; pendingPage = pageKey();
    if (raw.length > 65536) { feedback = '数据过大，请在助手下载'; refresh(); return Promise.resolve('failed'); }
    pending = instance + '-' + (++sequence);
    pendingRecord = feed.id;
    pendingProgress = null;
    pendingAction = options.action || 'video';
    const completion = new Promise(resolve => { resolveDownload = resolve; });
    events.push({ request_id: pending, record_id: feed.id, raw, source_url: root.__wxChannelLiteAppRoute.resolve(root.location).url, force_redownload: force, ...options }); refresh();
    return completion;
  }
  function renderPanel(cards) {
    const selectedPage = pageKey();
    batch.show(cards, {
      prepare(selected) {
        const current = selection().cards;
        return selected.map(video => {
          const card = current.find(card => card.feed.id === video.id && card.component === video.__component);
          if (!card || selectedPage !== pageKey()) throw new Error('页面列表已变化，请重新打开列表后选择视频');
          return JSON.parse(snapshot(card.feed));
        });
      },
      download: request, cancel: cancelDownload, snapshot,
      current: () => supported() && pageKey() === selectedPage,
      closed: () => { button?.setAttribute('aria-expanded', 'false'); button?.focus(); }
    }, selectedPage);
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
    if (menu?.visible && (menuPage !== pageKey() || feed?.id !== menuFeed)) hideMenu();
    if (feed || !cards.length) hidePanel();
    else batch.sync(cards, pageKey());
    button.disabled = (!!pending && !batch.downloading) || (!feed && !cards.length);
    let message = pending ? pendingAction === 'cover' ? '封面下载中…' : '下载中…' : feed && feedbackID === feed.id ? feedback : '';
    if (pending && pendingProgress && pendingPage === pageKey() && feed?.id === pendingRecord) {
      message = (pendingAction === 'cover' ? '封面下载中 ' : '下载中 ') + ui.progressText(pendingProgress);
      if (pendingProgress.total > 0 && pendingProgress.percentage >= 100) message += '，处理中…';
    }
    label.textContent = message || (cards.length ? '批量下载（' + cards.length + '）' : feed ? '下载当前视频' : '等待视频就绪');
    status.textContent = message;
    placeButton(!feed && (cards.length > 0 || /\/(profile|account\/like)$/.test(root.location.pathname)));
    button.setAttribute('aria-label', label.textContent);
    button.setAttribute('aria-expanded', String(batch.visible || !!menu?.visible));
    button.title = message || (feed ? '下载：' + (feed.contact?.nickname || '') + ' / ' + (feed.objectDesc.description || '').slice(0, 100) : cards.length ? '选择当前页已加载的视频；滚动页面可加载更多' : '请停留在一个普通视频，等待加载完成');
    button.style.opacity = button.disabled ? '0.65' : '1';
    return { feed, cards };
  }
  function dispose() {
    commentControl.dispose();
    root.clearTimeout(lease); hideMenu(); hidePanel(); button?.remove(); button = null; buttonMode = undefined; events = []; pending = null; pendingProgress = null;
    resolveDownload?.('cancelled'); resolveDownload = null;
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
        if ((pending && !batch.downloading) || !event.isTrusted) return;
        const { feed, cards } = selection();
        if (feed) { if (!pending && !batch.downloading) { if (menu?.visible) hideMenu(); else showMenu(feed); } }
        else if (cards.length) { if (batch.visible) batch.hide(); else renderPanel(cards); refresh(); }
        else refresh();
      };
      document.body.appendChild(button);
    }
    const acknowledged = [];
    for (const ack of acknowledgements || []) {
      if (!pending || ack.request_id !== pending) continue;
      if (ack.state === 'progress' && ui.progressText(ack.progress)) {
        if (!events[0]?.cancel) events = [];
        acknowledged.push(ack.request_id);
        pendingProgress = ack.progress;
        if (pendingPage === pageKey()) batch.progress(ack.progress);
      }
      if (ack.state === 'accepted') { if (!events[0]?.cancel) events = []; acknowledged.push(ack.request_id); }
      if (ack.state === 'completed' || ack.state === 'failed' || ack.state === 'busy' || ack.state === 'cancelled') {
        acknowledged.push(ack.request_id);
        events = [];
        pending = null;
        pendingProgress = null;
        feedback = pageKey() === pendingPage ? ack.state === 'completed' ? pendingAction === 'cover' ? '✓ 封面已下载' : '✓ 已下载' : ack.state === 'cancelled' ? '已取消' : ack.state === 'busy' ? '助手忙，请重试' : '下载失败，点击重试' : '';
        const complete = resolveDownload; resolveDownload = null; complete?.(ack.state);
      }
    }
    const current = refresh(); root.clearTimeout(lease); lease = root.setTimeout(dispose, 7000);
    const outgoing = events.slice();
    const comments = commentControl.tick(acknowledgements);
    return { version, mounted: true, activity: pageActivity(current.feed), events: [...outgoing,...comments.events], acknowledged: [...acknowledged,...comments.acknowledged] };
  }
  const api = { version, tick, dispose };
  root[key] = api;
})(globalThis);
