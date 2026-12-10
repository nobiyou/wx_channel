/**
 * @file Feed页面功能模块 - 视频详情页下载按钮注入
 */
console.log('[feed.js] 加载Feed页面模块');

// ==================== Feed页面下载按钮注入 ====================

function __build_feed_header_icon(id, title, svgMarkup) {
  var wrapper = document.createElement('div');
  wrapper.id = id;
  wrapper.className = 'relative h-5 w-5 flex-initial flex-shrink-0 cursor-pointer';
  wrapper.title = title;
  wrapper.style.cssText = __wxDownloadUI.toolbarIconStyle;
  wrapper.innerHTML = svgMarkup;
  wrapper.onmouseenter = function () {
    wrapper.style.color = 'rgba(255,255,255,0.82)';
  };
  wrapper.onmouseleave = function () {
    wrapper.style.color = 'rgba(255,255,255,0.5)';
  };
  return wrapper;
}

function __get_visible_feed_op_items() {
  var selectors = [
    '.op-item',
    '[class*="op-item"]',
    '.op-list > div',
    '.action-list > div'
  ];
  for (var i = 0; i < selectors.length; i++) {
    var nodes = Array.prototype.slice.call(document.querySelectorAll(selectors[i])).filter(function (node) {
      return node && node.offsetParent !== null;
    });
    if (nodes.length >= 3) return nodes;
  }
  return [];
}

async function __wait_for_feed_comment_export__(jobId, headers) {
  var deadline = Date.now() + 30 * 60 * 1000;
  var lastProgress = '';

  while (Date.now() < deadline) {
    await new Promise(function (resolve) { setTimeout(resolve, 1000); });
    var statusResponse = await fetch('/api/channels/feed/comment/export/status?job_id=' + encodeURIComponent(jobId), {
      method: 'GET',
      headers: headers
    });
    var statusResult = await statusResponse.json().catch(function () { return null; });
    if (!statusResponse.ok || !statusResult || statusResult.code !== 0 || !statusResult.data) {
      throw new Error((statusResult && statusResult.message) || ('HTTP ' + statusResponse.status));
    }

    var job = statusResult.data;
    if (job.status === 'succeeded') {
      return job.result;
    }
    if (job.status === 'failed') {
      throw new Error(job.error || '评论导出失败');
    }

    var progress = job.progress || {};
    var progressText = [job.status, progress.top_level_count || 0, progress.reply_count || 0].join(':');
    if (progressText !== lastProgress) {
      lastProgress = progressText;
      __wx_log({ level: 'debug', msg: '💬 评论导出进行中：一级' + (progress.top_level_count || 0) + '，回复' + (progress.reply_count || 0) });
    }
  }

  throw new Error('评论导出任务超过 30 分钟仍未完成');
}

