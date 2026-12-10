const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { test } = require('node:test');
const assert = require('node:assert/strict');

function loadLive() {
  const requests = [];
  const elements = [];

  function createElement() {
    const element = {
      id: '',
      textContent: '',
      title: '',
      disabled: false,
      style: {},
      children: [],
      parentNode: null,
      offsetParent: {},
      listeners: {},
      setAttribute(name, value) {
        this[name] = String(value);
      },
      addEventListener(name, handler) {
        this.listeners[name] = handler;
      },
      click(event = {}) {
        return this.listeners.click(event);
      },
      appendChild(child) {
        child.parentNode = this;
        this.children.push(child);
      },
      insertBefore(child, before) {
        child.parentNode = this;
        const index = this.children.indexOf(before);
        this.children.splice(index < 0 ? this.children.length : index, 0, child);
      },
    };
    Object.defineProperty(element, 'nextSibling', {
      get() {
        if (!this.parentNode) return null;
        const index = this.parentNode.children.indexOf(this);
        return index >= 0 ? this.parentNode.children[index + 1] || null : null;
      },
    });
    elements.push(element);
    return element;
  }

  const container = createElement();
  const body = createElement();
  let currentContainer = container;
  let mutationCallback = null;
  const nativeFetch = async (url, options) => {
    requests.push({ url, options });
    if (url.endsWith('/download_live')) {
      return { ok: true, status: 200, async json() { return { success: true, path: 'downloads/test/live.flv' }; } };
    }
    return { ok: true, status: 200, async json() { return {}; } };
  };

  const sandbox = {
    console: { log() {}, warn() {}, error() {} },
    document: {
      readyState: 'complete',
      body,
      createElement,
      querySelector(selector) {
        return selector.indexOf('.host__info') >= 0 ? currentContainer : null;
      },
      querySelectorAll(selector) {
        if (typeof this.mockQueryAll === 'function') {
          return this.mockQueryAll(selector);
        }
        return [];
      },
    },
    navigator: { userAgent: 'live-test' },
    location: { href: 'https://channels.weixin.qq.com/web/pages/live', origin: 'https://channels.weixin.qq.com' },
    fetch: nativeFetch,
    atob,
    TextDecoder,
    Uint8Array,
    dispatchEvent() {},
    setInterval() { return 1; },
    MutationObserver: class {
      constructor(callback) { mutationCallback = callback; }
      observe() {}
    },
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'live.js'), 'utf8'), sandbox);
  return {
    sandbox,
    container,
    elements,
    requests,
    replaceContainer() { currentContainer = createElement(); return currentContainer; },
    remount() { if (mutationCallback) mutationCallback(); },
  };
}

test('live download keeps the original fetch when page bundles replace global fetch', async () => {
  const { sandbox, container, requests } = loadLive();
  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', { liveCdnUrl: 'https://stream.example/live.flv' });

  const button = container.children.find(element => element.id === '__wx_channels_live_download_button__');
  assert.ok(button, 'live download button should be mounted');
  assert.equal(button.textContent, '下载直播');
  assert.match(button.style.cssText, /position:relative/);
  assert.match(button.style.cssText, /pointer-events:auto/);
  assert.equal(typeof button.listeners.pointerdown, 'function');
  assert.equal(typeof button.listeners.mousedown, 'function');

  sandbox.fetch = async () => { throw new Error('page fetch wrapper was used'); };
  const clickEvent = {
    preventDefault() { this.defaultPrevented = true; },
    stopPropagation() { this.propagationStopped = true; },
    stopImmediatePropagation() { this.immediatePropagationStopped = true; },
  };
  await button.click(clickEvent);
  assert.equal(clickEvent.defaultPrevented, true);
  assert.equal(clickEvent.propagationStopped, true);
  assert.equal(clickEvent.immediatePropagationStopped, true);

  const request = requests.find(item => item.url.endsWith('/download_live'));
  assert.ok(request, 'download_live request should reach the preserved native fetch');
  const payload = JSON.parse(request.options.body);
  assert.equal(payload.streamUrl, 'https://stream.example/live.flv');
  assert.equal(payload.title, '直播');
  assert.equal(payload.author, '未知作者');
  assert.equal(payload.sourceUrl, 'https://channels.weixin.qq.com/web/pages/live');
  assert.equal(payload.userAgent, 'live-test');
  assert.deepEqual(payload.headers, {
    Referer: 'https://channels.weixin.qq.com/web/pages/live',
    Origin: 'https://channels.weixin.qq.com',
    'User-Agent': 'live-test',
  });
  assert.match(button.parentNode.children.find(element => element.id === '__wx_channels_live_download_status__').textContent, /已启动/);
});

