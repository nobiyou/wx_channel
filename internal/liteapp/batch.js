// The embedded placeholder is replaced with the original batch component.
(function (root) {
  'use strict';
  const version = 4;
  if (root.__wxChannelLiteAppBatch?.version === version) return;
  root.__wxChannelLiteAppBatch?.dispose();
  const window = root, document = root.document, location = root.location, navigator = root.navigator;
  const __wxDownloadUI = root.__wxDownloadUI;
  let handlers, seen = new Map(), lastPage = '', notice;
  function __wx_log(entry) {
    console.log('[LiteApp]', entry.msg);
    if (notice) { notice.textContent = entry.msg; notice.style.display = ''; }
  }
  /*__WX_DOWNLOAD_JS__*/
  /*__WX_BATCH_DOWNLOAD_JS__*/
  const __wx_batch_download_manager__ = window.__wx_batch_download_manager__;
  const manager = __wx_batch_download_manager__;
  function describe(raw) {
    const source = JSON.parse(raw), desc = source.objectDesc || {}, mediaList = desc.media || [], media = mediaList[0] || {};
    const musicInfo = desc.followPostInfo?.musicInfo || desc.follow_post_info?.music_info || null;
    const audioInfo = desc.audioInfo || desc.audio_info || null;
    const audioUrl = (musicInfo && (musicInfo.mediaStreamingUrl || musicInfo.media_streaming_url)) ||
      (audioInfo && (audioInfo.audioUrl || audioInfo.audio_url || audioInfo.url)) || '';
    const musicName = (musicInfo && (musicInfo.name || musicInfo.songName)) ||
      (audioInfo && (audioInfo.songName || audioInfo.song_name || audioInfo.name)) || '';
    if (desc.mediaType === 2) {
      const profile = {
        ...source,
        type: 'picture',
        media,
        files: mediaList,
        spec: [],
        title: desc.description || '无标题',
        url: media.url || '',
        key: '',
        thumbUrl: media.thumbUrl || media.coverUrl || '',
        audio_url: audioUrl,
        musicInfo,
        musicName
      };
      const label = '打包下载图文 (' + mediaList.length + '张图片' + (audioUrl ? ' + 音频' : '') + ')';
      return { profile, hasOriginal: true, primaryLabel: label, primaryFormat: 'picture_zip' };
    }
    const profile = { ...source, media, spec: media.spec || [], title: desc.description || '无标题',
      url: __wx_channels_join_video_url_parts__(media.url,media.urlToken), key: media.decodeKey || '', thumbUrl: media.thumbUrl || media.coverUrl || '',
      audio_url: audioUrl, musicInfo, musicName };
    const hasOriginal = __wx_channels_has_true_original__(profile);
    return { profile, hasOriginal, primaryLabel: __wx_channels_primary_download_label__(profile),
      primaryFormat: hasOriginal ? 'original' : __wx_channels_get_best_available_spec__(profile)?.fileFormat || 'original' };
  }
  function videos(cards) {
    return cards.map(({ feed, component }) => {
      const described = describe(handlers.snapshot(feed)).profile;
      const video = { ...described, type: feed.objectDesc?.mediaType === 2 ? 'picture' : 'media',
        createtime: feed.createtime || feed.createTime || 0 };
      Object.defineProperty(video, '__component', { value: component });
      return video;
    });
  }
  manager.downloadSelected = async (selected, force, progress) => {
    const operation = handlers, jobs = operation.prepare(selected), summary = { done: 0, failed: 0, cancelled: false };
    manager.abortController = { abort() { summary.cancelled = true; operation.cancel(); } };
    progress(0, jobs.length, 0);
    try {
      for (const job of jobs) {
        if (summary.cancelled) break;
        const state = await operation.download(job, force, { action: 'video', file_format: describe(JSON.stringify(job)).primaryFormat });
        if (state === 'cancelled') summary.cancelled = true;
        else if (state === 'completed') summary.done++;
        else summary.failed++;
        progress(summary.done, jobs.length, summary.failed);
        if (!operation.current()) summary.cancelled = true;
      }
      return summary;
    } finally { manager.abortController = null; }
  };
  function panel() { return document.getElementById('wx-batch-download-ui'); }
  function hide() {
    __close_batch_download_ui__();
    handlers?.closed();
  }
  function show(cards, callbacks, page) {
    handlers = callbacks;
    const entries = videos(cards);
    if (!manager.isDownloading) {
      seen = new Map(entries.map(video => [video.id, JSON.stringify(video)]));
      lastPage = page;
    }
    __show_batch_download_ui__(entries, '视频列表');
    const ui = panel();
    ui.setAttribute('aria-label', '选择当前页已加载视频下载');
    ui.onkeydown = event => { if (event.key === 'Escape') { event.stopPropagation(); hide(); } };
    notice = document.createElement('div'); notice.id = 'batch-runtime-notice';
    notice.style.cssText = 'display:none;padding:0 20px 12px;color:#999;font-size:12px;';
    notice.setAttribute('role', 'status');
    if (!document.getElementById(notice.id)) ui.appendChild(notice);
    else notice = document.getElementById(notice.id);
    bindControls();
    document.getElementById('batch-close-icon').focus();
  }
  function bindControls() {
    const start = document.getElementById('batch-download-btn');
    if (!start) return;
    start.onclick = event => { event.preventDefault(); event.stopPropagation(); if (event.isTrusted && !manager.isDownloading) __batch_download_selected__(); };
    document.getElementById('batch-force-redownload').checked = manager.forceRedownload;
    document.getElementById('batch-close-icon').onclick = hide;
    document.getElementById('batch-close-icon').setAttribute('role', 'button');
    document.getElementById('batch-close-icon').tabIndex = 0;
    document.getElementById('batch-close-icon').onkeydown = event => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); hide(); } };
  }
  manager.onControlsReady = bindControls;
  function sync(cards, page) {
    if (!panel() || lastPage !== page) return;
    const entries = videos(cards), ids = new Set(entries.map(video => video.id));
    const existing = new Map(manager.videos.map(video => [video.id, video]));
    let changed = manager.videos.some(video => !ids.has(video.id));
    manager.videos = manager.videos.filter(video => ids.has(video.id));
    for (const video of entries) {
      const value = JSON.stringify(video);
      if (seen.get(video.id) === value) continue;
      if (existing.has(video.id)) Object.assign(existing.get(video.id), video);
      else if (!seen.has(video.id)) manager.videos.push(video);
      seen.set(video.id, value); changed = true;
    }
    for (const id of Object.keys(manager.selectedItems)) if (!ids.has(id)) delete manager.selectedItems[id];
    if (changed && manager.isVisible) __render_batch_video_list__();
  }
  function dispose() {
    manager.abortController?.abort();
    manager.isVisible = false;
    panel()?.remove(); notice = null; seen.clear();
    document.removeEventListener('wx_download_progress', __handle_download_progress__);
  }
  root.__wxChannelLiteAppBatch = { version, show, sync, hide, dispose, describe,
    progress(detail) { __handle_download_progress__({ detail }); },
    get visible() { return manager.isVisible; }, get downloading() { return manager.isDownloading; } };
})(globalThis);