async function __fetch_feed_comments__() {
  var refreshLockKey = 'feed-comment-export';
  if (window.__wx_keep_alive && typeof window.__wx_keep_alive.lockRefresh === 'function') {
    window.__wx_keep_alive.lockRefresh(refreshLockKey, '评论导出进行中');
  }

  var profile = __sync_feed_profile_with_runtime(false);

  if (!profile || !profile.id) {
    if (window.__wx_keep_alive && typeof window.__wx_keep_alive.unlockRefresh === 'function') {
      window.__wx_keep_alive.unlockRefresh(refreshLockKey);
    }
    __wx_log({ level: 'error', msg: '❌ 当前视频信息未就绪，无法获取评论' });
    return;
  }

  var nonceId = profile.nonce_id || profile.nonceId || profile.objectNonceId || '';
  if (!nonceId && profile.objectNonceId) {
    nonceId = profile.objectNonceId;
  }

  if (!nonceId) {
    if (window.__wx_keep_alive && typeof window.__wx_keep_alive.unlockRefresh === 'function') {
      window.__wx_keep_alive.unlockRefresh(refreshLockKey);
    }
    __wx_log({ level: 'error', msg: '❌ 缺少 nonce_id，无法获取评论列表' });
    return;
  }

  var headers = { 'Content-Type': 'application/json' };
  if (window.__WX_LOCAL_TOKEN__) {
    headers['X-Local-Auth'] = window.__WX_LOCAL_TOKEN__;
  }

  __wx_log({ msg: '💬 正在获取评论并保存...' });
  try {
    var response = await fetch('/api/channels/feed/comment/export', {
      method: 'POST',
      headers: headers,
      body: JSON.stringify({
        object_id: profile.id,
        nonce_id: nonceId,
        title: profile.description || profile.title || '',
        author: (profile.contact && (profile.contact.nickname || profile.contact.username)) || profile.nickname || ''
      })
    });
    var result = await response.json().catch(function () { return null; });

    if (!response.ok) {
      var httpMessage = (result && result.message) ? result.message : ('HTTP ' + response.status);
      __wx_log({ level: 'error', msg: '❌ 获取评论列表失败：' + httpMessage });
      return;
    }

    if (!result || result.code !== 0 || !result.data) {
      __wx_log({ level: 'error', msg: '❌ 获取评论列表失败' + (result && result.message ? '：' + result.message : '') });
      return;
    }

    try {
      var exported = result.data;
      if (exported.job_id) {
        __wx_log({ level: 'info', msg: '💬 评论导出任务已创建，正在后台获取...' });
        exported = await __wait_for_feed_comment_export__(exported.job_id, headers);
      }
      var total = exported.total_count || 0;
      var reported = exported.reported_count || total;
      var topLevel = exported.top_level_count || 0;
      var replies = exported.reply_count || 0;
      __wx_log({ msg: '💬 评论导出成功：一级' + topLevel + '，回复' + replies + '，合计' + total + '/' + reported });
      if (exported.relative_path) {
        __wx_log({ msg: '💾 已保存：' + exported.relative_path });
      }
      window.__wx_channels_last_comment_list__ = exported;
    } catch (postProcessErr) {
      console.error('[feed.js] 评论导出成功，但前端结果处理失败:', postProcessErr);
      __wx_log({ msg: '💬 评论已导出成功，但前端状态更新失败' });
    }
  } catch (err) {
    console.error('[feed.js] 评论导出请求失败:', err);
    __wx_log({ level: 'error', msg: '❌ 获取评论列表失败<' + (err && err.message ? err.message : err) + '>' });
  } finally {
    if (window.__wx_keep_alive && typeof window.__wx_keep_alive.unlockRefresh === 'function') {
      window.__wx_keep_alive.unlockRefresh(refreshLockKey);
    }
  }
}

var __wx_feed_runtime_state = {
  activeFeedId: '',
  monitorStarted: false
};

function __get_active_feed_element() {
  var feedNodes = document.querySelectorAll('[id^="flow-feed-"]');
  if (!feedNodes || feedNodes.length === 0) return null;

  var viewportTop = 0;
  var viewportBottom = window.innerHeight || document.documentElement.clientHeight || 0;
  var viewportRight = window.innerWidth || document.documentElement.clientWidth || 0;
  var bestNode = null;
  var bestScore = -1;

  for (var i = 0; i < feedNodes.length; i++) {
    var node = feedNodes[i];
    if (!node || !node.getBoundingClientRect) continue;
    var rect = node.getBoundingClientRect();
    var visibleHeight = Math.min(rect.bottom, viewportBottom) - Math.max(rect.top, viewportTop);
    var visibleWidth = Math.min(rect.right, viewportRight) - Math.max(rect.left, 0);
    var score = Math.max(0, visibleHeight) * Math.max(0, visibleWidth);
    if (score > bestScore) {
      bestScore = score;
      bestNode = node;
    }
  }

  return bestNode;
}

function __get_active_feed_id() {
  var node = __get_active_feed_element();
  if (!node || !node.id) return '';
  return node.id.replace(/^flow-feed-/, '');
}

function __is_feed_candidate(obj) {
  return !!(obj &&
    typeof obj === 'object' &&
    obj.objectDesc &&
    obj.objectDesc.media &&
    obj.objectDesc.media[0] &&
    (obj.objectDesc.mediaType === 4 || obj.objectDesc.mediaType === 2));
}