test('live SDK parameters supply the declared CDN quality', async () => {
  const { sandbox, container, requests } = loadLive();
  const sdkParams = Buffer.from(JSON.stringify({
    channel_params: {
      cdn_quality_svrcfg: 2,
      cdn_trans_info: [
        { quality_tag: 1, url: 'https://stream.example/low.flv' },
        { quality_tag: 2, url: 'https://stream.example/current.flv' },
      ],
    },
  })).toString('base64');
  sandbox.__wx_channels_capture_live_data__('joinLive', { data: { liveSdkInfo: { sdkParams } } });
  const button = container.children.find(element => element.id === '__wx_channels_live_download_button__');
  assert.equal(button.textContent, '下载直播');
  assert.equal(button.disabled, false);
  await button.click();
  const request = requests.find(item => item.url.endsWith('/download_live'));
  assert.equal(JSON.parse(request.options.body).streamUrl, 'https://stream.example/current.flv');
});

test('live capture reports one visible detail summary without exposing the stream URL', async () => {
  const { sandbox, container, requests } = loadLive();
  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: 'live-42' },
    liveDescription: '春日直播',
    bizUserInfo: { bizNickname: '主播A' },
    onlineCount: 128,
    liveCdnUrl: 'https://stream.example/private-token.flv',
  });
  sandbox.__wx_channels_capture_live_data__('joinLive', {
    liveInfo: { liveId: 'live-42' },
    liveDescription: '春日直播',
    bizUserInfo: { bizNickname: '主播A' },
    liveCdnUrl: 'https://stream.example/private-token.flv',
  });

  const summaries = requests
    .filter((item) => item.url.endsWith('/tip'))
    .map((item) => JSON.parse(item.options.body))
    .filter((item) => item.level === 'info' && item.msg.includes('直播信息'));
  assert.equal(summaries.length, 1);
  assert.match(summaries[0].msg, /ID=live-42/);
  assert.match(summaries[0].msg, /标题=春日直播/);
  assert.match(summaries[0].msg, /主播=主播A/);
  assert.match(summaries[0].msg, /在线人数=128/);
  assert.match(summaries[0].msg, /状态=已捕获直播流/);
  assert.doesNotMatch(summaries[0].msg, /private-token/);
  const button = container.children.find((element) => element.id === '__wx_channels_live_download_button__');
  await button.click();
  const request = requests.find((item) => item.url.endsWith('/download_live'));
  assert.equal(JSON.parse(request.options.body).author, '主播A');
});

