// Shared visual source for browser injection and native LiteApp controls.
(function (root) {
  'use strict';
  const svg = "<svg class=\"h-full w-full wx-home-download-icon\" xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\" viewBox=\"0 0 24 24\" fill=\"none\"><path fill-rule=\"evenodd\" clip-rule=\"evenodd\" d=\"M12 3C12.3314 3 12.6 3.26863 12.6 3.6V13.1515L15.5757 10.1757C15.8101 9.94142 16.1899 9.94142 16.4243 10.1757C16.6586 10.4101 16.6586 10.7899 16.4243 11.0243L12.4243 15.0243C12.1899 15.2586 11.8101 15.2586 11.5757 15.0243L7.57574 11.0243C7.34142 10.7899 7.34142 10.4101 7.57574 10.1757C7.81005 9.94142 8.18995 9.94142 8.42426 10.1757L11.4 13.1515V3.6C11.4 3.26863 11.6686 3 12 3ZM3.6 14.4C3.93137 14.4 4.2 14.6686 4.2 15V19.2C4.2 19.5314 4.46863 19.8 4.8 19.8H19.2C19.5314 19.8 19.8 19.5314 19.8 19.2V15C19.8 14.6686 20.0686 14.4 20.4 14.4C20.7314 14.4 21 14.6686 21 15V19.2C21 20.1941 20.1941 21 19.2 21H4.8C3.80589 21 3 20.1941 3 19.2V15C3 14.6686 3.26863 14.4 3.6 14.4Z\" fill=\"currentColor\"></path></svg>";
function positionHome(button, root) {
  if (!button) return;

  var searchIcon = root.document.querySelector('.home-header .search-bar .h-5.w-5') ||
    root.document.querySelector('.home-header .search-bar [class*="h-5"][class*="w-5"]') ||
    root.document.querySelector('.home-header .search-bar');
  var userIcon = root.document.querySelector('.home-header .pointer-events-auto.flex-initial.flex-shrink-0.pl-4 .h-5.w-5') ||
    root.document.querySelector('.home-header .pointer-events-auto.flex-initial.flex-shrink-0.pl-4 [class*="h-5"][class*="w-5"]');

  if (!searchIcon) {
    button.style.left = 'auto';
    button.style.top = '16px';
    button.style.right = '64px';
    return;
  }

  var searchRect = searchIcon.getBoundingClientRect();
  var left = searchRect.left - 28;

  if (userIcon) {
    var userRect = userIcon.getBoundingClientRect();
    var rightLimit = userRect.left - 24;
    if (left > rightLimit) {
      left = searchRect.left - 26;
    }
  }

  button.style.left = Math.max(16, left) + 'px';
  button.style.top = Math.max(8, searchRect.top) + 'px';
  button.style.right = 'auto';
}

  function copyText(value) {
    if (!value) return Promise.reject(new Error('no text'));
    const doc = root.document;
    if (doc && typeof doc.execCommand === 'function') {
      try {
        const textarea = doc.createElement('textarea');
        textarea.value = value;
        textarea.setAttribute('readonly', '');
        textarea.style.cssText = 'position:fixed;left:-9999px;top:-9999px;opacity:0;z-index:2147483647;';
        doc.body.appendChild(textarea);
        textarea.focus();
        textarea.select();
        textarea.setSelectionRange(0, textarea.value.length);
        const copied = doc.execCommand('copy') !== false;
        if (textarea.parentNode) textarea.parentNode.removeChild(textarea);
        if (copied) return Promise.resolve();
      } catch (_) {}
    }
    const nav = root.navigator;
    if (nav?.clipboard?.writeText) {
      return nav.clipboard.writeText(value);
    }
    return Promise.reject(new Error('clipboard failed'));
  }
  function copyWithSelection(value) {
    return new Promise((resolve, reject) => {
      let copied = false;
      const doc = root.document;
      if (!doc) return reject(new Error('no document'));
      const textarea = doc.createElement('textarea');
      textarea.value = value;
      textarea.setAttribute('readonly', '');
      textarea.style.cssText = 'position:fixed;left:-9999px;top:-9999px;opacity:0;z-index:2147483647;';
      doc.body.appendChild(textarea);
      try {
        textarea.focus();
        textarea.select();
        textarea.setSelectionRange(0, textarea.value.length);
        copied = doc.execCommand('copy') !== false;
      } catch (_) {}
      if (textarea.parentNode) textarea.parentNode.removeChild(textarea);
      if (copied) resolve(); else reject(new Error('clipboard failed'));
    });
  }

  function getVideoPageUrl(profile) {
    if (profile && profile.pageUrl && /^https?:\/\//i.test(profile.pageUrl) && !profile.pageUrl.includes('liteapp.weixin.qq.com')) return profile.pageUrl;
    if (profile && profile.shareUrl && /^https?:\/\//i.test(profile.shareUrl)) return profile.shareUrl;
    const id = (profile && (profile.id || profile.objectId || profile.feedId)) || '';
    const nonce = (profile && (profile.nonce_id || profile.nonceId || profile.objectNonceId)) || '';
    if (typeof root.location !== 'undefined' && root.location.href) {
      if (root.location.pathname && (root.location.pathname.includes('/pages/feed') || root.location.pathname.includes('/pages/home'))) {
        if (!id || root.location.href.indexOf(id) !== -1 || root.location.search.includes('oid=')) {
          if (!root.location.host.includes('liteapp.weixin.qq.com')) {
            return root.location.href;
          }
        }
      }
    }
    if (id) {
      let base = 'https://channels.weixin.qq.com/web/pages/feed?oid=' + encodeURIComponent(id);
      if (nonce) base += '&nid=' + encodeURIComponent(nonce);
      base += '&objectId=' + encodeURIComponent(id);
      if (nonce) base += '&nonceId=' + encodeURIComponent(nonce);
      return base;
    }
    return (typeof root.location !== 'undefined' && root.location.href && !root.location.host.includes('liteapp.weixin.qq.com')) ? root.location.href : '';
  }

  function getDecryptedVideoUrl(profile) {
    if (!profile) return '';
    const rawUrl = (typeof root.__wx_channels_get_original_video_url__ === 'function' ? root.__wx_channels_get_original_video_url__(profile) : '') || profile.url || profile.videoUrl || (profile.media && (profile.media.fullUrl || profile.media.url)) || '';
    if (!rawUrl) return '';
    const key = profile.key || profile.decodeKey || profile.decryptKey || (profile.media && (profile.media.decodeKey || profile.media.decryptKey)) || '';
    if (!key) return rawUrl;
    let origin = 'http://127.0.0.1:2025';
    if (typeof root.__wx_channels_server_origin__ === 'string' && root.__wx_channels_server_origin__) {
      origin = root.__wx_channels_server_origin__;
    }
    return origin + '/api/video/play?url=' + encodeURIComponent(rawUrl) + '&key=' + encodeURIComponent(key);
  }

  function showOptions(options) {
    const document = root.document, profile = options.profile;
    document.getElementById('wx-download-menu')?.remove();
    document.getElementById('wx-download-overlay')?.remove();
    const menu = document.createElement('div'), overlay = document.createElement('div');
    menu.id = 'wx-download-menu'; menu.style.cssText = root.__wxDownloadUI.menuStyle + 'max-height:calc(100vh - 80px);overflow-y:auto;max-width:calc(100vw - 32px);';
    menu.setAttribute('role', 'dialog'); menu.setAttribute('aria-label', options.title || '下载选项'); menu.tabIndex = -1; menu.style.outline = 'none';
    const escape = value => String(value || '').replace(/[&<>"']/g, char => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
    const title = String(profile.title || '未知视频');
    const isPicture = !!(profile && (profile.type === 'picture' || profile.objectDesc?.mediaType === 2));
    const musicInfo = profile?.musicInfo || profile?.objectDesc?.followPostInfo?.musicInfo || profile?.objectDesc?.follow_post_info?.music_info;
    const audioName = profile?.musicName || musicInfo?.name || musicInfo?.songName || '';
    let descText = options.description || '';
    if (isPicture && audioName && !descText.includes('音频')) {
      descText += (descText ? ' · ' : '') + '🎵 音频: ' + String(audioName).slice(0, 24);
    }
    let html = '<div style="padding:16px 20px;border-bottom:1px solid rgba(255,255,255,0.08);"><div style="font-size:15px;font-weight:500;color:#fff;margin-bottom:8px;">' + escape(options.title || '下载选项') + '</div>';
    if (descText) html += '<div style="font-size:12px;color:#07c160;margin-bottom:6px;line-height:1.4;">' + escape(descText) + '</div>';
    html += '<div style="font-size:13px;color:#999;line-height:1.4;">' + escape(title.length > 30 ? title.slice(0,30) + '...' : title) + '</div></div><div style="padding:16px 20px;">';
    if (!options.hasOriginal && !isPicture) html += '<div style="margin-bottom:12px;font-size:12px;color:#f0ad4e;line-height:1.4;">微信当前未返回原始流，默认使用最高可用画质。</div>';
    const specs = Array.isArray(profile.spec) ? profile.spec : [];
    if (specs.length) html += '<div style="margin-bottom:12px;font-size:12px;color:#999;">选择画质:</div>';
    const neutral = 'rgba(255,255,255,0.08)', green = 'rgba(7,193,96,0.15)';
    function option(className, label, index, primary) {
      return '<button type="button" class="' + className + '" data-index="' + index + '" style="display:block;width:100%;border:0;color:' + (primary ? '#07c160' : 'inherit') + ';padding:10px 16px;margin:8px 0;background:' + (primary ? green : neutral) + ';border-radius:6px;cursor:pointer;text-align:center;transition:background 0.2s;font-size:13px;font-family:inherit;' + (primary ? 'font-weight:500;' : '') + '">' + escape(label) + '</button>';
    }
    html += option('download-option', options.primaryLabel, -1, isPicture || specs.length > 0);
    specs.forEach((spec, index) => { html += option('download-option', (spec.fileFormat || '画质' + (index + 1)) + (spec.width && spec.height ? ' (' + spec.width + 'x' + spec.height + ')' : ''), index, false); });
    html += option('download-cover', '下载封面', -1, !isPicture);
    if (!isPicture) html += option('copy-decrypted-link', '复制解密播放链接 (浏览器播放)', -1, false);
    if (options.onExport) html += option('export-raw-json', '导出原始JSON', -1, false);
    html += '</div><div style="padding:12px 20px;border-top:1px solid rgba(255,255,255,0.08);"><button type="button" class="close-menu" style="display:block;width:100%;border:0;background:transparent;padding:8px;text-align:center;cursor:pointer;color:#999;font-size:13px;font-family:inherit;">取消</button></div>';
    menu.innerHTML = html;
    overlay.id = 'wx-download-overlay'; overlay.style.cssText = 'position:fixed;top:0;left:0;right:0;bottom:0;background:rgba(0,0,0,0.5);z-index:99998;';
    document.body.appendChild(overlay); document.body.appendChild(menu);
    const rect = options.anchor?.getBoundingClientRect();
    if (rect) { menu.style.left = Math.max(16,Math.min(rect.right - 280,root.innerWidth - 296)) + 'px'; menu.style.top = Math.max(56,rect.bottom + 12) + 'px'; }
    else { menu.style.right = '20px'; menu.style.top = '60px'; }
    let closed = false;
    function close() { if (closed) return; closed = true; menu.remove(); overlay.remove(); options.onClose?.(); options.anchor?.focus(); }
    function bind(element, handler, primary) {
      element.onmouseover = () => { element.style.background = primary ? 'rgba(7,193,96,0.25)' : 'rgba(255,255,255,0.15)'; };
      element.onmouseout = () => { element.style.background = primary ? green : neutral; };
      element.onclick = event => { event.preventDefault(); event.stopPropagation(); if (closed || options.trustedOnly && !event.isTrusted) return; handler(); close(); };
    }
    menu.querySelectorAll('.download-option').forEach((element,index) => bind(element,() => options.onVideo(index ? specs[index - 1] : null),index === 0 && (isPicture || specs.length > 0)));
    bind(menu.querySelector('.download-cover'),options.onCover,!isPicture);

    const copyDecryptedLinkBtn = menu.querySelector('.copy-decrypted-link');
    if (copyDecryptedLinkBtn) {
      bind(copyDecryptedLinkBtn, () => {
        if (typeof options.onCopyDecryptedLink === 'function') {
          options.onCopyDecryptedLink();
          return;
        }
        const decUrl = (typeof options.getDecryptedVideoUrl === 'function' ? options.getDecryptedVideoUrl(profile) : '') || getDecryptedVideoUrl(profile);
        if (decUrl) {
          copyText(decUrl).then(() => {
            if (typeof root.__wx_log === 'function') root.__wx_log({ level: 'info', msg: '✅ 解密播放链接已复制 (可直接在浏览器播放)' });
          }).catch(() => {
            if (typeof root.__wx_log === 'function') root.__wx_log({ level: 'error', msg: '❌ 复制解密播放链接失败' });
          });
        } else if (typeof root.__wx_log === 'function') {
          root.__wx_log({ level: 'warn', msg: '⚠️ 未找到视频链接' });
        }
      }, false);
    }
    if (options.onExport) bind(menu.querySelector('.export-raw-json'),options.onExport,false);
    bind(menu.querySelector('.close-menu'),() => {},false);
    overlay.onclick = close;
    menu.onkeydown = event => { if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close(); } };
    menu.focus();
    return { close, get visible() { return !closed; } };
  }

  function progressText(data) {
    if (!data || !Number.isFinite(data.downloaded) || data.downloaded < 0 || !Number.isFinite(data.total) || data.total < 0) return '';
    const mb = value => (value / (1024 * 1024)).toFixed(1);
    const percentage = Number.isFinite(data.percentage) ? Math.max(0, Math.min(100, data.percentage)) : data.total > 0 ? Math.min(100, data.downloaded / data.total * 100) : 0;
    let text = data.total > 0 ? percentage.toFixed(1) + '% ' + mb(data.downloaded) + '/' + mb(data.total) + ' MB' : mb(data.downloaded) + ' MB';
    if (Number.isFinite(data.speed) && data.speed > 0) text += ' ' + mb(data.speed) + ' MB/s';
    return text;
  }

  root.__wxDownloadUI = Object.freeze({
    homeIconStyle: "position:fixed;z-index:99997;display:flex;align-items:center;justify-content:center;width:20px;height:20px;color:rgba(255,255,255,0.5);cursor:pointer;transition:color 0.2s, opacity 0.2s, transform 0.2s;user-select:none",
    toolbarIconStyle: "display:flex;align-items:center;justify-content:center;color:rgba(255,255,255,0.5);transition:color 0.2s ease, opacity 0.2s ease;margin-right:16px",
    menuStyle: "position:fixed;z-index:99999;background:#2b2b2b;color:#e5e5e5;border-radius:8px;padding:0;width:280px;box-shadow:0 8px 24px rgba(0,0,0,0.5);font-family:-apple-system,BlinkMacSystemFont,\"Segoe UI\",Roboto,\"Helvetica Neue\",Arial,sans-serif;font-size:14px;",
    listStyle: "position:fixed;top:60px;right:20px;background:#2b2b2b;color:#e5e5e5;padding:0;border-radius:8px;z-index:99999;font-family:-apple-system,BlinkMacSystemFont,\"Segoe UI\",Roboto,\"Helvetica Neue\",Arial,sans-serif;font-size:14px;width:450px;max-width:calc(100vw - 40px);max-height:80vh;box-shadow:0 8px 24px rgba(0,0,0,0.5);overflow:hidden;",
    rowStyle: "display:flex;align-items:flex-start;padding:8px;background:rgba(255,255,255,0.05);border-radius:6px;cursor:pointer;transition:background 0.2s;gap:10px;",
    positionHome,
    progressText,
    showOptions,
    copyText,
    getVideoPageUrl,
    getDecryptedVideoUrl,
    icon(size, classes) { return svg.replace(/width="20" height="20"/, 'width="' + size + '" height="' + size + '"').replace('h-full w-full wx-home-download-icon', classes || ''); }
  });
})(globalThis);