function __search_feed_candidate(root, activeFeedId, maxDepth, maxKeys) {
  var visited = [];

  function seen(obj) {
    for (var i = 0; i < visited.length; i++) {
      if (visited[i] === obj) return true;
    }
    visited.push(obj);
    return false;
  }

  function isCandidateMatch(candidate) {
    if (!candidate) return false;
    if (!activeFeedId) return true;
    var candidateId = candidate.id || candidate.objectId || candidate.objectNonceId || '';
    return String(candidateId) === String(activeFeedId);
  }

  function walk(obj, depth) {
    if (!obj || typeof obj !== 'object') return null;
    if (seen(obj)) return null;
    if (__is_feed_candidate(obj) && isCandidateMatch(obj)) {
      return obj;
    }
    if (depth >= maxDepth) return null;

    if (Array.isArray(obj)) {
      for (var ai = 0; ai < obj.length && ai < maxKeys; ai++) {
        var arrayMatch = walk(obj[ai], depth + 1);
        if (arrayMatch) return arrayMatch;
      }
      return null;
    }

    var keys = [];
    try {
      keys = Object.keys(obj);
    } catch (e) {
      return null;
    }

    for (var i = 0; i < keys.length && i < maxKeys; i++) {
      var key = keys[i];
      if (key === 'parent' || key === 'appContext' || key === 'provides' || key === 'deps') continue;

      var value = null;
      try {
        value = obj[key];
      } catch (e) {
        continue;
      }

      if (!value || (typeof value !== 'object' && !Array.isArray(value))) continue;

      var nestedMatch = walk(value, depth + 1);
      if (nestedMatch) return nestedMatch;
    }

    return null;
  }

  return walk(root, 0);
}

function __get_feed_runtime_roots() {
  var roots = [];
  var activeFeedNode = __get_active_feed_element();
  var app = document.getElementById('app') || document.querySelector('[data-v-app]');

  function push(root) {
    if (root) roots.push(root);
  }

  push(activeFeedNode);
  push(activeFeedNode && activeFeedNode.__vueParentComponent);
  push(activeFeedNode && activeFeedNode.__vnode);
  push(activeFeedNode && activeFeedNode._vnode);

  if (app) {
    push(app.__vue_app__);
    push(app.__vueParentComponent);
    push(app.__vnode);
    push(app._vnode);
  }

  try {
    var appInstance = app && (app.__vue_app__ || (app.__vueParentComponent && app.__vueParentComponent.appContext && app.__vueParentComponent.appContext.app));
    var appContext = appInstance && (appInstance._context || appInstance.context);
    var globalProperties = appContext && appContext.config && appContext.config.globalProperties;
    var pinia = globalProperties && globalProperties.$pinia;

    push(appContext);
    push(globalProperties);
    push(pinia);

    if (pinia && pinia._s && typeof pinia._s.forEach === 'function') {
      pinia._s.forEach(function (store) {
        push(store);
        push(store.$state);
      });
    }
  } catch (e) {
    console.warn('[feed.js] 获取 feed runtime roots 失败:', e);
  }

  return roots;
}

function __locate_current_feed_runtime() {
  var activeFeedId = __get_active_feed_id();
  var roots = __get_feed_runtime_roots();

  for (var i = 0; i < roots.length; i++) {
    var match = __search_feed_candidate(roots[i], activeFeedId, 6, 40);
    if (match) return match;
  }

  return null;
}