test('switching to the next live refreshes the stream, detail summary, and button', async () => {
  const { sandbox, container, requests, replaceContainer, remount } = loadLive();
  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveId: 'live-first',
    title: '第一场直播',
    contact: { nickname: '主播一' },
    liveCdnUrl: 'https://stream.example/first.flv',
  });
  const oldButton = container.children.find((element) => element.id === '__wx_channels_live_download_button__');
  assert.ok(oldButton);
  await oldButton.click();
  assert.equal(sandbox.__wx_channels_live_runtime__.downloading, true);
  assert.match(sandbox.__wx_channels_live_runtime__.statusText, /已启动/);

  const nextContainer = replaceContainer();
  oldButton.isConnected = false;
  remount();
  sandbox.__wx_channels_capture_live_data__('joinLive', {
    title: '第二场直播',
    contact: { nickname: '主播二' },
    liveCdnUrl: 'https://stream.example/second.flv',
  });

  const nextButton = nextContainer.children.find((element) => element.id === '__wx_channels_live_download_button__');
  assert.ok(nextButton, 'next live should remount the download button');
  assert.equal(nextButton.textContent, '下载直播');
  assert.equal(sandbox.__wx_channels_live_runtime__.streamUrl, 'https://stream.example/second.flv');
  assert.equal(sandbox.__wx_channels_live_runtime__.downloading, false);
  const summaries = requests
    .filter((item) => item.url.endsWith('/tip'))
    .map((item) => JSON.parse(item.options.body))
    .filter((item) => item.level === 'info' && item.msg.includes('直播信息'));
  assert.equal(summaries.length, 2);
  assert.match(summaries[1].msg, /标题=第二场直播/);
  assert.match(summaries[1].msg, /主播=主播二/);

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveId: 'live-first',
    title: '第一场直播',
    contact: { nickname: '主播一' },
    liveCdnUrl: 'https://stream.example/first.flv',
  });
  assert.equal(sandbox.__wx_channels_live_runtime__.downloading, true);
  assert.match(sandbox.__wx_channels_live_runtime__.statusText, /已启动/);
});

test('multi-view SDK parameters skip streams without a usable HTTP URL', () => {
  const { sandbox } = loadLive();
  const sdkParams = Buffer.from(JSON.stringify({
    channel_params_desc: [
      { stream_id: 'pending', channel_params: { cdn_trans_info: [{ url: 'blob:temporary' }] } },
      { stream_id: 'main', view_desc: '主画面', channel_params: { cdn_trans_info: [{ url: 'https://stream.example/main.flv' }] } },
    ],
  })).toString('base64');
  sandbox.__wx_channels_capture_live_data__('joinLive', { liveSdkInfo: { sdkParams } });
  assert.equal(sandbox.__wx_channels_live_runtime__.streamUrl, 'https://stream.example/main.flv');
});

test('invalid SDK data remains waiting and a later valid update enables recording', () => {
  const { sandbox, container } = loadLive();
  const button = container.children.find(element => element.id === '__wx_channels_live_download_button__');
  for (const sdkParams of ['not base64!', Buffer.from('not JSON').toString('base64')]) {
    assert.doesNotThrow(() => sandbox.__wx_channels_capture_live_data__('joinLive', { liveSdkInfo: { sdkParams } }));
    assert.equal(button.textContent, '等待直播流');
    assert.equal(button.disabled, true);
  }
  sandbox.__wx_channels_capture_live_data__('joinLive', {
    payload: { channelParams: { cdn_trans_info: [{ url: 'https://stream.example/recovered.flv' }] } },
  });
  assert.equal(button.textContent, '下载直播');
  assert.equal(sandbox.__wx_channels_live_runtime__.streamUrl, 'https://stream.example/recovered.flv');
});

test('live session ID and metadata persist without jittering across getLiveMsg poll cycles', async () => {
  const { sandbox, requests } = loadLive();

  // 1. Initial live info sets real live ID, title, and anchor
  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: '1214318328468018881' },
    liveDescription: '2026王者荣耀洲际争霸赛D3',
    bizUserInfo: { bizNickname: 'KPL王者荣耀职业联赛' },
    liveCdnUrl: 'https://stream.example/kpl.flv',
  });

  // 2. joinLive returns only SDK parameters without liveId - should NOT erase existing liveId/metadata
  sandbox.__wx_channels_capture_live_data__('joinLive', {
    liveSdkInfo: { sdkParams: Buffer.from(JSON.stringify({ channel_params: { cdn_trans_info: [{ url: 'https://stream.example/kpl.flv' }] } })).toString('base64') }
  });

  // 3. Repeated getLiveMsg polling cycles
  sandbox.__wx_channels_capture_live_data__('getLiveMsg', {
    onlineCount: 2500,
    totalLikeCount: 68000,
    msgList: [
      { clientMsgId: 'msg-1', type: 1, content: '精彩！', nickname: '观众甲' },
      { clientMsgId: 'msg-2', type: 2, likeCount: 5, nickname: '观众乙' }
    ]
  }, { liveId: '1214318328468018881' });

  // Verify interaction sync payload sent to backend
  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1, 'should have synced interaction');
  const lastPayload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(lastPayload.liveId, '1214318328468018881', 'liveId must remain stable and not jitter into live_Date.now()');
  assert.equal(lastPayload.anchor, 'KPL王者荣耀职业联赛');
  assert.equal(lastPayload.title, '2026王者荣耀洲际争霸赛D3');
  assert.equal(lastPayload.onlineCount, 2500, 'onlineCount should be extracted from getLiveMsg response');
  assert.equal(lastPayload.likeCount, 68000, 'likeCount should be extracted from getLiveMsg response');
  assert.equal(lastPayload.messages.length, 2);
});

