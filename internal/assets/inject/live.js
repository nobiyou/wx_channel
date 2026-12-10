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
    recommendCount: 0,
    viewerCount: 0,
    heat: 0,
    shareCount: 0,
    productCount: 0,
    accumulatedLikes: 0,
    goodsList: [],
    button: null,
    copyButton: null,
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
      recommendCount: 0,
      shareCount: 0,
      productCount: 0
    };
    if (typeof document === 'undefined' || !document.querySelectorAll) return result;
    try {
      // 1. Scan header stats (Viewers, Online, Heat)
      // We look ONLY for innermost / leaf elements containing the keywords to avoid
      // concatenating adjacent sibling badges (like author reputation/credit score "100" + "3746" -> "1003746")
      var allNodes = document.querySelectorAll('span, div, p, a, b, strong');
      for (var n = 0; n < allNodes.length; n++) {
        var el = allNodes[n];
        var txt = (el.textContent || '').trim();
        if (!txt || txt.length > 80) continue;
        if (!/看过|在看|在线|热度|人气/.test(txt)) continue;

        // Skip parent containers if any child also contains these keywords
        var hasMatchingChild = false;
        if (el.children && el.children.length > 0) {
          for (var c = 0; c < el.children.length; c++) {
            var cTxt = el.children[c].textContent || '';
            if (/看过|在看|在线|热度|人气/.test(cTxt)) {
              hasMatchingChild = true;
              break;
            }
          }
        }
        if (hasMatchingChild) continue;

        // Extract viewer count: e.g. "3746人看过", "9.5万人看过", "3746看过", "3746 观看"
        var viewerMatch = txt.match(/(?:^|[^\d.])([\d.]+)\s*([万wW亿]?)\s*(?:人看过|看过|观看)/);
        if (viewerMatch) {
          var v = parseCountNumber(viewerMatch[1] + (viewerMatch[2] || ''));
          if (v > 0) result.viewerCount = v;
        }

        // Extract online count: e.g. "1.2万人在看", "500人在看", "500人在线" (only present when anchor streaming or WeChat shows explicit "人在看")
        var onlineMatch = txt.match(/(?:^|[^\d.])([\d.]+)\s*([万wW亿]?)\s*(?:人在看|人在线|当前在线)/);
        if (onlineMatch && !/看过|观看/.test(txt)) {
          var o = parseCountNumber(onlineMatch[1] + (onlineMatch[2] || ''));
          if (o > 0 && o !== result.viewerCount) result.onlineCount = o;
        }

        // Extract heat: e.g. "902热度", "227热度", "902人气"
        var heatMatch = txt.match(/(?:^|[^\d.])([\d.]+)\s*([万wW亿]?)\s*(?:热度|人气)/);
        if (heatMatch) {
          var h = parseCountNumber(heatMatch[1] + (heatMatch[2] || ''));
          if (h > 0) result.heat = h;
        }
      }

      // 2. Scan bottom toolbar action items
      var winH = (typeof window !== 'undefined' && window.innerHeight) || 800;
      var winW = (typeof window !== 'undefined' && window.innerWidth) || 1200;

      // Pass A: Semantic match via aria-label, title, class, or text on buttons/items
      var actionButtons = document.querySelectorAll(
        'button, [role="button"], [class*="action"], [class*="btn"], [class*="item"], [class*="toolbar"] *, [class*="footer"] *, [class*="tool"] *, [class*="operation"] *, [class*="bottom"] *'
      );
      if (!actionButtons || actionButtons.length === 0) {
        actionButtons = document.querySelectorAll('button, [role="button"], div, span');
      }

      for (var b = 0; b < actionButtons.length; b++) {
        var btn = actionButtons[b];
        var aria = (typeof btn.getAttribute === 'function' ? (btn.getAttribute('aria-label') || btn.getAttribute('title') || '') : (btn.title || '')) + ' ' + (btn.className || '');
        var btnText = (btn.textContent || '').trim();

        // Share button: aria-label / title / class / text contains 分享 / share / 转发
        if (/分享|share|转发/i.test(aria) || /分享|转发/i.test(btnText)) {
          var shMatch = btnText.match(/([\d.]+)\s*([万wW亿]?)/);
          if (shMatch) {
            var shNum = parseCountNumber(shMatch[1] + (shMatch[2] || ''));
            if (shNum > 0) result.shareCount = shNum;
          }
        }

        // Recommend button: aria-label / title / class / text contains 推荐 / recommend
        if (/推荐|recommend/i.test(aria) || /推荐/i.test(btnText)) {
          var rcMatch = btnText.match(/([\d.]+)\s*([万wW亿]?)/);
          if (rcMatch) {
            var rcNum = parseCountNumber(rcMatch[1] + (rcMatch[2] || ''));
            if (rcNum > 0) result.recommendCount = rcNum;
          }
        }

        // Like button: aria-label / title / class / text contains 点赞 / 赞 / like / 喝彩
        if (/点赞|赞|like|喝彩/i.test(aria) || /点赞|赞|喝彩/i.test(btnText)) {
          if (!/推荐|recommend/i.test(aria) && !/推荐/i.test(btnText)) {
            var lkMatch = btnText.match(/([\d.]+)\s*([万wW亿]?)/);
            if (lkMatch) {
              var lkNum = parseCountNumber(lkMatch[1] + (lkMatch[2] || ''));
              if (lkNum > 0 && lkNum > result.likeCount) result.likeCount = lkNum;
            }
          }
        }

        // Product / Shop button: aria-label / title / class / text contains 商品 / 橱窗 / 带货
        if (/商品|橱窗|带货|购物车|shop|goods|product/i.test(aria) || /商品|橱窗|带货/i.test(btnText)) {
          var prMatch = btnText.match(/([\d.]+)\s*([万wW亿]?)/);
          if (prMatch) {
            var prNum = parseCountNumber(prMatch[1] + (prMatch[2] || ''));
            if (prNum > 0) result.productCount = prNum;
          }
        }
      }

      // Pass B: Positional toolbar inspection (strictly in bottom-right toolbar area)
      // Used when classes/aria are minified or absent
      function getSemantics(el) {
        if (!el) return '';
        var s = '';
        var cur = el;
        for (var d = 0; d < 4 && cur && cur !== document.body; d++) {
          var a = (typeof cur.getAttribute === 'function' ? (cur.getAttribute('aria-label') || cur.getAttribute('title') || '') : (cur.title || '')) + ' ' + (cur.className || '') + ' ' + (cur.id || '');
          s += ' ' + a;
          cur = cur.parentElement;
        }
        if (el.children) {
          for (var i = 0; i < el.children.length; i++) {
            var ch = el.children[i];
            var ca = (typeof ch.getAttribute === 'function' ? (ch.getAttribute('aria-label') || ch.getAttribute('title') || '') : (ch.title || '')) + ' ' + (ch.className || '') + ' ' + (ch.id || '');
            s += ' ' + ca;
          }
        }
        return s;
      }

      function scanCandidateToolbarItems(nodes) {
        var items = [];
        if (!nodes) return items;
        for (var i = 0; i < nodes.length; i++) {
          var ab = nodes[i];
          if (!ab) continue;
          var rect = ab.getBoundingClientRect ? ab.getBoundingClientRect() : null;
          if (!rect) continue;
          // Must be in bottom-right area: bottom 200px or rect.bottom near window bottom, right 35% of screen
          if ((rect.top >= winH - 200 || rect.bottom >= winH - 180) &&
              rect.left >= winW * 0.35 &&
              rect.width > 0 && rect.width < 150 &&
              rect.height > 0 && rect.height < 150) {
            var itemTxt = (ab.textContent || '').trim();
            if (!itemTxt || itemTxt.length > 25) continue;
            if (/聊一聊|发送|关注|下载|更多|清晰度|倍速|弹幕|全屏|静音/.test(itemTxt)) continue;

            // Skip parent containers if they have child elements with their own text (to avoid concatenating multiple buttons)
            var hasTextChild = false;
            if (ab.children && ab.children.length > 0) {
              for (var c = 0; c < ab.children.length; c++) {
                var cChild = ab.children[c];
                var cTag = (cChild.tagName || '').toLowerCase();
                if (cTag === 'svg' || cTag === 'canvas' || cTag === 'img') continue;
                if ((cChild.textContent || '').trim().length > 0) {
                  hasTextChild = true;
                  break;
                }
              }
            }
            if (hasTextChild) continue;

            var numM = itemTxt.match(/(?:^|[^\d.])([\d.]+)\s*([万wW亿]?)\+?$/);
            if (numM) {
              var val = parseCountNumber(numM[1] + (numM[2] || ''));
              if (val > 0) {
                var dup = false;
                for (var t = 0; t < items.length; t++) {
                  if (Math.abs(items[t].left - rect.left) < 25) {
                    dup = true;
                    if (val > items[t].num) {
                      items[t].num = val;
                      items[t].el = ab;
                    }
                    break;
                  }
                }
                if (!dup) {
                  items.push({
                    num: val,
                    left: rect.left,
                    el: ab
                  });
                }
              }
            }
          }
        }
        return items;
      }

      var candidateNodes = document.querySelectorAll('button, [role="button"], span, div, p, a');
      var toolbarItems = scanCandidateToolbarItems(candidateNodes);
      if (toolbarItems.length === 0 && actionButtons && actionButtons.length > 0) {
        toolbarItems = scanCandidateToolbarItems(actionButtons);
      }

      if (toolbarItems.length > 0) {
        toolbarItems.sort(function (x, y) { return x.left - y.left; });

        for (var t = 0; t < toolbarItems.length; t++) {
          var it = toolbarItems[t];
          var sem = getSemantics(it.el);
          if (/商品|橱窗|带货|购物车|shop|goods|product|bag|cart|store/i.test(sem)) {
            it.role = 'product';
          } else if (/推荐|recommend|thumb/i.test(sem)) {
            it.role = 'recommend';
          } else if (/分享|share|转发/i.test(sem)) {
            it.role = 'share';
          } else if (/点赞|赞|like|喝彩|heart/i.test(sem)) {
            it.role = 'like';
          } else {
            it.role = '';
          }
        }

        // The rightmost button in WeChat Channels Live is ALWAYS the primary like button!
        var rightmost = toolbarItems[toolbarItems.length - 1];
        if (rightmost.num > result.likeCount) {
          result.likeCount = rightmost.num;
        }
        rightmost.assigned = true;

        // Assign explicitly tagged buttons
        for (var ti = 0; ti < toolbarItems.length; ti++) {
          var item = toolbarItems[ti];
          if (item.assigned) continue;
          if (item.role === 'product' && !result.productCount) {
            result.productCount = item.num;
            item.assigned = true;
          } else if (item.role === 'recommend' && !result.recommendCount) {
            result.recommendCount = item.num;
            item.assigned = true;
          } else if (item.role === 'share' && !result.shareCount) {
            result.shareCount = item.num;
            item.assigned = true;
          }
        }

        // Positional layout fallback for unassigned buttons
        if (toolbarItems.length >= 4) {
          if (!toolbarItems[0].assigned && !result.productCount) {
            result.productCount = toolbarItems[0].num;
            toolbarItems[0].assigned = true;
          }
          if (!toolbarItems[1].assigned && !result.shareCount) {
            result.shareCount = toolbarItems[1].num;
            toolbarItems[1].assigned = true;
          }
          if (!toolbarItems[2].assigned && !result.recommendCount) {
            result.recommendCount = toolbarItems[2].num;
            toolbarItems[2].assigned = true;
          }
        } else if (toolbarItems.length === 3) {
          // Standard WeChat Channels Live toolbar: [Product/Bag, Recommend, Like]
          var hasGoods = (state.goodsList && state.goodsList.length > 0) || (state.productCount > 0) || (result.productCount > 0) || toolbarItems[0].role === 'product';
          if (hasGoods) {
            if (!toolbarItems[0].assigned && !result.productCount) {
              result.productCount = toolbarItems[0].num;
              toolbarItems[0].assigned = true;
            }
            if (!toolbarItems[1].assigned && !result.recommendCount) {
              result.recommendCount = toolbarItems[1].num;
              toolbarItems[1].assigned = true;
            }
          } else {
            // Non-goods stream with 3 buttons: [Share, Recommend, Like]
            if (!toolbarItems[0].assigned && !result.shareCount) {
              result.shareCount = toolbarItems[0].num;
              toolbarItems[0].assigned = true;
            }
            if (!toolbarItems[1].assigned && !result.recommendCount) {
              result.recommendCount = toolbarItems[1].num;
              toolbarItems[1].assigned = true;
            }
          }
        } else if (toolbarItems.length === 2) {
          var first = toolbarItems[0];
          if (!first.assigned) {
            if (first.role === 'product' || (state.goodsList && state.goodsList.length > 0)) {
              if (!result.productCount) result.productCount = first.num;
            } else if (first.role === 'share') {
              if (!result.shareCount) result.shareCount = first.num;
            } else {
              // In WeChat Channels Live, thumbs up 👍 is 推荐 (Recommend)
              if (!result.recommendCount) result.recommendCount = first.num;
            }
            first.assigned = true;
          }
        }
      }

      if (result.onlineCount > 0 && result.viewerCount > 0 && result.onlineCount === result.viewerCount) {
        result.onlineCount = 0;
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
    state.recommendCount = 0;
    state.viewerCount = 0;
    state.heat = 0;
    state.shareCount = 0;
    state.productCount = 0;
    state.goodsList = [];
    interactionMessages = [];
    interactionSeenMsgIds = Object.create(null);
    pendingSyncMessages = [];
    lastApiMsgTime = 0;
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
    var details = [
      '直播信息',
      'ID=' + id,
      '标题=' + title(),
      '主播=' + author(),
      '状态=' + (state.streamUrl ? '已捕获直播流' : '等待直播流'),
      '数据来源=直播页面'
    ];
    if (state.viewerCount > 0) details.push('观看人次=' + state.viewerCount);
    if (state.onlineCount > 0 && state.onlineCount !== state.viewerCount) details.push('在线人数=' + state.onlineCount);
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

  function copyText(value) {
    if (!value) return Promise.reject(new Error('没有可复制的内容'));
    var nav = typeof navigator !== 'undefined' ? navigator : null;
    if (nav && nav.clipboard && typeof nav.clipboard.writeText === 'function') {
      return nav.clipboard.writeText(value).catch(function () {
        return copyWithSelection(value);
      });
    }
    return copyWithSelection(value);
  }

  function copyWithSelection(value) {
    return new Promise(function (resolve, reject) {
      if (typeof document === 'undefined') return reject(new Error('no document'));
      var textarea = document.createElement('textarea');
      textarea.value = value;
      textarea.setAttribute('readonly', '');
      textarea.style.cssText = 'position:fixed;left:-9999px;top:-9999px;opacity:0;z-index:-1;';
      document.body.appendChild(textarea);
      var copied = false;
      try {
        textarea.focus();
        textarea.select();
        textarea.setSelectionRange(0, textarea.value.length);
        copied = document.execCommand('copy') !== false;
      } catch (e) {
        copied = false;
      }
      if (textarea.parentNode) textarea.parentNode.removeChild(textarea);
      if (copied) resolve();
      else reject(new Error('复制失败'));
    });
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
      'height:32px', 'min-width:92px', 'margin-right:8px', 'padding:0 12px',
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

    var copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.id = '__wx_channels_live_copy_button__';
    copyBtn.title = '复制当前直播流CDN地址';
    copyBtn.setAttribute('aria-label', '复制直播CDN地址');
    copyBtn.textContent = '复制直播CDN';
    copyBtn.style.cssText = [
      'display:inline-flex', 'align-items:center', 'justify-content:center',
      'height:32px', 'min-width:92px', 'margin-right:12px', 'padding:0 12px',
      'border:1px solid rgba(255,255,255,.34)', 'border-radius:6px',
      'background:rgba(0,0,0,.18)', 'color:inherit', 'font-size:13px',
      'line-height:30px', 'position:relative', 'z-index:2147483647',
      'pointer-events:auto', 'cursor:default', 'opacity:.55', 'user-select:none',
      'touch-action:manipulation', 'transition:all .2s'
    ].join(';');
    copyBtn.addEventListener('pointerdown', consumePointerEvent, true);
    copyBtn.addEventListener('mousedown', consumePointerEvent, true);
    copyBtn.addEventListener('pointerup', consumePointerEvent, true);
    copyBtn.addEventListener('mouseup', consumePointerEvent, true);
    copyBtn.addEventListener('click', function (event) {
      consumePointerEvent(event);
      if (!state.streamUrl) {
        setStatus('尚未捕获到直播CDN地址，请等待直播流就绪', true);
        log('尚未捕获到直播流CDN地址', 'warn');
        return Promise.resolve();
      }
      return copyText(state.streamUrl).then(function () {
        copyBtn.textContent = '✅ CDN已复制';
        copyBtn.style.borderColor = '#07c160';
        copyBtn.style.color = '#07c160';
        setStatus('✅ 直播CDN地址已复制到剪贴板', false);
        log('✅ 直播CDN地址已复制到剪贴板：' + state.streamUrl, 'info');
        setTimeout(function () {
          updateCopyButton();
        }, 2000);
      }).catch(function (err) {
        setStatus('❌ 复制直播CDN失败，请手动复制', true);
        log('❌ 复制直播CDN失败：' + (err ? err.message : ''), 'error');
      });
    });

    var first = container.children && container.children[0];
    if (first) {
      container.insertBefore(button, first);
      container.insertBefore(copyBtn, button.nextSibling);
    } else {
      container.appendChild(button);
      container.appendChild(copyBtn);
    }
    state.button = button;
    state.copyButton = copyBtn;

    var status = document.createElement('span');
    status.id = '__wx_channels_live_download_status__';
    status.setAttribute('aria-live', 'polite');
    status.style.cssText = [
      'display:none', 'max-width:360px', 'margin-right:12px', 'overflow:hidden',
      'text-overflow:ellipsis', 'white-space:nowrap', 'font-size:12px',
      'line-height:30px', 'vertical-align:middle', 'pointer-events:none'
    ].join(';');
    if (copyBtn.nextSibling) container.insertBefore(status, copyBtn.nextSibling);
    else container.appendChild(status);
    state.statusNode = status;
    updateButton();
  }

  function updateCopyButton() {
    if (!state.copyButton) return;
    if (state.streamUrl) {
      state.copyButton.textContent = '复制直播CDN';
      state.copyButton.disabled = false;
      state.copyButton.style.opacity = '1';
      state.copyButton.style.cursor = 'pointer';
      state.copyButton.style.borderColor = 'rgba(255,255,255,.34)';
      state.copyButton.style.color = 'inherit';
      state.copyButton.title = '复制直播流CDN地址：' + state.streamUrl;
    } else {
      state.copyButton.textContent = '等待直播CDN';
      state.copyButton.disabled = true;
      state.copyButton.style.opacity = '0.55';
      state.copyButton.style.cursor = 'default';
      state.copyButton.style.borderColor = 'rgba(255,255,255,.34)';
      state.copyButton.style.color = 'inherit';
      state.copyButton.title = '等待页面捕获直播流CDN地址';
    }
  }

  function updateButton() {
    if (state.button) {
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
    updateCopyButton();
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
      if (state.liveId && state.liveId !== foundId && state.liveId.indexOf('live_') !== 0) {
        resetForNextLive();
      }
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
  var lastApiMsgTime = 0;

  function updateLiveStatsFromInfo(data, raw) {
    if (!data && !raw) return;
    var d = asObject(data);
    var r = asObject(raw);
    var info = asObject(d.liveInfo || d.live || d.info || r.liveInfo || r.live || r.info || d);
    var stats = asObject(d.stats || d.liveStats || r.stats || r.liveStats);

    // Online viewer count: only explicit online fields (never participantCount / totalViewerCount which represent cumulative viewers)
    var online = extractNumber(
      d.onlineCount, d.online_count, d.onlineNum, d.online_num,
      d.currOnlineCount, d.curOnlineCount,
      info.onlineCount, info.online_count, info.onlineNum, info.online_num,
      info.currOnlineCount, info.curOnlineCount,
      stats.onlineCount, stats.online_count,
      r.onlineCount, r.online_count
    );

    // Cumulative viewer count: participantCount represents total viewers who entered the live room
    var viewer = extractNumber(
      d.viewerCount, d.viewer_count, d.totalViewerCount, d.total_viewer_count,
      d.participantCount, d.participant_count,
      d.audienceCount, d.audience_count, d.watchCount, d.watch_count,
      info.viewerCount, info.viewer_count, info.totalViewerCount, info.total_viewer_count,
      info.participantCount, info.participant_count,
      info.audienceCount, info.audience_count, info.watchCount, info.watch_count,
      stats.viewerCount, stats.totalViewerCount, stats.participantCount,
      r.viewerCount, r.totalViewerCount
    );
    if (viewer !== null && viewer > 0) state.viewerCount = viewer;

    if (online !== null && online > 0) {
      // 观众端观看他人直播时，微信返回的 participantCount/onlineCount 往往与累计人次相等或无公开在线数据
      if (online !== state.viewerCount && (viewer === null || online !== viewer)) {
        state.onlineCount = online;
      } else {
        state.onlineCount = 0;
      }
    }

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
    lastApiMsgTime = Date.now();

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

      var sig = norm.type + ':' + norm.nickname + ':' + (norm.content || norm.giftName || '');
      if (interactionSeenMsgIds[sig]) continue;
      interactionSeenMsgIds[sig] = true;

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
    var contact = asObject(obj.contact || obj.user || obj.userInfo || obj.fromUser || obj.finderContact);
    var ext = asObject(
      obj.extInfo || obj.ext_info || obj.giftInfo || obj.gift_info ||
      obj.rewardInfo || obj.reward_info || obj.reward || obj.gift
    );
    var nickname = firstText(
      obj.nickname, obj.fromNickname, obj.fromUser, obj.userName, obj.user_name,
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
      obj.giftName, obj.rewardName, ext.giftName, ext.rewardName, ext.name, ext.title,
      ext.productTitle, obj.name, obj.title
    );
    var giftCount = extractNumber(
      obj.giftCount, obj.rewardCount, ext.giftCount, ext.rewardCount, ext.count, obj.count, 0
    ) || 0;
    var likeCount = extractNumber(
      obj.likeCount, obj.count, ext.likeCount, ext.count, 0
    ) || 0;

    var numT = Number(t);
    var msgType = 'danmaku';
    if (numT === 2 || numT === 10002 || numT === 20006 || t === 'like') msgType = 'like';
    else if (numT === 3 || numT === 1000 || numT === 10003 || numT === 10005 || t === 'enter' || t === 'join') msgType = 'enter';
    else if (numT === 4 || numT === 10001 || numT === 20009 || numT === 20013 || t === 'gift' || t === 'reward') msgType = 'gift';
    else if (numT === 5 || numT === 10004 || t === 'follow') msgType = 'follow';
    else if (numT === 6 || numT === 20001 || t === 'product' || t === 'shop') msgType = 'product';
    else if (numT === 20031) msgType = 'levelup';
    else if (t === 'share') msgType = 'share';
    else if (giftName) {
      msgType = 'gift';
    } else if (content) {
      if (/送出|送了|赠送/.test(content)) msgType = 'gift';
      else if (/赞了直播|赞了/.test(content)) msgType = 'like';
      else if (/来了|进入了?直播间/.test(content)) msgType = 'enter';
      else if (/预约了/.test(content)) msgType = 'reserve';
      else if (/关注了/.test(content)) msgType = 'follow';
      else if (/分享了/.test(content)) msgType = 'share';
      else if (/正在去买|正在购买|拍下了/.test(content)) msgType = 'product';
    }

    if (msgType === 'gift') {
      if (!giftName && content) {
        var giftM = content.match(/(?:送了|送出|赠送)\s*([^\s,，!！xX*×\d]+)(?:\s*[xX*×]?\s*(\d+))?/);
        if (giftM) {
          giftName = giftM[1];
          if (!giftCount && giftM[2]) giftCount = parseInt(giftM[2], 10) || 1;
        }
      }
      if (!giftCount && giftName) giftCount = 1;
      if (!content && giftName) {
        content = '送了 ' + giftName + (giftCount > 1 ? (' x' + giftCount) : '');
      }
    } else if (msgType === 'like') {
      if (!content) {
        content = likeCount > 1 ? ('赞了直播 ' + likeCount + ' 次') : '赞了直播';
      }
    } else if (msgType === 'enter') {
      if (!content) content = '进入了直播间';
    } else if (msgType === 'reserve') {
      if (!content) content = '预约了下一场直播';
    } else if (msgType === 'follow') {
      if (!content) content = '关注了主播';
    } else if (msgType === 'share') {
      if (!content) content = '分享了直播间';
    }

    var formatted = '';
    if (msgType === 'danmaku' || msgType === 'comment') {
      formatted = nickname + ' 评论: ' + (content || '');
    } else if (msgType === 'gift') {
      formatted = nickname + ' 送了 ' + (giftName || '礼物') + (giftCount > 1 ? (' x' + giftCount) : '');
    } else if (msgType === 'like') {
      formatted = nickname + ' ' + (content || '赞了直播');
    } else if (msgType === 'enter') {
      formatted = nickname + ' ' + (content || '进入了直播间');
    } else if (msgType === 'reserve') {
      formatted = nickname + ' ' + (content || '预约了下一场直播');
    } else if (msgType === 'follow') {
      formatted = nickname + ' 关注了主播';
    } else if (msgType === 'share') {
      formatted = nickname + ' 分享了直播间';
    } else if (msgType === 'product') {
      formatted = nickname + ' 正在看商品: ' + (content || '');
    } else {
      formatted = nickname + ': ' + (content || '');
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
      formatted: formatted,
      timestamp: obj.timestamp || obj.createTime || Date.now()
    };
  }

  function scanDOMLiveMessages() {
    // When live messages are actively arriving via network API (finderGetLiveMsg),
    // skip DOM scraping to prevent duplicate messages and corrupted badge nicknames.
    if (lastApiMsgTime && (Date.now() - lastApiMsgTime < 20000)) {
      return;
    }
    if (typeof document === 'undefined' || !document.querySelectorAll) return;
    try {
      var winH = (typeof window !== 'undefined' && window.innerHeight) || 800;
      var winW = (typeof window !== 'undefined' && window.innerWidth) || 1200;

      var candidates = document.querySelectorAll(
        '[class*="chat"] > div, [class*="msg"] > div, [class*="comment"] > div, [class*="danmaku"] > div, [class*="chat-item"], [class*="msg-item"], [class*="message"] > div'
      );
      if (!candidates || candidates.length === 0) {
        candidates = document.querySelectorAll('div, p');
      }

      for (var i = 0; i < candidates.length; i++) {
        var el = candidates[i];
        if (el.children && el.children.length > 5) continue;
        var rect = el.getBoundingClientRect ? el.getBoundingClientRect() : null;
        if (!rect) continue;
        if (rect.left < 0 || rect.left > winW * 0.55 || rect.top < winH * 0.35 || rect.top > winH - 60) continue;
        if (rect.width < 30 || rect.height < 14 || rect.height > 100) continue;

        var fullText = (el.textContent || '').trim();
        if (!fullText || fullText.length > 120) continue;
        if (/^聊一聊$|^发送$|^关注$|^下载直播$|^[0-9]+人看过|^[0-9]+热度/.test(fullText)) continue;

        // 1. Gift: "某某某 送了 爱心礼物" or "某某某 送出 鲜花 x2"
        var giftMatch = fullText.match(/^(?:[+*#]?\d+\s*)?([^\s:：]+)\s+(?:送出|送了|赠送)\s*([^\s,，!！xX*×\d]+)(?:\s*[xX*×]?\s*(\d+))?$/);
        if (giftMatch) {
          var gNick = giftMatch[1].trim();
          var gName = giftMatch[2].trim();
          var gCount = parseInt(giftMatch[3], 10) || 1;
          var gKey = 'dom:gift:' + gNick + ':' + gName + ':' + gCount;
          if (!interactionSeenMsgIds[gKey]) {
            interactionSeenMsgIds[gKey] = true;
            var gNorm = normalizeLiveMessage({
              id: gKey,
              type: 'gift',
              nickname: gNick,
              giftName: gName,
              giftCount: gCount,
              content: '送了 ' + gName + (gCount > 1 ? (' x' + gCount) : '')
            });
            interactionMessages.push(gNorm);
            pendingSyncMessages.push(gNorm);
          }
          continue;
        }

        // 2. Comment: "黄淇珺: 下面的手放哪里？" or "+5 黄淇珺: 下面的手放哪里？" or "+2 汤粉 贺**: 小心封号"
        var commentMatch = fullText.match(/^(?:[+*#]?\d+\s*)?([^:：]+?)\s*[:：]\s*(.+)$/);
        if (commentMatch) {
          var cNick = commentMatch[1].trim();
          var cContent = commentMatch[2].trim();
          var cKey = 'dom:comment:' + cNick + ':' + cContent;
          var sig = 'danmaku:' + cNick + ':' + cContent;
          if (!interactionSeenMsgIds[cKey] && !interactionSeenMsgIds[sig]) {
            interactionSeenMsgIds[cKey] = true;
            interactionSeenMsgIds[sig] = true;
            var cNorm = normalizeLiveMessage({
              id: cKey,
              type: 'danmaku',
              nickname: cNick,
              content: cContent
            });
            interactionMessages.push(cNorm);
            pendingSyncMessages.push(cNorm);
          }
          continue;
        }

        // 3. Like: "艳** 赞了直播" or "雄** 赞了直播100次"
        var likeMatch = fullText.match(/^(?:[+*#]?\d+\s*)?([^\s:：]+)\s+赞了直播(?:\s*(\d+)\s*次)?$/);
        if (likeMatch) {
          var lNick = likeMatch[1].trim();
          var lCount = parseInt(likeMatch[2], 10) || 1;
          var lKey = 'dom:like:' + lNick + ':' + lCount;
          if (!interactionSeenMsgIds[lKey]) {
            interactionSeenMsgIds[lKey] = true;
            var lNorm = normalizeLiveMessage({
              id: lKey,
              type: 'like',
              nickname: lNick,
              likeCount: lCount,
              content: lCount > 1 ? ('赞了直播 ' + lCount + ' 次') : '赞了直播'
            });
            interactionMessages.push(lNorm);
            pendingSyncMessages.push(lNorm);
          }
          continue;
        }

        // 4. Enter: "青** 来了" or "六** 来了" or "宽** 进入了直播间"
        var enterMatch = fullText.match(/^(?:[+*#]?\d+\s*)?(.+?)\s+(来了|进入了?直播间)$/);
        if (enterMatch) {
          var eNick = enterMatch[1].trim();
          var eKey = 'dom:enter:' + eNick;
          if (!interactionSeenMsgIds[eKey]) {
            interactionSeenMsgIds[eKey] = true;
            var eNorm = normalizeLiveMessage({
              id: eKey,
              type: 'enter',
              nickname: eNick,
              content: enterMatch[2].trim()
            });
            interactionMessages.push(eNorm);
            pendingSyncMessages.push(eNorm);
          }
          continue;
        }

        // 5. Reserve: "I** 预约了下一场直播"
        var reserveMatch = fullText.match(/^(?:[+*#]?\d+\s*)?(.+?)\s+(预约了下一场直播|预约了直播)$/);
        if (reserveMatch) {
          var rNick = reserveMatch[1].trim();
          var rKey = 'dom:reserve:' + rNick;
          if (!interactionSeenMsgIds[rKey]) {
            interactionSeenMsgIds[rKey] = true;
            var rNorm = normalizeLiveMessage({
              id: rKey,
              type: 'reserve',
              nickname: rNick,
              content: reserveMatch[2].trim()
            });
            interactionMessages.push(rNorm);
            pendingSyncMessages.push(rNorm);
          }
          continue;
        }
      }
    } catch (e) {}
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
    scanDOMLiveMessages();
    var now = Date.now();
    if (!force && now > lastSyncTime && now - lastSyncTime < 800 && pendingSyncMessages.length < 15) {
      return;
    }
    lastSyncTime = now;
    var batch = pendingSyncMessages.slice();
    pendingSyncMessages = [];

    // Dynamically update stats from DOM whenever available
    var domStats = domLiveStats();
    if (domStats.viewerCount > 0) {
      state.viewerCount = domStats.viewerCount;
    }
    if (domStats.onlineCount > 0) {
      state.onlineCount = domStats.onlineCount;
    }
    if (domStats.likeCount > 0 && domStats.likeCount > state.likeCount) {
      state.likeCount = domStats.likeCount;
      state.accumulatedLikes = Math.max(state.accumulatedLikes || 0, state.likeCount);
    }
    if (domStats.recommendCount > 0) {
      state.recommendCount = domStats.recommendCount;
    }
    if (domStats.heat > 0) {
      state.heat = domStats.heat;
    }
    if (domStats.shareCount > 0) {
      state.shareCount = domStats.shareCount;
    }
    if (domStats.productCount > 0) {
      state.productCount = domStats.productCount;
    } else if (Array.isArray(state.goodsList) && state.goodsList.length > 0) {
      state.productCount = state.goodsList.length;
    } else {
      state.productCount = 0;
    }

    if (state.onlineCount > 0 && state.viewerCount > 0 && state.onlineCount === state.viewerCount) {
      state.onlineCount = 0;
    }

    var payload = {
      liveId: liveID(),
      anchor: author(),
      title: title(),
      status: state.streamUrl ? 'living' : 'unknown',
      streamUrl: state.streamUrl || '',
      onlineCount: state.onlineCount || 0,
      likeCount: state.likeCount || 0,
      recommendCount: state.recommendCount || 0,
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
      state.copyButton = null;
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