function __extract_profile_from_feed_dom_fallback(activeFeedId) {
  var feedNode = __get_active_feed_element();
  if (!feedNode) return null;

  var descriptionNode = feedNode.querySelector('.content .ctn, .collapsed-text .ctn, .compute-node');
  var authorNode = document.querySelector('.avatar-nickname .nickname, .author-name, .account-info .nickname');
  var avatarNode = document.querySelector('.account-info img, .avatar-wrapper img, .author-info img');
  var posterNode = feedNode.querySelector('.vjs-poster');
  var mediaNode = feedNode.querySelector('.feed-video video, video');
  var counts = document.querySelectorAll('.op-item .op-text, .op-item .count');

  var thumbUrl = '';
  if (posterNode && posterNode.style && posterNode.style.backgroundImage) {
    var matched = posterNode.style.backgroundImage.match(/url\(["']?(.*?)["']?\)/);
    if (matched && matched[1]) thumbUrl = matched[1];
  }

  var mediaUrl = mediaNode ? (mediaNode.currentSrc || mediaNode.src || '') : '';
  if (mediaUrl && String(mediaUrl).indexOf('blob:') === 0) mediaUrl = '';

  return {
    id: activeFeedId || (feedNode.id || '').replace(/^flow-feed-/, ''),
    type: 'media',
    title: descriptionNode ? descriptionNode.textContent.trim() : '',
    nickname: authorNode ? authorNode.textContent.trim() : '',
    contact: {
      nickname: authorNode ? authorNode.textContent.trim() : '',
      avatar_url: avatarNode ? avatarNode.src : ''
    },
    thumbUrl: thumbUrl,
    coverUrl: thumbUrl,
    url: mediaUrl,
    spec: [],
    metricsSource: 'wechat_dom',
    metricsObservedAt: new Date().toISOString(),
    playCount: null,
    readCount: null,
    likeCount: WXU.parse_dom_metric_count(counts[0] && counts[0].textContent),
    forwardCount: WXU.parse_dom_metric_count(counts[1] && counts[1].textContent),
    favCount: WXU.parse_dom_metric_count(counts[2] && counts[2].textContent),
    commentCount: WXU.parse_dom_metric_count(counts[3] && counts[3].textContent)
  };
}

function __remember_current_feed(feed, reason) {
  if (!feed || typeof WXU === 'undefined' || !WXU.format_feed) return null;

  var profile = WXU.format_feed(feed);
  if (!profile) return null;

  var prevProfile = window.__wx_channels_store__ && window.__wx_channels_store__.profile;
  var prevId = prevProfile && prevProfile.id ? String(prevProfile.id) : '';
  var nextId = profile.id ? String(profile.id) : '';

  if (typeof WXU.set_feed === 'function' && prevId !== nextId) {
    WXU.set_feed(feed);
  } else if (window.__wx_channels_store__) {
    window.__wx_channels_store__.profile = profile;
  }

  __wx_feed_runtime_state.activeFeedId = nextId || __get_active_feed_id();
  if (reason) {
    console.log('[feed.js] 已同步当前视频:', reason, profile.id, profile.title);
  }
  return profile;
}

function __sync_feed_profile_with_runtime(forceLog) {
  var runtimeFeed = __locate_current_feed_runtime();
  if (runtimeFeed) {
    return __remember_current_feed(runtimeFeed, forceLog ? 'runtime' : '');
  }

  var fallback = __extract_profile_from_feed_dom_fallback(__get_active_feed_id());
  if (fallback && fallback.url && window.__wx_channels_store__) {
    window.__wx_channels_store__.profile = fallback;
    __wx_feed_runtime_state.activeFeedId = fallback.id || __get_active_feed_id();
    if (forceLog) {
      console.log('[feed.js] 已使用 DOM fallback 同步当前视频:', fallback.id, fallback.title);
    }
    return fallback;
  }

  return window.__wx_channels_store__ && window.__wx_channels_store__.profile;
}

function __resolve_current_feed_profile(retryCount, intervalMs) {
  retryCount = typeof retryCount === 'number' ? retryCount : 6;
  intervalMs = typeof intervalMs === 'number' ? intervalMs : 220;

  return new Promise(function (resolve) {
    var attempts = 0;

    function tryResolve() {
      attempts += 1;
      var profile = __sync_feed_profile_with_runtime(attempts === 1);
      if (profile) {
        resolve(profile);
        return;
      }
      if (attempts >= retryCount) {
        resolve(null);
        return;
      }
      setTimeout(tryResolve, intervalMs);
    }

    tryResolve();
  });
}

function __start_feed_slide_monitor() {
  if (__wx_feed_runtime_state.monitorStarted) return;
  __wx_feed_runtime_state.monitorStarted = true;

  __wx_feed_runtime_state.activeFeedId = __get_active_feed_id();

  setInterval(function () {
    var activeFeedId = __get_active_feed_id();
    if (!activeFeedId || activeFeedId === __wx_feed_runtime_state.activeFeedId) return;

    __wx_feed_runtime_state.activeFeedId = activeFeedId;
    console.log('[feed.js] 检测到当前视频切换:', activeFeedId);

    setTimeout(function () { __sync_feed_profile_with_runtime(true); }, 80);
    setTimeout(function () { __sync_feed_profile_with_runtime(false); }, 320);
    setTimeout(function () { __sync_feed_profile_with_runtime(false); }, 900);
  }, 500);
}

/** 注入Feed页面顶部工具栏按钮 */
async function __insert_download_btn_to_feed_toolbar() {
  // 查找顶部工具栏容器
  var findToolbarContainer = function () {
    var selectors = [
      'header.home-header > .pointer-events-auto.flex-initial.flex-shrink-0.pl-4 > .flex.items-center',
      'header.home-header .pointer-events-auto.flex-initial.flex-shrink-0.pl-4 .flex.items-center',
      '.home-header .pointer-events-auto.flex-initial.flex-shrink-0.pl-4 .flex.items-center',
      'header.home-header [class*="pointer-events-auto"] [class*="items-center"]',
      'header.home-header [class*="justify-end"] [class*="items-center"]'
    ];
    for (var i = 0; i < selectors.length; i++) {
      var matched = document.querySelector(selectors[i]);
      if (matched) return matched;
    }

    // Tailwind class hashes and the right-side padding changed several times
    // across WeChat releases. Keep a structural fallback for the header.
    var header = document.querySelector('header.home-header') || document.querySelector('header[class*="home-header"]');
    if (!header) return null;
    var groups = header.querySelectorAll ? header.querySelectorAll('[class*="items-center"]') : [];
    if (groups && groups.length) return groups[groups.length - 1];
    return header;
  };

  var tryInject = function () {
    var container = findToolbarContainer();
    if (!container) return false;

    // 检查是否已存在
    if (container.querySelector('#wx-feed-comment-icon') || container.querySelector('#wx-feed-download-icon')) {
      console.log('[feed.js] 工具栏按钮已存在');
      return true;
    }

    // 创建评论图标
    var commentIconWrapper = __build_feed_header_icon(
      'wx-feed-comment-icon',
      '获取评论',
      '<svg class="h-full w-full" xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 24 24" fill="none"><path d="M6.85 18.825L3 20.1l1.275-3.85A7.95 7.95 0 0 1 4 14.15c0-4.28 3.57-7.75 8-7.75s8 3.47 8 7.75-3.57 7.75-8 7.75c-.73 0-1.44-.1-2.1-.3a8.23 8.23 0 0 1-3.05-1.775Z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"></path></svg>'
    );

    commentIconWrapper.onclick = function () {
      __fetch_feed_comments__();
    };

    // 创建下载图标
    var downloadIconWrapper = __build_feed_header_icon(
      'wx-feed-download-icon',
      '下载视频',
      __wxDownloadUI.icon(20, 'h-full w-full')
    );

    downloadIconWrapper.onclick = function () {
      __handle_feed_download_click();
    };

    // Create Export icon
    var exportIconWrapper = __build_feed_header_icon(
      'wx-feed-export-icon',
      '导出CSV',
      '<svg class="h-full w-full" xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 24 24" fill="none"><path d="M8 3.75h5.25L18 8.5v11.75H8c-1.1 0-2-.9-2-2V5.75c0-1.1.9-2 2-2Z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"></path><path d="M13 3.75V8.5h5" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"></path><path d="M9.5 12.5h5M9.5 15.5h5M9.5 18.5h3.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"></path></svg>'
    );

    exportIconWrapper.onclick = function () {
      __handle_export_click();
    };

    // Insert into container
    container.insertBefore(exportIconWrapper, container.firstChild);
    container.insertBefore(downloadIconWrapper, container.firstChild);
    container.insertBefore(commentIconWrapper, container.firstChild);

    console.log('[feed.js] ✅ 工具栏按钮注入成功');
    __wx_log({ level: 'debug', msg: "注入评论获取和下载按钮成功!" });
    return true;
  };

  // 立即尝试注入
  if (tryInject()) return true;

  // 如果失败，使用 MutationObserver 监听 DOM 变化
  return new Promise(function (resolve) {
    var observer = new MutationObserver(function (mutations, obs) {
      if (tryInject()) {
        obs.disconnect();
        resolve(true);
      }
    });

    observer.observe(document.body, {
      childList: true,
      subtree: true
    });

    // 页面结构可能在路由切换后较晚出现，给 WebView 留出完整渲染周期。
    setTimeout(function () {
      observer.disconnect();
      console.log('[feed.js] 工具栏按钮注入超时');
      resolve(false);
    }, 15000);
  });
}

/** Feed页面下载按钮点击处理 */
function __handle_feed_download_click() {
  var profile = __sync_feed_profile_with_runtime(false);

  if (!profile || !profile.url) {
    __wx_log({ msg: '⏳ 正在获取视频数据，请稍候...' });

    __resolve_current_feed_profile(12, 180).then(function (resolvedProfile) {
      if (resolvedProfile) {
        __show_feed_download_options(resolvedProfile);
      } else {
        __wx_log({ level: 'error', msg: '❌ 获取当前视频数据超时\n请翻到目标视频后重试' });
      }
    });
    return;
  }

  __show_feed_download_options(profile);
}

function __get_feed_page_url(profile) {
  if (window.__wxDownloadUI && typeof window.__wxDownloadUI.getVideoPageUrl === 'function') {
    return window.__wxDownloadUI.getVideoPageUrl(profile);
  }
  if (profile && profile.pageUrl && /^https?:\/\//i.test(profile.pageUrl) && !profile.pageUrl.includes('liteapp.weixin.qq.com')) return profile.pageUrl;
  if (profile && profile.shareUrl && /^https?:\/\//i.test(profile.shareUrl)) return profile.shareUrl;
  var id = (profile && (profile.id || profile.objectId || profile.feedId)) || '';
  var nonce = (profile && (profile.nonce_id || profile.nonceId || profile.objectNonceId)) || '';
  if (typeof location !== 'undefined' && location.href) {
    if (location.pathname && location.pathname.includes('/pages/feed')) {
      if (!id || location.href.indexOf(id) !== -1 || location.search.includes('oid=')) {
        if (!location.host.includes('liteapp.weixin.qq.com')) {
          return location.href;
        }
      }
    }
  }
  if (id) {
    var base = 'https://channels.weixin.qq.com/web/pages/feed?oid=' + encodeURIComponent(id);
    if (nonce) base += '&nid=' + encodeURIComponent(nonce);
    base += '&objectId=' + encodeURIComponent(id);
    if (nonce) base += '&nonceId=' + encodeURIComponent(nonce);
    return base;
  }
  return typeof location !== 'undefined' && location.href && !location.host.includes('liteapp.weixin.qq.com') ? location.href : '';
}

function __copy_text_fallback(text) {
  if (window.__wxDownloadUI && typeof window.__wxDownloadUI.copyText === 'function') {
    return window.__wxDownloadUI.copyText(text);
  }
  return new Promise(function (resolve, reject) {
    if (!text) return reject(new Error('no text'));
    var nav = typeof navigator !== 'undefined' ? navigator : null;
    function tryExec() {
      var textarea = document.createElement('textarea');
      textarea.value = text;
      textarea.setAttribute('readonly', '');
      textarea.style.cssText = 'position:fixed;left:-9999px;top:-9999px;opacity:0;z-index:-1;';
      document.body.appendChild(textarea);
      var ok = false;
      try {
        textarea.focus();
        textarea.select();
        textarea.setSelectionRange(0, textarea.value.length);
        ok = document.execCommand('copy') !== false;
      } catch (e) {
        ok = false;
      }
      if (textarea.parentNode) textarea.parentNode.removeChild(textarea);
      if (ok) resolve(); else reject(new Error('copy failed'));
    }
    if (nav && nav.clipboard && typeof nav.clipboard.writeText === 'function') {
      nav.clipboard.writeText(text).then(resolve).catch(tryExec);
    } else {
      tryExec();
    }
  });
}

/** Feed页面下载选项菜单 */
function __show_feed_download_options(profile) {
  return __wxDownloadUI.showOptions({
    profile: profile, hasOriginal: __wx_channels_has_true_original__(profile), primaryLabel: __wx_channels_primary_download_label__(profile),
    anchor: document.getElementById('wx-feed-download-icon'),
    onVideo: __wx_channels_handle_click_download__, onCover: __wx_channels_handle_download_cover, onExport: __wx_channels_export_current_raw_json__,
    onCopyDecryptedLink: function () {
      var decUrl = (window.__wxDownloadUI && typeof window.__wxDownloadUI.getDecryptedVideoUrl === 'function')
        ? window.__wxDownloadUI.getDecryptedVideoUrl(profile)
        : '';
      if (decUrl) {
        __copy_text_fallback(decUrl).then(function () {
          __wx_log({ level: 'info', msg: '✅ 解密播放链接已复制 (可直接在浏览器播放)' });
        }).catch(function () {
          __wx_log({ level: 'error', msg: '❌ 复制解密播放链接失败' });
        });
      } else {
        __wx_log({ level: 'warn', msg: '⚠️ 未找到视频链接' });
      }
    }
  });
}
/** Feed页面按钮注入入口 */
async function __insert_download_btn_to_feed_page() {
  console.log('[feed.js] 开始注入Feed页面按钮到顶部工具栏...');
  __start_feed_slide_monitor();

  var success = await __insert_download_btn_to_feed_toolbar();
  if (success) {
    setTimeout(function () { __sync_feed_profile_with_runtime(true); }, 120);
    setTimeout(function () { __sync_feed_profile_with_runtime(false); }, 500);
    return true;
  }

  console.log('[feed.js] 未找到Feed页面工具栏');
  return false;
}

/** Feed页面导出按钮点击处理 */
async function __handle_export_click() {
  console.log('[feed.js] 点击导出CSV');

  try {
    // 检查依赖
    if (typeof WXU === 'undefined') {
      throw new Error('WXU 工具库未加载');
    }

    // 移除外部依赖，使用原生方式下载
    // if (typeof saveAs === 'undefined') { ... }

    __wx_log({ msg: '⏳ 正在导出下载记录...' });

    const headers = {};
    if (window.__WX_LOCAL_TOKEN__) {
      headers['X-Local-Auth'] = window.__WX_LOCAL_TOKEN__;
    }

    const response = await fetch('/api/export/downloads?format=csv', {
      headers: headers
    });

    if (!response.ok) throw new Error('导出请求失败: ' + response.status + ' ' + response.statusText);

    const blob = await response.blob();
    const filename = `wx_channels_downloads_${new Date().toISOString().slice(0, 10)}.csv`;

    // 使用原生方式保存文件 (替代 FileSaver.js)
    if (window.navigator && window.navigator.msSaveOrOpenBlob) {
      window.navigator.msSaveOrOpenBlob(blob, filename);
    } else {
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.style.display = 'none';
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      window.URL.revokeObjectURL(url);
      document.body.removeChild(a);
    }

    __wx_log({ msg: '✅ 导出成功: ' + filename });
  } catch (e) {
    console.error('[feed.js] Export error:', e);

    var errorMsg = e.message || String(e);
    // 处理加载脚本错误的特殊对象
    if (typeof e === 'object' && e.isTrusted) {
      errorMsg = "依赖脚本加载失败 (Network Error)";
    }

    if (typeof __wx_log === 'function') {
      __wx_log({ level: 'error', msg: '❌ 导出失败: ' + errorMsg });
    }
    alert('导出失败: ' + errorMsg);
  }
}

console.log('[feed.js] Feed页面模块加载完成');

if (typeof WXE !== 'undefined') {
  WXE.onGotoNextFeed(function (feed) {
    __remember_current_feed(feed, 'goto-next');
  });
  WXE.onGotoPrevFeed(function (feed) {
    __remember_current_feed(feed, 'goto-prev');
  });
  WXE.onFeed(function (feed) {
    __remember_current_feed(feed, 'feed-event');
  });
  WXE.onFetchFeedProfile(function (feed) {
    __remember_current_feed(feed, 'feed-profile');
  });
}