test('liveId is extracted from getLiveMsg request when not present in response', async () => {
  const { sandbox, requests } = loadLive();

  // getLiveMsg called with request object containing liveId
  sandbox.__wx_channels_capture_live_data__('getLiveMsg', {
    msgList: [{ clientMsgId: 'm100', type: 1, content: '666', nickname: '老铁' }]
  }, { liveId: 'room_998877' });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);
  assert.equal(payload.liveId, 'room_998877');
  assert.equal(payload.messages.length, 1);
});

test('like count accumulates from like messages when API reports 0', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.__wx_channels_capture_live_data__('getLiveMsg', {
    onlineCount: 0,
    likeCount: 0,
    msgList: [
      { clientMsgId: 'like-1', type: 2, likeCount: 8, nickname: '粉丝1' },
      { clientMsgId: 'like-2', type: 2, count: 12, nickname: '粉丝2' }
    ]
  }, { liveId: 'room_test_likes' });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);
  assert.equal(payload.likeCount, 20, 'accumulated like count should be 8 + 12 = 20');
});

test('semantic live message recognition identifies likes, enters, follows and shares from text', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.__wx_channels_capture_live_data__('getLiveMsg', {
    msgList: [
      { clientMsgId: 'm-enter', content: 'K** 来了', nickname: '观众K' },
      { clientMsgId: 'm-like-1', content: 'I** 赞了直播', nickname: '观众I' },
      { clientMsgId: 'm-reply', content: '不认识', nickname: '观众A' },
      { clientMsgId: 'm-like-2', content: 'W** 赞了直播', nickname: '观众W' },
      { clientMsgId: 'm-share', content: '分享了直播间', nickname: '观众S' },
      { clientMsgId: 'm-follow', content: '关注了主播', nickname: '观众F' }
    ]
  }, { liveId: '1214318328468018881' });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.messages[0].type, 'enter');
  assert.equal(payload.messages[1].type, 'like');
  assert.equal(payload.messages[2].type, 'danmaku');
  assert.equal(payload.messages[3].type, 'like');
  assert.equal(payload.messages[4].type, 'share');
  assert.equal(payload.messages[5].type, 'follow');
  assert.equal(payload.likeCount, 2, '2 like messages should result in likeCount = 2');
});

test('domLiveStats extracts viewerCount, heat, productCount, shareCount, and likeCount from live DOM', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('span, div, p')) {
      return [{
        textContent: '9.5万人看过 · 227热度 >',
        children: []
      }];
    }
    if (selector.includes('button, [role="button"]')) {
      return [
        {
          getAttribute(attr) { return attr === 'aria-label' ? '商品' : ''; },
          textContent: '349',
          children: [],
          getBoundingClientRect: () => ({ top: 760, left: 880, width: 40, height: 40 })
        },
        {
          getAttribute(attr) { return attr === 'aria-label' ? '分享' : ''; },
          textContent: '489',
          children: [],
          getBoundingClientRect: () => ({ top: 760, left: 930, width: 40, height: 40 })
        },
        {
          getAttribute(attr) { return attr === 'aria-label' ? '点赞' : ''; },
          textContent: '2.3万',
          children: [],
          getBoundingClientRect: () => ({ top: 760, left: 980, width: 40, height: 40 })
        }
      ];
    }
    return [];
  };

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: '1214318328468018881', totalViewerCount: 94434 },
    bizUserInfo: { bizNickname: 'KPL王者荣耀职业联赛' },
    liveCdnUrl: 'https://stream.example/kpl.flv'
  });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.viewerCount, 95000, 'viewerCount should update from 94434 to 9.5万 (95000)');
  assert.equal(payload.onlineCount, 0, 'onlineCount should remain 0 when watching third-party stream (not forced to viewerCount)');
  assert.equal(payload.heat, 227, 'heat should be 227');
  assert.equal(payload.productCount, 349, 'productCount should be 349');
  assert.equal(payload.shareCount, 489, 'shareCount should be 489');
  assert.equal(payload.likeCount, 23000, 'likeCount should be 2.3万 (23000)');
});

