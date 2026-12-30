const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { test } = require('node:test');
const assert = require('node:assert/strict');

function video(id, type = 'media', extra = {}) {
  return { id, type, title: id, url: 'https://example.test/' + id, key: '123', ...extra };
}

function loadBatch(pathname = '/web/pages/profile', progressReplies) {
  const requests = [];
  const tips = [];
  let poll;
  let submittedCount = 0;
  const sandbox = {
    console: { log() {}, warn() {}, error() {} },
    location: { pathname, href: 'https://channels.weixin.qq.com' + pathname, origin: 'https://channels.weixin.qq.com' },
    navigator: { userAgent: 'batch-test' },
    document: { getElementById() { return null; } },
    __wx_log(tip) { tips.push(tip); },
    setTimeout(fn, delay) { if (delay === 100) queueMicrotask(fn); return 1; },
    setInterval(fn) { assert.ok(progressReplies, 'completed downloads should not start polling'); poll = fn; return 1; },
    clearInterval() {},
    async fetch(url, options) {
      if (url.endsWith('/batch_start')) {
        const body = JSON.parse(options.body);
        requests.push(body);
        submittedCount = body.videos.length;
        return { ok: true, async json() { return { success: true, data: { concurrency: 5 } }; } };
      }
      if (url.endsWith('/batch_cancel')) return { ok: true };
      assert.ok(url.endsWith('/batch_progress'), 'unexpected API: ' + url);
      if (progressReplies) {
        const data = progressReplies.shift();
        assert.ok(data, 'unexpected extra progress request');
        return { ok: true, async json() { return { success: true, data }; } };
      }
      return { ok: true, async json() { return { success: true, data: { total: submittedCount, done: submittedCount } }; } };
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'download_ui.js'), 'utf8'), sandbox);
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'batch_download.js'), 'utf8'), sandbox);
  return { manager: sandbox.__wx_batch_download_manager__, sandbox, requests, tips, poll: () => poll() };
}

test('batch start and immediate completion produce visible action and result logs', async () => {
  const { manager, sandbox, tips } = loadBatch();
  manager.setVideos([video('log-video')]);
  manager.toggleSelect('log-video', true);
  await sandbox.__batch_download_selected__();
  for (const text of ['开始批量下载', '批量下载已启动', '批量下载完成: 成功 1 个, 失败 0 个']) {
    assert.equal(tips.filter(tip => tip.level === 'info' && tip.msg.includes(text)).length, 1, text);
  }
});

test('batch polling completion and cancellation remain visible', async () => {
  for (const cancel of [false, true]) {
    const fixture = loadBatch('/web/pages/profile', [{ total: 1, done: 0, running: 1 }, { total: 1, done: 1, failed: 0, running: 0 }]);
    fixture.manager.setVideos([video('log-video')]);
    fixture.manager.toggleSelect('log-video', true);
    await fixture.sandbox.__batch_download_selected__();
    if (cancel) fixture.sandbox.__cancel_batch_download__();
    await fixture.poll();
    const result = cancel ? '批量下载已取消' : '批量下载完成';
    assert.equal(fixture.tips.filter(tip => tip.level === 'info' && tip.msg.includes(result)).length, 1);
    if (cancel) assert.ok(fixture.tips.some(tip => tip.level === 'info' && tip.msg.includes('正在取消下载')));
  }
});

test('batch selected rendition sizes are not taken from the original hint', async () => {
  const fixture = loadBatch();
  fixture.sandbox.URL = URL;
  fixture.sandbox.URLSearchParams = URLSearchParams;
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'download.js'), 'utf8'), fixture.sandbox);
  const actual = video('sizes', 'media', {
    size: 94,
    media: {url:'https://example.test/video?sign=a%2Fb', fileSize:94},
    spec: [{fileFormat:'low', bitRate:1, fileSize:11}, {fileFormat:'best', bitRate:2, fileSize:40}]
  });
  fixture.manager.setVideos([actual]);
  fixture.manager.toggleSelect('sizes', true);
  await fixture.sandbox.__batch_download_selected__();
  const submitted = fixture.requests[0].videos[0];
  assert.equal(submitted.fileFormat, 'best');
  assert.equal(submitted.size, 40);
  const missing = loadBatch();
  missing.sandbox.URL = URL;
  missing.sandbox.URLSearchParams = URLSearchParams;
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'download.js'), 'utf8'), missing.sandbox);
  missing.manager.setVideos([{...actual, spec:[{fileFormat:'unknown',bitRate:1}]}]);
  missing.manager.toggleSelect('sizes',true);
  await missing.sandbox.__batch_download_selected__();
  assert.equal(missing.requests[0].videos[0].size, 0);
});

