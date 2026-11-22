/**
 * Standalone live-page capture and recording UI.
 *
 * This script intentionally has no dependency on the Home/Profile injection
 * runtime. The response interceptor supplies live API results through
 * window.__wx_channels_capture_live_data__ before the page bundle runs.
 */
(function () {
  'use strict';

  if (window.__wx_channels_live_page_initialized__) return;
  window.__wx_channels_live_page_initialized__ = true;

  // The live page owns a separate application runtime and may replace the
  // global fetch later while its bundles initialize. Keep the browser's
  // original fetch for local API calls so a page-level wrapper cannot drop
  // the JSON body or redirect the request to an upstream endpoint.
  var nativeFetch = typeof window.fetch === 'function' ? window.fetch.bind(window) : null;

  var state = window.__wx_channels_live_runtime__ = {
    profile: null,
    live: null,
    liveId: '',
    fallbackLiveId: '',
    streamUrl: '',
    onlineCount: 0,
    likeCount: 0,
    viewerCount: 0,
    heat: 0,
    shareCount: 0,
    productCount: 0,
    accumulatedLikes: 0,
    goodsList: [],
    button: null,
    statusNode: null,
    statusText: '',
    downloading: false,
    downloadId: '',
    savePath: '',
    detailsLogged: false,
    liveKey: '',
    downloadSessions: Object.create(null)
  };

  function apiFetch(url, options) {
    var send = nativeFetch || (typeof window.fetch === 'function' ? window.fetch.bind(window) : null);
    if (!send) return Promise.reject(new Error('当前页面不支持网络请求'));
    return send(url, options);
  }

  function log(message, level) {
    apiFetch('/__wx_channels_api/tip', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ msg: '[直播] ' + message, level: level || 'info' })
    }).catch(function (error) {
      console.warn('[直播] 日志上报失败:', error);
    });
    console.log('[直播]', message);
  }

  function asObject(value) {
    return value && typeof value === 'object' ? value : {};
  }

  function firstHttp() {
    for (var i = 0; i < arguments.length; i++) {
      var value = String(arguments[i] || '').trim();
      if (/^https?:\/\//i.test(value)) return value;
    }
    return '';
  }

  function unwrap(value) {
    var result = asObject(value);
    if (result.data && typeof result.data === 'object') return result.data;
    return result;
  }

  function decodeSdkParams(value) {
    if (typeof value !== 'string' || !value) return {};
    try {
      var binary = window.atob(value);
      var bytes = new Uint8Array(binary.length);
      for (var i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
      return asObject(JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes)));
    } catch (error) {
      return {};
    }
  }

  function streamFromChannels(value) {
    var params = asObject(value);
    var channels = params.cdn_trans_info || params.cdnTransInfo;
    if (!Array.isArray(channels)) return '';
    var preferred = params.cdn_quality_svrcfg;
    if (preferred === undefined) preferred = params.cdnQualitySvrcfg;
    var first = '';
    for (var i = 0; i < channels.length; i++) {
      var channel = asObject(channels[i]);
      var url = firstHttp(channel.url);
      if (!url) continue;
      if (!first) first = url;
      var tag = channel.quality_tag;
      if (tag === undefined) tag = channel.qualityTag;
      if (preferred !== undefined && String(tag) === String(preferred)) return url;
    }
    return first;
  }

  function streamFromPayload(value) {
    var payload = asObject(value);
    var views = payload.channel_params_desc || payload.channelParamsDesc;
    if (Array.isArray(views)) {
      for (var i = 0; i < views.length; i++) {
        var view = asObject(views[i]);
        var stream = streamFromChannels(view.channel_params || view.channelParams);
        if (stream) return stream;
      }
    }
    return streamFromChannels(payload.channel_params || payload.channelParams);
  }

  function extractStream(value) {
    var data = unwrap(value);
    var sdk = asObject(data.liveSdkInfo || data.liveSDKInfo || data.sdkInfo);
    var stream = asObject(data.stream || data.liveStream || data.liveInfo);
    return firstHttp(
      sdk.liveCdnUrl,
      sdk.liveStreamUrl,
      sdk.streamUrl,
      data.liveCdnUrl,
      data.liveStreamUrl,
      data.streamUrl,
      data.flvUrl,
      data.hlsUrl,
      stream.liveCdnUrl,
      stream.streamUrl,
      stream.flvUrl,
      streamFromPayload(decodeSdkParams(sdk.sdkParams)),
      streamFromPayload(data.payload),
      streamFromPayload(data)
    );
  }

  function extractProfile(value) {
    var data = unwrap(value);
    return asObject(data.object || data.feed || data.profile || data);
  }

  function firstText() {
    for (var i = 0; i < arguments.length; i++) {
      var value = String(arguments[i] === undefined || arguments[i] === null ? '' : arguments[i]).trim();
      if (value) return value;
    }
    return '';
  }

  function title() {
    var profile = asObject(state.profile);
    var objectDesc = asObject(profile.objectDesc);
    var live = asObject(state.live);
    var liveInfo = asObject(live.liveInfo || live.live || live.info);
    return String(
      firstText(
        profile.description,
        profile.title,
        objectDesc.description,
        live.liveDescription,
        liveInfo.liveDescription,
        live.description,
        liveInfo.description,
        live.title,
        liveInfo.title,
        live.liveTitle,
        live.roomName,
        live.name,
        '直播'
      )
    ).replace(/<[^>]*>/g, '').trim() || '直播';
  }

  function author() {
    var profile = asObject(state.profile);
    var contact = asObject(profile.contact || profile.anchorContact);
    var live = asObject(state.live);
    var liveInfo = asObject(live.liveInfo || live.live || live.info);
    var bizUserInfo = asObject(live.bizUserInfo);
    var liveContact = asObject(live.contact || live.anchorContact || live.anchor);
    var liveInfoBizUserInfo = asObject(liveInfo.bizUserInfo);
    var liveInfoContact = asObject(liveInfo.contact || liveInfo.anchorContact || liveInfo.anchor);
    return firstText(
      contact.nickname,
      profile.nickname,
      bizUserInfo.bizNickname,
      bizUserInfo.nickname,
      liveInfoBizUserInfo.bizNickname,
      liveInfoBizUserInfo.nickname,
      liveContact.nickname,
      liveInfoContact.nickname,
      live.nickname,
      liveInfo.nickname,
      live.anchorNickname,
      liveInfo.anchorNickname,
      domAuthor(),
      '未知作者'
    );
  }

  function domAuthor() {
    var selectors = [
      '.host__info .nickname',
      '.host__info [class*="nickname"]',
      '.host__info .name',
      '.host__info [class*="name"]',
      '[class*="host__info"] [class*="nickname"]'
    ];
    for (var i = 0; i < selectors.length; i++) {
      var node = document.querySelector(selectors[i]);
      var text = node && (node.textContent || node.getAttribute && node.getAttribute('title'));
      if (text && String(text).trim()) return String(text).trim();
    }
    return '';
  }

  function extractNumber() {
    for (var i = 0; i < arguments.length; i++) {
      var val = arguments[i];
      if (val !== undefined && val !== null && val !== '') {
        var n = Number(val);
        if (!isNaN(n) && n >= 0) return n;
      }
    }
    return null;
  }

  function parseCountNumber(text) {
    if (!text) return 0;
    var str = String(text).replace(/,/g, '').trim();
    var match = str.match(/([\d.]+)\s*([万wW亿]?)/);
    if (!match) return 0;
    var num = parseFloat(match[1]);
    if (isNaN(num)) return 0;
    var unit = match[2];
    if (unit === '万' || unit === 'w' || unit === 'W') {
      num = Math.round(num * 10000);
    } else if (unit === '亿') {
      num = Math.round(num * 100000000);
    }
    return num;
  }

  function urlLiveId() {
    try {
      var search = window.location && window.location.search;
      if (!search) return '';
      var params = new URLSearchParams(search);
      return firstText(
        params.get('liveId'),
        params.get('live_id'),
        params.get('objectId'),
        params.get('object_id'),
        params.get('exportId'),
        params.get('id')
      );
    } catch (e) {
      return '';
    }
  }

  function fallbackLiveID() {
    if (!state.fallbackLiveId) {
      state.fallbackLiveId = 'live_' + Date.now();
    }
    return state.fallbackLiveId;
  }

  function liveID() {
    if (state.liveId) return state.liveId;
    var profile = asObject(state.profile);
    var live = asObject(state.live);
    var liveInfo = asObject(live.liveInfo || live.live || live.info);
    var id = firstText(
      liveInfo.liveId,
      live.liveId,
      live.live_id,
      live.roomId,
      live.room_id,
      live.id,
      profile.id,
      profile.objectId,
      urlLiveId()
    );
    if (id) {
      state.liveId = id;
      return id;
    }
    return fallbackLiveID();
  }

  function domLiveStats() {
    var result = {
      onlineCount: 0,
      viewerCount: 0,
      heat: 0,
      likeCount: 0,
      shareCount: 0,
      productCount: 0
    };
    if (typeof document === 'undefined' || !document.querySelectorAll) return result;
    try {
      // 1. Scan header and general stat containers for viewers, online and heat
      var statSelectors = [
        '.host__info [class*="desc"]',
        '.host__info [class*="count"]',
        '.host__info [class*="viewer"]',
        '.host__info [class*="sub"]',
        '.host__info [class*="extra"]',
        '.host__info',
        '[class*="host__info"]',
        '[class*="LiveStat"]',
        '[class*="live-stat"]',
        '[class*="stat-box"]',
        '[class*="stat_box"]',
        '[class*="online-count"]',
        '[class*="viewer-count"]',
        '[class*="header"] [class*="count"]',
        '[class*="header"] [class*="desc"]',
        '[class*="header"]'
      ];
      var textsToCheck = [];
      for (var i = 0; i < statSelectors.length; i++) {
        var nodes = document.querySelectorAll(statSelectors[i]);
        for (var j = 0; j < nodes.length; j++) {
          var t = (nodes[j].textContent || '').trim();
          if (t && t.length < 120) textsToCheck.push(t);
        }
      }

      // If needed, check elements near the top of the page
      if (document.body && typeof document.body.querySelectorAll === 'function') {
        var topNodes = document.body.querySelectorAll('header, div, span, p');
        for (var tn = 0; tn < topNodes.length; tn++) {
          var node = topNodes[tn];
          var rect = node.getBoundingClientRect ? node.getBoundingClientRect() : null;
          if (rect && rect.top >= 0 && rect.top <= 180 && rect.width > 0) {
            var rawT = (node.textContent || '').trim();
            if (rawT && rawT.length < 80 && (/看过|在看|在线|热度|人气/.test(rawT))) {
              textsToCheck.push(rawT);
            }
          }
        }
      }

      for (var s = 0; s < textsToCheck.length; s++) {
        var str = textsToCheck[s];
        // 9.5万人看过 / 9.5万看过 / 9.5万观看
        var viewerMatch = str.match(/([\d.]+)\s*([万wW亿]?)\s*(?:人看过|看过|观看)/);
        if (viewerMatch) {
          var v = parseCountNumber(viewerMatch[1] + (viewerMatch[2] || ''));
          if (v > 0) result.viewerCount = Math.max(result.viewerCount, v);
        }
        // xx人在看 / xx在线
        var onlineMatch = str.match(/([\d.]+)\s*([万wW亿]?)\s*(?:人在看|在看|在线)/);
        if (onlineMatch) {
          var o = parseCountNumber(onlineMatch[1] + (onlineMatch[2] || ''));
          if (o > 0) result.onlineCount = Math.max(result.onlineCount, o);
        }
        // 227热度 / 227人气
        var heatMatch = str.match(/([\d.]+)\s*([万wW亿]?)\s*(?:热度|人气)/);
        if (heatMatch) {
          var h = parseCountNumber(heatMatch[1] + (heatMatch[2] || ''));
          if (h > 0) result.heat = Math.max(result.heat, h);
        }
      }

      // 2. Scan like, share and product via semantic selectors
      var likeSelectors = [
        '[aria-label*="赞"]',
        '[title*="赞"]',
        '[class*="like"]',
        '[class*="heart"]',
        '[class*="zan"]'
      ];
      for (var l = 0; l < likeSelectors.length; l++) {
        var lNodes = document.querySelectorAll(likeSelectors[l]);
        for (var lm = 0; lm < lNodes.length; lm++) {
          var lt = (lNodes[lm].textContent || '').trim();
          if (lt) {
            var ln = parseCountNumber(lt);
            if (ln > 0) result.likeCount = Math.max(result.likeCount, ln);
          }
        }
      }

      var shareSelectors = [
        '[aria-label*="分享"]',
        '[title*="分享"]',
        '[class*="share"]',
        '[class*="forward"]'
      ];
      for (var sh = 0; sh < shareSelectors.length; sh++) {
        var shNodes = document.querySelectorAll(shareSelectors[sh]);
        for (var shm = 0; shm < shNodes.length; shm++) {
          var sht = (shNodes[shm].textContent || '').trim();
          if (sht) {
            var shn = parseCountNumber(sht);
            if (shn > 0) result.shareCount = Math.max(result.shareCount, shn);
          }
        }
      }

      var prodSelectors = [
        '[aria-label*="商品"]',
        '[aria-label*="橱窗"]',
        '[aria-label*="带货"]',
        '[title*="商品"]',
        '[title*="橱窗"]',
        '[class*="goods"]',
        '[class*="product"]',
        '[class*="shop"]'
      ];
      for (var pr = 0; pr < prodSelectors.length; pr++) {
        var prNodes = document.querySelectorAll(prodSelectors[pr]);
        for (var prm = 0; prm < prNodes.length; prm++) {
          var prt = (prNodes[prm].textContent || '').trim();
          if (prt) {
            var prn = parseCountNumber(prt);
            if (prn > 0) result.productCount = Math.max(result.productCount, prn);
          }
        }
      }

      // 3. Positional fallback for bottom toolbar buttons (left: product, middle: share, right: like)
      var winH = (typeof window !== 'undefined' && window.innerHeight) || 800;
      var winW = (typeof window !== 'undefined' && window.innerWidth) || 1200;
      var bottomCandidates = [];

      var candidateEls = document.querySelectorAll('button, div, span, a, p');
      for (var cIdx = 0; cIdx < candidateEls.length; cIdx++) {
        var cEl = candidateEls[cIdx];
        if (cEl.children && cEl.children.length > 2) continue;
        var rawTxt = (cEl.textContent || '').trim();
        if (!rawTxt) continue;
        var numMatch = rawTxt.match(/^([\d.]+)\s*([万wW亿]?)\+?$/);
        if (!numMatch) continue;

        var bRect = cEl.getBoundingClientRect ? cEl.getBoundingClientRect() : null;
        if (!bRect) continue;
        if (bRect.top >= winH - 160 && bRect.left >= winW * 0.35 && bRect.width > 0 && bRect.height > 0) {
          var isDup = false;
          for (var d = 0; d < bottomCandidates.length; d++) {
            if (Math.abs(bottomCandidates[d].left - bRect.left) < 15) {
              isDup = true;
              break;
            }
          }
          if (!isDup) {
            bottomCandidates.push({
              text: rawTxt,
              num: parseCountNumber(rawTxt),
              left: bRect.left,
              top: bRect.top
            });
          }
        }
      }

      if (bottomCandidates.length > 0) {
        bottomCandidates.sort(function (a, b) { return a.left - b.left; });
        if (bottomCandidates.length >= 3) {
          if (!result.productCount) result.productCount = bottomCandidates[bottomCandidates.length - 3].num;
          if (!result.shareCount) result.shareCount = bottomCandidates[bottomCandidates.length - 2].num;
          if (!result.likeCount) result.likeCount = bottomCandidates[bottomCandidates.length - 1].num;
        } else if (bottomCandidates.length === 2) {
          if (!result.shareCount) result.shareCount = bottomCandidates[0].num;
          if (!result.likeCount) result.likeCount = bottomCandidates[1].num;
        } else if (bottomCandidates.length === 1) {
          if (!result.likeCount) result.likeCount = bottomCandidates[0].num;
        }
      }
    } catch (e) {}
    return result;
  }

  function liveKey(value, stream) {
    var data = unwrap(value);
    var live = asObject(data.live || data.liveInfo || data.liveRoom || data);
    var liveInfo = asObject(live.liveInfo || live.live || live.info || live);
    var id = firstText(
      data.liveId,
      data.live_id,
      data.roomId,
      data.room_id,
      live.liveId,
      live.live_id,
      live.roomId,
      live.room_id,
      live.id,
      liveInfo.liveId,
      liveInfo.live_id,
      liveInfo.roomId,
      liveInfo.room_id,
      liveInfo.id
    );
    if (id) return 'id:' + id;
    return stream ? 'stream:' + stream : '';
  }

  function resetForNextLive() {
    rememberDownloadSession();
    state.liveId = '';
    state.fallbackLiveId = '';
    state.accumulatedLikes = 0;
    state.onlineCount = 0;
    state.likeCount = 0;
    state.viewerCount = 0;
    state.heat = 0;
    state.shareCount = 0;
    state.productCount = 0;
    state.goodsList = [];
    interactionMessages = [];
    interactionSeenMsgIds = Object.create(null);
    pendingSyncMessages = [];
    state.detailsLogged = false;
    state.downloading = false;
    state.downloadId = '';
    state.savePath = '';
    state.statusText = '';
    state.statusError = false;
    setStatus('', false);
  }

  function rememberDownloadSession() {
    if (!state.liveKey) return;
    if (!state.downloading && !state.downloadId && !state.statusText) return;
    state.downloadSessions[state.liveKey] = {
      downloading: state.downloading,
      downloadId: state.downloadId,
      savePath: state.savePath,
      statusText: state.statusText,
      statusError: !!state.statusError
    };
  }

  function restoreDownloadSession() {
    var session = state.liveKey ? state.downloadSessions[state.liveKey] : null;
    if (!session) return;
    state.downloading = !!session.downloading;
    state.downloadId = session.downloadId || '';
    state.savePath = session.savePath || '';
    setStatus(session.statusText || '', !!session.statusError);
  }

  function updateLiveKey(kind, raw, stream) {
    if (kind !== 'finderGetLiveInfo' && kind !== 'joinLive') return;
    var nextKey = liveKey(raw, stream);
    if (!nextKey) return;
    if (state.liveKey && state.liveKey !== nextKey) {
      var sameStream = stream && stream === state.streamUrl;
      if (!sameStream) {
        resetForNextLive();
      }
      if (!sameStream || state.liveKey.indexOf('stream:') === 0 || nextKey.indexOf('id:') === 0) {
        state.liveKey = nextKey;
        restoreDownloadSession();
      }
    }
    if (!state.liveKey) {
      state.liveKey = nextKey;
    }
  }

  function liveDetails() {
    var profile = asObject(state.profile);
    var live = asObject(state.live);
    var liveInfo = asObject(live.liveInfo || live.live || live.info);
    var id = firstText(liveInfo.liveId, live.liveId, live.live_id, live.roomId, live.room_id, live.id, profile.id, profile.objectId, '待确认');
    var online = firstText(
      live.onlineCount,
      live.viewerCount,
      live.audienceCount,
      live.onlineNum,
      live.audienceNum,
      liveInfo.onlineCount,
      liveInfo.viewerCount,
      liveInfo.audienceCount
    );
    var details = [
      '直播信息',
      'ID=' + id,
      '标题=' + title(),
      '主播=' + author(),
      '状态=' + (state.streamUrl ? '已捕获直播流' : '等待直播流'),
      '数据来源=直播页面'
    ];
    if (online) details.push('在线人数=' + online);
    return details.join(' | ');
  }

  function maybeLogLiveDetails(kind) {
    if (state.detailsLogged || !state.streamUrl) return;
    if (kind !== 'finderGetLiveInfo' && kind !== 'joinLive') return;
    state.detailsLogged = true;
    log(liveDetails(), 'info');
  }

  function setButtonText(text, disabled) {
    if (!state.button) return;
    state.button.textContent = text;
    state.button.disabled = !!disabled;
    state.button.style.opacity = disabled ? '0.55' : '1';
    var cursor = disabled ? 'default' : 'pointer';
    if (state.button.style.setProperty) {
      state.button.style.setProperty('cursor', cursor, 'important');
      state.button.style.setProperty('pointer-events', 'auto', 'important');
    } else {
      state.button.style.cursor = cursor;
      state.button.style.pointerEvents = 'auto';
    }
  }

  function consumePointerEvent(event) {
    if (!event) return;
    if (event.preventDefault) event.preventDefault();
    if (event.stopImmediatePropagation) event.stopImmediatePropagation();
    if (event.stopPropagation) event.stopPropagation();
  }

  function setStatus(message, error) {
    state.statusText = String(message || '');
    state.statusError = !!error;
    if (!state.statusNode) return;
    state.statusNode.textContent = state.statusText;
    state.statusNode.title = state.statusText;
    state.statusNode.style.display = state.statusText ? 'inline-block' : 'none';
    state.statusNode.style.color = error ? '#ffb4b4' : 'inherit';
  }

  function getButtonContainer() {
    var selectors = ['.host__info .extra', '[class*="host__info"] .extra'];
    for (var i = 0; i < selectors.length; i++) {
      var node = document.querySelector(selectors[i]);
      if (node && node.offsetParent !== null) return node;
    }
    return null;
  }

  function createButton(container) {
    if (state.button || !container) return;
    var button = document.createElement('button');
    button.type = 'button';
    button.id = '__wx_channels_live_download_button__';
    button.title = '录制当前直播';
    button.setAttribute('aria-label', '下载直播');
    button.textContent = '等待直播流';
    button.style.cssText = [
      'display:inline-flex', 'align-items:center', 'justify-content:center',
      'height:32px', 'min-width:92px', 'margin-right:12px', 'padding:0 12px',
      'border:1px solid rgba(255,255,255,.34)', 'border-radius:6px',
      'background:rgba(0,0,0,.18)', 'color:inherit', 'font-size:13px',
      'line-height:30px', 'position:relative', 'z-index:2147483647',
      'pointer-events:auto', 'cursor:default', 'opacity:.55', 'user-select:none',
      'touch-action:manipulation'
    ].join(';');
    // The live page uses a full-screen click handler to toggle its controls.
    // Consume pointer events on this control before they reach that handler.
    button.addEventListener('pointerdown', consumePointerEvent, true);
    button.addEventListener('mousedown', consumePointerEvent, true);
    button.addEventListener('pointerup', consumePointerEvent, true);
    button.addEventListener('mouseup', consumePointerEvent, true);
    button.addEventListener('click', function (event) {
      consumePointerEvent(event);
      if (state.downloading) {
        return stopDownload();
      }
      return startDownload();
    });
    var first = container.children && container.children[0];
    if (first) container.insertBefore(button, first);
    else container.appendChild(button);
    state.button = button;
    var status = document.createElement('span');
    status.id = '__wx_channels_live_download_status__';
    status.setAttribute('aria-live', 'polite');
    status.style.cssText = [
      'display:none', 'max-width:360px', 'margin-right:12px', 'overflow:hidden',
      'text-overflow:ellipsis', 'white-space:nowrap', 'font-size:12px',
      'line-height:30px', 'vertical-align:middle', 'pointer-events:none'
    ].join(';');
    if (button.nextSibling) container.insertBefore(status, button.nextSibling);
    else container.appendChild(status);
    state.statusNode = status;
    updateButton();
  }

  function updateButton() {
    if (!state.button) return;
    if (state.downloading) {
      setButtonText('停止录制', false);
    } else if (state.streamUrl) {
      setButtonText('下载直播', false);
      state.button.title = state.statusText || '录制当前直播';
    } else {
      setButtonText('等待直播流', true);
      state.button.title = '等待页面捕获直播流';
    }
  }

  function requestHeaders() {
    var headers = { Referer: location.href, Origin: location.origin };
    if (navigator.userAgent) headers['User-Agent'] = navigator.userAgent;
    return headers;
  }

  async function startDownload() {
    if (!state.streamUrl) {
      log('尚未捕获到直播流，请等待页面开始播放');
      return;
    }
    var id = liveID();
    var request = {
      streamUrl: state.streamUrl,
      videoId: id,
      title: title(),
      author: author(),
      sourceUrl: location.href,
      userAgent: navigator.userAgent || '',
      headers: requestHeaders()
    };
    var headers = { 'Content-Type': 'application/json' };
    if (window.__WX_LOCAL_TOKEN__) headers['X-Local-Auth'] = window.__WX_LOCAL_TOKEN__;
    setButtonText('创建任务…', true);
    setStatus('正在创建直播录制任务…', false);
    try {
      var response = await apiFetch('/__wx_channels_api/download_live', {
        method: 'POST', headers: headers, body: JSON.stringify(request)
      });
      var data = await response.json().catch(function () { return null; });
      if (!response.ok || !data || !data.success) {
        throw new Error((data && (data.error || data.message)) || ('HTTP ' + response.status));
      }
      state.downloading = true;
      state.downloadId = id;
      state.savePath = String(data.path || data.relativePath || '');
      var locationText = state.savePath || '程序目录/downloads/作者目录';
      setStatus('已启动，保存到：' + locationText, false);
      rememberDownloadSession();
      updateButton();
      log('直播录制已启动：' + title() + '；保存位置：' + locationText);
    } catch (error) {
      updateButton();
      var message = error && error.message ? error.message : String(error);
      setStatus('启动失败：' + message, true);
      setButtonText('重试下载', false);
      state.button.title = message;
      rememberDownloadSession();
      log('直播录制失败：' + message);
    }
  }

  async function stopDownload() {
    var id = state.downloadId;
    if (!id) return;
    var headers = { 'Content-Type': 'application/json' };
    if (window.__WX_LOCAL_TOKEN__) headers['X-Local-Auth'] = window.__WX_LOCAL_TOKEN__;
    setStatus('正在停止录制…', false);
    try {
      var response = await apiFetch('/__wx_channels_api/cancel_download', {
        method: 'POST', headers: headers, body: JSON.stringify({ videoId: id })
      });
      var data = await response.json().catch(function () { return null; });
      if (!response.ok || (data && data.success === false)) {
        throw new Error((data && (data.error || data.message)) || ('HTTP ' + response.status));
      }
      log('已请求停止直播录制');
      setStatus('已请求停止，录制文件将在任务结束后保存', false);
    } catch (error) {
      var message = error && error.message ? error.message : String(error);
      setStatus('停止失败：' + message, true);
      log('停止直播录制失败：' + message);
    } finally {
      state.downloading = false;
      state.downloadId = '';
      rememberDownloadSession();
      updateButton();
    }
  }

  window.__wx_channels_capture_live_data__ = function (kind, raw, req) {
    var data = unwrap(raw);
    var request = asObject(req);
    var extractedProfile = extractProfile(raw);

    var stream = extractStream(raw);
    updateLiveKey(kind, raw, stream);

    // 1. Discover live ID from all available sources
    var foundId = firstText(
      data.liveId, data.live_id, data.roomId, data.room_id, data.id,
      request.liveId, request.live_id, request.roomId, request.room_id, request.objectId, request.id
    );
    if (foundId) {
      state.liveId = foundId;
    }

    if (kind === 'finderGetCommentDetail') {
      if (extractedProfile && (extractedProfile.id || extractedProfile.objectId || extractedProfile.nickname || extractedProfile.contact)) {
        state.profile = Object.assign(state.profile || {}, extractedProfile);
      }
    } else if (kind === 'finderGetLiveInfo') {
      state.live = Object.assign(state.live || {}, data);
      if (extractedProfile && (extractedProfile.id || extractedProfile.objectId || extractedProfile.nickname || extractedProfile.contact)) {
        state.profile = Object.assign(state.profile || {}, extractedProfile);
      }
      updateLiveStatsFromInfo(data, raw);
      syncLiveInteraction(false);
    } else if (kind === 'joinLive') {
      state.live = Object.assign(state.live || {}, data);
      if (extractedProfile && (extractedProfile.id || extractedProfile.objectId || extractedProfile.nickname || extractedProfile.contact)) {
        state.profile = Object.assign(state.profile || {}, extractedProfile);
      }
      updateLiveStatsFromInfo(data, raw);
      syncLiveInteraction(false);
    } else if (kind === 'finderGetLiveMsg' || kind === 'getLiveMsg') {
      state.lastLiveMsg = data;
      updateLiveStatsFromInfo(data, raw);
      handleLiveMessages(data, raw);
      try {
        window.dispatchEvent(new CustomEvent('wx_channels_live_msg', { detail: { kind: kind, data: data } }));
      } catch (e) {}
    }

    if (stream) {
      var firstStream = !state.streamUrl;
      state.streamUrl = stream;
      if (firstStream) log('已捕获直播流，下载按钮已就绪', 'debug');
    }
    maybeLogLiveDetails(kind);
    publishLiveState();
    window.dispatchEvent(new CustomEvent('wx_channels_live_ready', { detail: state }));
    updateButton();
  };

  var interactionMessages = [];
  var interactionSeenMsgIds = Object.create(null);
  var pendingSyncMessages = [];
  var lastSyncTime = 0;

  function updateLiveStatsFromInfo(data, raw) {
    if (!data && !raw) return;
    var d = asObject(data);
    var r = asObject(raw);
    var info = asObject(d.liveInfo || d.live || d.info || r.liveInfo || r.live || r.info || d);
    var stats = asObject(d.stats || d.liveStats || r.stats || r.liveStats);

    var online = extractNumber(
      d.onlineCount, d.online_count, d.onlineNum, d.online_num,
      d.currOnlineCount, d.curOnlineCount, d.participantCount, d.participant_count,
      info.onlineCount, info.online_count, info.onlineNum, info.online_num,
      info.currOnlineCount, info.curOnlineCount, info.participantCount, info.participant_count,
      stats.onlineCount, stats.online_count, stats.participantCount,
      r.onlineCount, r.online_count
    );
    if (online !== null && online > 0) state.onlineCount = online;

    var viewer = extractNumber(
      d.viewerCount, d.viewer_count, d.totalViewerCount, d.total_viewer_count,
      d.audienceCount, d.audience_count, d.watchCount, d.watch_count,
      info.viewerCount, info.viewer_count, info.totalViewerCount, info.total_viewer_count,
      info.audienceCount, info.audience_count, info.watchCount, info.watch_count,
      stats.viewerCount, stats.totalViewerCount,
      r.viewerCount, r.totalViewerCount
    );
    if (viewer !== null && viewer > 0) state.viewerCount = viewer;
    if (!state.onlineCount && state.viewerCount) state.onlineCount = state.viewerCount;

    var like = extractNumber(
      d.likeCount, d.like_count, d.likeNum, d.like_num, d.totalLikeCount, d.total_like_count,
      info.likeCount, info.like_count, info.likeNum, info.like_num, info.totalLikeCount, info.total_like_count,
      stats.likeCount, stats.totalLikeCount,
      r.likeCount, r.totalLikeCount
    );
    if (like !== null && like > 0) state.likeCount = like;

    var goods = d.goodsList || d.productList || info.goodsList || info.productList ||
      (d.shopWindow && d.shopWindow.goodsList) || (r.shopWindow && r.shopWindow.goodsList) ||
      r.goodsList || r.productList;
    if (Array.isArray(goods) && goods.length > 0) {
      state.goodsList = goods;
    }
  }

  function handleLiveMessages(data, raw) {
    if (!data && !raw) return;
    var d = asObject(data);
    var r = asObject(raw);
    var rawList = d.msgList || d.messages || d.msg || r.msgList || r.messages || (Array.isArray(data) ? data : (Array.isArray(raw) ? raw : []));
    if (!Array.isArray(rawList)) return;

    var added = 0;
    for (var i = 0; i < rawList.length; i++) {
      var rawMsg = rawList[i];
      var norm = normalizeLiveMessage(rawMsg);
      if (!norm) continue;

      if (norm.type === 'like') {
        var clickCount = Number(norm.likeCount || (rawMsg && (rawMsg.likeCount || rawMsg.count)) || 1);
        if (clickCount <= 0) clickCount = 1;
        state.accumulatedLikes = (state.accumulatedLikes || 0) + clickCount;
        if (state.likeCount === 0 || state.likeCount < state.accumulatedLikes) {
          state.likeCount = state.accumulatedLikes;
        }
      }

      if (norm.id && interactionSeenMsgIds[norm.id]) continue;
      if (norm.id) interactionSeenMsgIds[norm.id] = true;

      interactionMessages.push(norm);
      pendingSyncMessages.push(norm);
      added++;
    }

    if (interactionMessages.length > 2000) {
      interactionMessages = interactionMessages.slice(interactionMessages.length - 2000);
    }
    if (added > 0 || state.onlineCount > 0 || state.likeCount > 0) {
      syncLiveInteraction(true);
    }
  }

  function normalizeLiveMessage(item) {
    if (!item) return null;
    var obj = asObject(item);
    var t = obj.type || obj.msgType || obj.msg_type;
    var contact = asObject(obj.contact || obj.user || obj.userInfo || obj.fromUser);
    var ext = asObject(obj.extInfo || obj.ext_info || obj.giftInfo || obj.gift_info);
    var nickname = firstText(
      obj.nickname, obj.fromNickname, obj.fromUser, obj.userName,
      contact.nickname, contact.name, '观众'
    );
    var content = firstText(
      obj.content, obj.description, obj.msg, obj.text,
      ext.content, ext.description
    );
    var headUrl = firstHttp(
      obj.headUrl, obj.avatarUrl, obj.avatar,
      contact.headUrl, contact.avatarUrl, contact.headImgUrl
    );
    var giftName = firstText(
      obj.giftName, obj.rewardName, ext.giftName, ext.rewardName, ext.name
    );
    var giftCount = extractNumber(
      obj.giftCount, obj.rewardCount, ext.giftCount, ext.rewardCount, ext.count, 0
    ) || 0;
    var likeCount = extractNumber(
      obj.likeCount, obj.count, ext.likeCount, ext.count, 0
    ) || 0;

    var msgType = 'danmaku';
    if (t === 2 || t === '2' || t === 'like') msgType = 'like';
    else if (t === 3 || t === '3' || t === 'enter' || t === 'join') msgType = 'enter';
    else if (t === 4 || t === '4' || t === 'gift' || t === 'reward') msgType = 'gift';
    else if (t === 5 || t === '5' || t === 'follow') msgType = 'follow';
    else if (t === 6 || t === '6' || t === 'product' || t === 'shop') msgType = 'product';
    else if (t === 7 || t === '7' || t === 'share') msgType = 'share';
    else if (content) {
      if (/赞了直播|赞了/i.test(content)) msgType = 'like';
      else if (/来了|进入了?直播间/i.test(content)) msgType = 'enter';
      else if (/关注了/i.test(content)) msgType = 'follow';
      else if (/分享了/i.test(content)) msgType = 'share';
    }

    return {
      id: String(obj.clientMsgId || obj.msgId || obj.seq || obj.id || ('msg_' + Date.now() + '_' + Math.random().toString(36).substr(2, 6))),
      type: msgType,
      nickname: nickname,
      headUrl: headUrl,
      content: content,
      giftName: giftName,
      giftCount: giftCount,
      likeCount: likeCount,
      timestamp: obj.timestamp || obj.createTime || Date.now()
    };
  }

  function publishLiveState() {
    var snapshot = {
      liveId: liveID(),
      anchor: author(),
      title: title(),
      status: state.streamUrl ? 'living' : 'unknown',
      streamUrl: state.streamUrl || '',
      onlineCount: state.onlineCount || 0,
      likeCount: state.likeCount || 0,
      viewerCount: state.viewerCount || 0,
      heat: state.heat || 0,
      shareCount: state.shareCount || 0,
      productCount: state.productCount || 0,
      goodsList: state.goodsList || [],
      messages: interactionMessages.slice(Math.max(0, interactionMessages.length - 100)),
      updatedAt: Date.now()
    };
    window.__wx_channels_live_data__ = snapshot;
    try {
      window.dispatchEvent(new CustomEvent('wx_channels_live_interaction', { detail: snapshot }));
    } catch (e) {}
  }

  function syncLiveInteraction(force) {
    var now = Date.now();
    if (!force && now > lastSyncTime && now - lastSyncTime < 800 && pendingSyncMessages.length < 15) {
      return;
    }
    lastSyncTime = now;
    var batch = pendingSyncMessages.slice();
    pendingSyncMessages = [];

    // Dynamically update stats from DOM whenever available
    var domStats = domLiveStats();
    if (domStats.viewerCount > 0 && domStats.viewerCount > state.viewerCount) {
      state.viewerCount = domStats.viewerCount;
    }
    if (domStats.onlineCount > 0) {
      state.onlineCount = domStats.onlineCount;
    } else if (state.viewerCount > 0 && (state.onlineCount === 0 || state.onlineCount <= state.viewerCount)) {
      state.onlineCount = state.viewerCount;
    }
    if (domStats.likeCount > 0 && domStats.likeCount > state.likeCount) {
      state.likeCount = domStats.likeCount;
      state.accumulatedLikes = Math.max(state.accumulatedLikes || 0, state.likeCount);
    }
    if (domStats.heat > 0) {
      state.heat = domStats.heat;
    }
    if (domStats.shareCount > 0) {
      state.shareCount = domStats.shareCount;
    }
    if (domStats.productCount > 0) {
      state.productCount = domStats.productCount;
    }

    var payload = {
      liveId: liveID(),
      anchor: author(),
      title: title(),
      status: state.streamUrl ? 'living' : 'unknown',
      streamUrl: state.streamUrl || '',
      onlineCount: state.onlineCount || 0,
      likeCount: state.likeCount || 0,
      viewerCount: state.viewerCount || 0,
      heat: state.heat || 0,
      shareCount: state.shareCount || 0,
      productCount: state.productCount || 0,
      goodsList: state.goodsList || [],
      messages: batch
    };
    publishLiveState();

    apiFetch('/__wx_channels_api/live_interaction', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    }).catch(function () {});
  }

  function mount() {
    if (state.button) {
      if (typeof state.button.isConnected !== 'boolean' || state.button.isConnected) return;
      state.button = null;
      state.statusNode = null;
    }
    createButton(getButtonContainer());
  }

  function boot() {
    mount();
    if (document.body && !window.__wx_channels_live_observer__) {
      var observer = new MutationObserver(mount);
      observer.observe(document.body, { childList: true, subtree: true });
      window.__wx_channels_live_observer__ = observer;
    }
    setInterval(mount, 1000);
    setInterval(function () {
      if (state.streamUrl || state.liveId || (state.profile && (state.profile.id || state.profile.objectId))) {
        syncLiveInteraction(false);
      }
    }, 2000);
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);
  else boot();
})();