test('domLiveStats avoids badge 100 concatenation and correctly parses 3746 viewers, 518 shares, 5.3w likes, 0 goods', async () => {
  const { sandbox, requests } = loadLive();

  const parentContainer = {
    textContent: '金刚熊说康复1003746人看过 · 902热度 >',
    children: [
      { textContent: '金刚熊说康复', children: [] },
      { textContent: '100', children: [] },
      { textContent: '3746人看过 · 902热度 >', children: [] }
    ]
  };
  const descChild = parentContainer.children[2];

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('span, div, p')) {
      return [parentContainer, descChild];
    }
    if (selector.includes('button, [role="button"]')) {
      return [
        {
          getAttribute(attr) { return attr === 'aria-label' ? '橱窗' : ''; },
          textContent: '',
          children: [],
          getBoundingClientRect: () => ({ top: 760, left: 830, width: 40, height: 40 })
        },
        {
          getAttribute(attr) { return attr === 'aria-label' ? '分享' : ''; },
          textContent: '518',
          children: [],
          getBoundingClientRect: () => ({ top: 760, left: 880, width: 40, height: 40 })
        },
        {
          getAttribute(attr) { return attr === 'aria-label' ? '喝彩' : ''; },
          textContent: '17',
          children: [],
          getBoundingClientRect: () => ({ top: 760, left: 930, width: 40, height: 40 })
        },
        {
          getAttribute(attr) { return attr === 'aria-label' ? '点赞' : ''; },
          textContent: '5.3万',
          children: [],
          getBoundingClientRect: () => ({ top: 760, left: 980, width: 40, height: 40 })
        }
      ];
    }
    return [];
  };

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: '2079009562625728690', totalViewerCount: 3000 },
    bizUserInfo: { bizNickname: '金刚熊说康复' },
    liveCdnUrl: 'https://stream.example/jgx.flv'
  });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.viewerCount, 3746, 'viewerCount must be 3746, NOT 1003746');
  assert.equal(payload.onlineCount, 0, 'onlineCount must be 0 for audience view, not forced to viewerCount');
  assert.equal(payload.heat, 902, 'heat must be 902');
  assert.equal(payload.shareCount, 518, 'shareCount must be 518, NOT 17');
  assert.equal(payload.likeCount, 53000, 'likeCount must be 5.3万 (53000)');
  assert.equal(payload.productCount, 0, 'productCount must be 0, NOT 2026');
});

test('domLiveStats correctly extracts onlineCount when streaming as anchor with 在看 indicator', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('span, div, p')) {
      return [
        { textContent: '1200人在看 · 5000热度', children: [] }
      ];
    }
    return [];
  };

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: 'live-anchor-100' },
    bizUserInfo: { bizNickname: '我的主播间' },
    liveCdnUrl: 'https://stream.example/anchor.flv'
  });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.onlineCount, 1200, 'onlineCount should be 1200 from 在看 text');
  assert.equal(payload.heat, 5000, 'heat should be 5000');
});