const ids = items => Array.from(items, item => item.id);

test('profile batch download defaults to videos and separates live replays', () => {
  const { manager } = loadBatch();
  manager.setVideos([video('replay', 'live_replay'), video('short'), video('legacy', 'media', { type: undefined }), video('live', 'live')]);
  assert.equal(manager.activeTab, 'video');
  assert.deepEqual(ids(manager.getCurrentPageVideos()), ['short', 'legacy']);
  assert.equal(manager.setActiveTab('live_replay'), true);
  assert.deepEqual(ids(manager.getCurrentPageVideos()), ['replay']);
});

test('tab pagination and select-all use only the current category and preserve selections', () => {
  const { manager } = loadBatch();
  manager.pageSize = 2;
  manager.setVideos([video('v1'), video('r1', 'live_replay'), video('v2'), video('r2', 'live_replay'), video('v3')]);
  assert.equal(manager.getTotalPages(), 2);
  manager.currentPage = 2;
  manager.selectAllCurrentPage(true);
  assert.deepEqual(ids(manager.getSelectedVideos()), ['v3']);
  manager.setActiveTab('live_replay');
  assert.equal(manager.currentPage, 1);
  assert.equal(manager.getTotalPages(), 1);
  assert.deepEqual(ids(manager.getSelectedVideos()), []);
  manager.selectAllCurrentPage(true);
  assert.deepEqual(ids(manager.getSelectedVideos()), ['r1', 'r2']);
  manager.setActiveTab('video');
  assert.deepEqual(ids(manager.getSelectedVideos()), ['v3']);
  manager.selectAllCurrentPage(true);
  manager.selectAllCurrentPage(false);
  assert.deepEqual(ids(manager.getSelectedVideos()), ['v3']);
});

test('newly collected entries update categories without switching tabs or losing selections', () => {
  const { manager } = loadBatch();
  manager.setVideos([video('v1'), video('r1', 'live_replay')]);
  manager.toggleSelect('v1', true);
  assert.equal(manager.appendVideos([video('r2', 'live_replay'), video('v2'), video('r1', 'live_replay')]), 2);
  assert.equal(manager.activeTab, 'video');
  assert.deepEqual(ids(manager.getCurrentPageVideos()), ['v1', 'v2']);
  assert.deepEqual(ids(manager.getSelectedVideos()), ['v1']);
  assert.equal(manager.getVideosForTab('live_replay').length, 2);
});

test('clearing a category preserves the other category and its selections', () => {
  const { manager } = loadBatch();
  manager.setVideos([video('v1'), video('r1', 'live_replay')]);
  manager.toggleSelect('v1', true);
  manager.toggleSelect('r1', true);
  manager.clearCurrentTab();
  assert.deepEqual(ids(manager.videos), ['r1']);
  assert.deepEqual(ids(manager.getSelectedVideos()), []);
  assert.equal(manager.currentPage, 1);
  assert.equal(manager.getTotalPages(), 1);
  manager.setActiveTab('live_replay');
  assert.deepEqual(ids(manager.getSelectedVideos()), ['r1']);
});

test('empty video category stays empty until the user chooses live replays', () => {
  const { manager } = loadBatch();
  manager.setVideos([video('r1', 'live_replay')]);
  assert.deepEqual(ids(manager.getCurrentPageVideos()), []);
  assert.equal(manager.getTotalPages(), 1);
  manager.setActiveTab('live_replay');
  assert.deepEqual(ids(manager.getCurrentPageVideos()), ['r1']);
  manager.isDownloading = true;
  assert.equal(manager.setActiveTab('video'), false);
  assert.equal(manager.activeTab, 'live_replay');
});