test('normalizeLiveMessage recognizes gift objects from rewardInfo and formats real data', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.__wx_channels_capture_live_data__('getLiveMsg', {
    msgList: [
      { clientMsgId: 'g-1', nickname: '粉丝小明', rewardInfo: { rewardName: '爱心礼物', rewardCount: 1 } },
      { clientMsgId: 'c-1', nickname: '观众阿杰', content: '太帅了' },
      { clientMsgId: 'g-2', nickname: '大佬B', content: '送了 鲜花 x10' }
    ]
  }, { liveId: 'live_real_data_test' });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.messages.length, 3);
  assert.equal(payload.messages[0].type, 'gift');
  assert.equal(payload.messages[0].giftName, '爱心礼物');
  assert.equal(payload.messages[0].formatted, '粉丝小明 送了 爱心礼物');

  assert.equal(payload.messages[1].type, 'danmaku');
  assert.equal(payload.messages[1].content, '太帅了');
  assert.equal(payload.messages[1].formatted, '观众阿杰 评论: 太帅了');

  assert.equal(payload.messages[2].type, 'gift');
  assert.equal(payload.messages[2].giftName, '鲜花');
  assert.equal(payload.messages[2].giftCount, 10);
});

test('scanDOMLiveMessages extracts real comments, gifts and enters from DOM', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('chat') || selector.includes('div, p')) {
      return [
        {
          textContent: '青** 来了',
          children: [],
          getBoundingClientRect: () => ({ top: 500, left: 100, width: 120, height: 24 })
        },
        {
          textContent: '+5 黄淇珺: 下面的手放哪里？',
          children: [],
          getBoundingClientRect: () => ({ top: 530, left: 100, width: 200, height: 24 })
        },
        {
          textContent: '某某某 送了 爱心礼物',
          children: [],
          getBoundingClientRect: () => ({ top: 560, left: 100, width: 180, height: 24 })
        }
      ];
    }
    return [];
  };

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: 'live-dom-test' }
  });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  const msgs = payload.messages;
  assert.ok(msgs.length >= 3);

  const enter = msgs.find(m => m.type === 'enter');
  assert.ok(enter);
  assert.equal(enter.nickname, '青**');

  const comment = msgs.find(m => m.type === 'danmaku');
  assert.ok(comment);
  assert.equal(comment.nickname, '黄淇珺');
  assert.equal(comment.content, '下面的手放哪里？');
  assert.equal(comment.formatted, '黄淇珺 评论: 下面的手放哪里？');

  const gift = msgs.find(m => m.type === 'gift');
  assert.ok(gift);
  assert.equal(gift.nickname, '某某某');
  assert.equal(gift.giftName, '爱心礼物');
  assert.equal(gift.formatted, '某某某 送了 爱心礼物');
});

test('type 10005 maps to enter room instead of share room', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.__wx_channels_capture_live_data__('getLiveMsg', {
    msgList: [
      { clientMsgId: 'm-10005-1', type: 10005, nickname: '宽**' },
      { clientMsgId: 'm-10005-2', type: 10005, nickname: '丁**' },
      { clientMsgId: 'm-share-real', type: 'share', nickname: '老李', content: '分享了直播间' }
    ]
  }, { liveId: 'live-type-10005-test' });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.messages[0].type, 'enter', 'type 10005 must be mapped to enter');
  assert.equal(payload.messages[0].nickname, '宽**');
  assert.equal(payload.messages[0].formatted, '宽** 进入了直播间');

  assert.equal(payload.messages[1].type, 'enter', 'type 10005 must be mapped to enter');
  assert.equal(payload.messages[1].nickname, '丁**');
  assert.equal(payload.messages[1].formatted, '丁** 进入了直播间');

  assert.equal(payload.messages[2].type, 'share');
  assert.equal(payload.messages[2].nickname, '老李');
});

test('scanDOMLiveMessages handles fan badge with spaces, replies, and reservations', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('chat') || selector.includes('div, p')) {
      return [
        {
          textContent: '+2 汤粉 贺**: 小心封号',
          children: [],
          getBoundingClientRect: () => ({ top: 500, left: 100, width: 220, height: 24 })
        },
        {
          textContent: '+6 c** 回复 思**: 不是，是很有名的',
          children: [],
          getBoundingClientRect: () => ({ top: 530, left: 100, width: 260, height: 24 })
        },
        {
          textContent: 'I** 预约了下一场直播',
          children: [],
          getBoundingClientRect: () => ({ top: 560, left: 100, width: 180, height: 24 })
        }
      ];
    }
    return [];
  };

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: 'live-dom-detail-test' }
  });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  const msgs = payload.messages;
  assert.ok(msgs.length >= 3);

  const comment1 = msgs.find(m => m.content === '小心封号');
  assert.ok(comment1);
  assert.equal(comment1.nickname, '汤粉 贺**');

  const reply = msgs.find(m => m.content === '不是，是很有名的');
  assert.ok(reply);
  assert.equal(reply.nickname, 'c** 回复 思**');

  const reserve = msgs.find(m => m.type === 'reserve');
  assert.ok(reserve);
  assert.equal(reserve.nickname, 'I**');
  assert.equal(reserve.content, '预约了下一场直播');
});

test('watching third-party live stream extracts 1871 viewers, 66 heat, 4 shares, 2211 likes, and sets onlineCount to 0', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('span, div')) {
      return [
        { textContent: '1871人看过 · 66热度', children: [] }
      ];
    }
    if (selector.includes('button, [role="button"]')) {
      return [
        {
          textContent: '4',
          children: [],
          getBoundingClientRect: () => ({ top: 720, left: 450, width: 30, height: 30 })
        },
        {
          textContent: '2',
          children: [],
          getBoundingClientRect: () => ({ top: 720, left: 490, width: 30, height: 30 })
        },
        {
          textContent: '2211',
          children: [],
          getBoundingClientRect: () => ({ top: 720, left: 540, width: 40, height: 30 })
        }
      ];
    }
    return [];
  };

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: 'live-third-party-2079009522389303540', participantCount: 1871, totalViewerCount: 1871 },
    bizUserInfo: { bizNickname: '老白-逆水寒-王者世界' },
    liveCdnUrl: 'https://stream.example/third_party.flv'
  });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.viewerCount, 1871, 'viewerCount should be 1871');
  assert.equal(payload.heat, 66, 'heat should be 66');
  assert.equal(payload.onlineCount, 0, 'onlineCount should be 0 because spectator mode does not expose online viewers');
  assert.equal(payload.shareCount, 4, 'shareCount should be 4');
  assert.equal(payload.likeCount, 2211, 'likeCount should be 2211');
});

test('network API messages prevent duplicate DOM messages', async () => {
  const { sandbox, requests } = loadLive();

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('chat') || selector.includes('div, p')) {
      return [
        {
          textContent: '笑而不语.: 不露脸 不是本人玩的',
          children: [],
          getBoundingClientRect: () => ({ top: 500, left: 100, width: 220, height: 24 })
        },
        {
          textContent: 'A** 来了',
          children: [],
          getBoundingClientRect: () => ({ top: 530, left: 100, width: 120, height: 24 })
        }
      ];
    }
    return [];
  };

  // 1. 模拟网络接口推送弹幕
  sandbox.__wx_channels_capture_live_data__('getLiveMsg', {
    msgList: [
      { clientMsgId: 'net-msg-1', type: 'danmaku', nickname: '笑而不语.', content: '不露脸 不是本人玩的' }
    ]
  }, { liveId: 'live-dedup-test' });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  // 应该仅有来自网络接口的单条消息，DOM 抓取的重复项被阻止
  assert.equal(payload.messages.length, 1);
  assert.equal(payload.messages[0].nickname, '笑而不语.');
  assert.equal(payload.messages[0].content, '不露脸 不是本人玩的');
});