test('closing and reopening a running replay download preserves its view and selections', () => {
  const { manager, sandbox } = loadBatch();
  manager.pageSize = 1;
  manager.setVideos([video('v1'), video('r1', 'live_replay'), video('r2', 'live_replay')], 'Original profile');
  manager.setActiveTab('live_replay');
  manager.currentPage = 2;
  manager.toggleSelect('r2', true);
  manager.isDownloading = true;
  manager.isVisible = true;
  const ui = { style: {}, removed: false, remove() { this.removed = true; } };
  sandbox.document.getElementById = id => id === 'wx-batch-download-ui' && !ui.removed ? ui : null;

  sandbox.__close_batch_download_ui__();
  assert.equal(manager.isVisible, false);
  assert.equal(ui.removed, false, 'running download must retain its progress controls');
  assert.equal(ui.style.display, 'none');
  sandbox.__show_batch_download_ui__([video('v1'), video('r1', 'live_replay'), video('r2', 'live_replay'), video('r3', 'live_replay')], 'Original profile');
  assert.equal(manager.isVisible, true);
  assert.equal(ui.style.display, '');
  assert.equal(manager.isDownloading, true);
  assert.equal(manager.activeTab, 'live_replay');
  assert.equal(manager.currentPage, 2);
  assert.equal(manager.title, 'Original profile');
  assert.deepEqual(ids(manager.getSelectedVideos()), ['r2']);
  assert.deepEqual(ids(manager.getVideosForTab('live_replay')), ['r1', 'r2', 'r3'], 'reopen includes entries collected while hidden');
  assert.equal(manager.setActiveTab('video'), false);

  manager.isDownloading = false;
  assert.equal(manager.setActiveTab('video'), true);
  sandbox.__close_batch_download_ui__();
  assert.equal(ui.removed, true, 'completed dialog closes normally');
  manager.setVideos([video('new')]);
  assert.equal(manager.activeTab, 'video');
  assert.equal(manager.currentPage, 1);
  assert.deepEqual(ids(manager.getSelectedVideos()), []);
});

test('home and likes pages keep their existing combined list', () => {
  for (const pathname of ['/web/pages/home', '/web/pages/account/like']) {
    const { manager } = loadBatch(pathname);
    manager.setVideos([video('v1'), video('r1', 'live_replay')]);
    assert.equal(manager.activeTab, 'all');
    assert.deepEqual(ids(manager.getCurrentPageVideos()), ['v1', 'r1']);
  }
});

test('select-all skips entries that cannot be downloaded', () => {
  const { manager } = loadBatch('/web/pages/home');
  manager.setVideos([video('v1'), video('blocked', 'media', { canDownload: false }), video('live', 'live')]);
  manager.selectAllCurrentPage(true);
  assert.deepEqual(ids(manager.getSelectedVideos()), ['v1']);
});

test('batch API receives only selections in the active tab', async () => {
  const { manager, sandbox, requests } = loadBatch();
  manager.setVideos([video('v1', 'media', {
    metricsSource: 'wechat_dom',
    metricsObservedAt: '2026-11-12T00:00:00.000Z',
    likeCount: 7,
    commentCount: 2,
    favCount: 3,
    forwardCount: 4
  }), video('r1', 'live_replay')]);
  manager.toggleSelect('v1', true);
  manager.toggleSelect('r1', true);
  await sandbox.__batch_download_selected__();
  assert.deepEqual(ids(requests[0].videos), ['v1']);
  assert.equal(requests[0].videos[0].metricsSource, 'wechat_dom');
  assert.deepEqual(requests[0].videos[0].metricValues, {
    likeCount: 7,
    commentCount: 2,
    favCount: 3,
    forwardCount: 4
  });
  assert.equal(manager.isDownloading, false);
  manager.setActiveTab('live_replay');
  await sandbox.__batch_download_selected__();
  assert.deepEqual(ids(requests[1].videos), ['r1']);
  assert.equal(manager.isDownloading, false);
});

test('picture tab separates picture feeds and submits image and audio payload to batch API', async () => {
  const { manager, sandbox, requests } = loadBatch();
  manager.setVideos([
    video('v1', 'media'),
    video('r1', 'live_replay'),
    video('p1', 'picture', {
      files: [{ url: 'https://finder.example/1.jpg' }, { url: 'https://finder.example/2.jpg' }],
      audio_url: 'https://finder.example/bgm.mp3',
      musicInfo: { name: '背景音乐', artist: '作者A', mediaStreamingUrl: 'https://finder.example/bgm.mp3' }
    })
  ]);
  assert.deepEqual(ids(manager.getVideosForTab('video')), ['v1']);
  assert.deepEqual(ids(manager.getVideosForTab('live_replay')), ['r1']);
  assert.deepEqual(ids(manager.getVideosForTab('picture')), ['p1']);
  assert.equal(manager.setActiveTab('picture'), true);
  manager.selectAllCurrentPage(true);
  await sandbox.__batch_download_selected__();
  assert.equal(requests.length, 1);
  assert.equal(requests[0].videos[0].isPicture, true);
  assert.deepEqual(requests[0].videos[0].pictureUrls, ['https://finder.example/1.jpg', 'https://finder.example/2.jpg']);
  assert.equal(requests[0].videos[0].audioUrl, 'https://finder.example/bgm.mp3');
  assert.equal(requests[0].videos[0].musicName, '背景音乐');
});