test('domLiveStats correctly parses shopping bag (38), recommend thumbs-up (4), and like heart (4769) with floating particles', async () => {
  const { sandbox, requests } = loadLive();

  // 模拟直播间：父母力成长课堂 4663人看过
  // 底部工具栏3个按钮：
  // 1. 橱窗/带货商品 (38)
  // 2. 点赞推荐 (4)
  // 3. 喝彩点赞 (4769) - 包含SVG、文字span与粒子canvas动画容器
  const shopBtn = {
    className: 'shop-btn-wrap',
    textContent: '38',
    children: [
      { tagName: 'svg', className: 'shop-icon', textContent: '', children: [] },
      { tagName: 'span', className: 'count', textContent: '38', children: [] }
    ],
    getBoundingClientRect: () => ({ top: 760, left: 880, width: 40, height: 40 })
  };

  const recommendBtn = {
    className: 'recommend-btn-wrap',
    textContent: '4',
    children: [
      { tagName: 'svg', className: 'thumb-icon', textContent: '', children: [] },
      { tagName: 'span', className: 'count', textContent: '4', children: [] }
    ],
    getBoundingClientRect: () => ({ top: 760, left: 930, width: 40, height: 40 })
  };

  const likeHeartBtn = {
    className: 'like-heart-wrap',
    textContent: '4769',
    children: [
      { tagName: 'svg', className: 'heart-icon', textContent: '', children: [] },
      { tagName: 'span', className: 'count', textContent: '4769', children: [] },
      {
        tagName: 'div',
        className: 'particle-container',
        textContent: '',
        children: [
          { tagName: 'canvas', textContent: '', children: [] }
        ]
      }
    ],
    getBoundingClientRect: () => ({ top: 760, left: 980, width: 45, height: 40 })
  };

  sandbox.document.mockQueryAll = (selector) => {
    if (selector.includes('span, div, p')) {
      return [{
        textContent: '4663人看过',
        children: []
      }];
    }
    if (selector.includes('button, [role="button"]')) {
      return [
        shopBtn,
        recommendBtn,
        likeHeartBtn,
        shopBtn.children[1],
        recommendBtn.children[1],
        likeHeartBtn.children[1]
      ];
    }
    return [];
  };

  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveInfo: { liveId: '2042981058083038925', totalViewerCount: 4663 },
    bizUserInfo: { bizNickname: '父母力成长课堂' },
    liveGoodsList: [{ id: 'g1' }, { id: 'g2' }, { id: 'g3' }, { id: 'g4' }, { id: 'g5' }]
  });

  const syncRequests = requests.filter(r => r.url.endsWith('/live_interaction'));
  assert.ok(syncRequests.length >= 1);
  const payload = JSON.parse(syncRequests[syncRequests.length - 1].options.body);

  assert.equal(payload.viewerCount, 4663, 'viewerCount should be 4663');
  assert.equal(payload.productCount, 38, 'productCount (带货) must be 38');
  assert.equal(payload.recommendCount, 4, 'recommendCount (推荐) must be 4');
  assert.equal(payload.likeCount, 4769, 'likeCount (点赞) must be 4769');
  assert.equal(payload.shareCount, 0, 'shareCount must be 0 (not confused with 38 or 4)');
});

test('live page mounts copy live CDN button and copies live stream URL to clipboard', async () => {
  const { sandbox, container } = loadLive();

  let copiedValue = '';
  sandbox.navigator.clipboard = {
    async writeText(value) {
      copiedValue = value;
    }
  };

  const copyBtn = container.children.find(element => element.id === '__wx_channels_live_copy_button__');
  assert.ok(copyBtn, 'copy live CDN button should be mounted');
  assert.equal(copyBtn.textContent, '等待直播CDN');
  assert.equal(copyBtn.disabled, true);

  // Capture live info with CDN stream URL
  sandbox.__wx_channels_capture_live_data__('finderGetLiveInfo', {
    liveCdnUrl: 'https://stream.example/live_stream_cdn.flv'
  });

  assert.equal(copyBtn.textContent, '复制直播CDN');
  assert.equal(copyBtn.disabled, false);

  const clickEvent = {
    preventDefault() {},
    stopPropagation() {},
    stopImmediatePropagation() {},
  };
  await copyBtn.click(clickEvent);

  assert.equal(copiedValue, 'https://stream.example/live_stream_cdn.flv', 'should copy live stream CDN URL');
  assert.equal(copyBtn.textContent, '✅ CDN已复制');
});
