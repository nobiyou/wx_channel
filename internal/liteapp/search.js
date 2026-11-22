(function (root) {
  'use strict';
  const key = '__wxChannelLiteAppSearch', version = 4;
  if (root[key]?.version === version) return;
  root[key]?.dispose();
  const runs = new Map();
  let api, lease, disposed = false;
  function supported() {
    return !!root.__wxChannelLiteAppRoute?.resolve(root.location) &&
      !!root.document.getElementById('app')?.__vue_app__;
  }
  function findMethod(target, name) {
    if (!target || typeof target !== 'object') return null;
    if (typeof target[name] === 'function') return target[name].bind(target);
    for (const k of Object.keys(target)) {
      const sub = target[k];
      if (sub && typeof sub === 'object' && typeof sub[name] === 'function') {
        return sub[name].bind(sub);
      }
    }
    return null;
  }
  function resolveAPI() {
    if (api) return true;
    const queue = root.webpackChunk, factory = queue?.map?.(chunk => chunk[1]?.[87318]).find(Boolean);
    // This is the observed Finder package's exported API, not an inferred
    // object found by traversing arbitrary application memory.
    if (typeof factory !== 'function' || !String(factory).includes('finderSearch') ||
      !String(factory).includes('/cgi-bin/micromsg-bin/pc_findersearch')) return false;
    let exports;
    const entry = [['wx-channel-search-' + Date.now()], {}, require => { exports = require(87318); }];
    queue.push(entry); if (queue.at(-1) === entry) queue.pop();
    const searchFn = typeof exports?.u8?.finderSearch === 'function' ? exports.u8.finderSearch.bind(exports.u8) : findMethod(exports, 'finderSearch');
    const commentsFn = typeof exports?.mh?.finderGetCommentList === 'function' ? exports.mh.finderGetCommentList.bind(exports.mh) : findMethod(exports, 'finderGetCommentList');
    const userPageFn = findMethod(exports, 'finderUserPage');
    const commentDetailFn = findMethod(exports, 'finderGetCommentDetail');
    if (!searchFn && !commentsFn && !userPageFn && !commentDetailFn) return false;
    api = {
      search: searchFn ? { finderSearch: searchFn } : null,
      comments: commentsFn ? { finderGetCommentList: commentsFn } : null,
      userPage: userPageFn,
      commentDetail: commentDetailFn
    };
    return true;
  }
  function dispose() {
    disposed = true; root.clearTimeout(lease); runs.clear(); api = null;
    if (root[key] === control) delete root[key];
  }
  function tick(commands, cancelled) {
    if (disposed || !supported()) { dispose(); return { ready: false, responses: [] }; }
    root.clearTimeout(lease); lease = root.setTimeout(dispose, 7000);
    const loaded = resolveAPI();
    const ready = loaded && typeof api?.search?.finderSearch === 'function';
    const comments_ready = loaded && typeof api?.comments?.finderGetCommentList === 'function';
    const userpage_ready = loaded && typeof api?.userPage === 'function';
    const detail_ready = loaded && typeof api?.commentDetail === 'function';
    const now = Date.now(), responses = [];
    for (const id of cancelled || []) runs.delete(id);
    for (const [id, run] of runs) {
      if (run.result) { responses.push(run.result); runs.delete(id); break; }
      if (run.deadline <= now) { runs.delete(id); responses.push({ request_id: id, error: 'timeout' }); break; }
    }
    for (const command of commands || []) {
      const id = command?.request_id;
      const comment = command?.comments;
      const userPage = command?.user_page;
      const feedProfile = command?.feed_profile;
      const validComments = comment && typeof comment.object_id === 'string' && comment.object_id.length > 0 && comment.object_id.length <= 200 &&
        [comment.nonce_id || '', comment.comment_id || '', comment.next_marker || ''].every(value => typeof value === 'string') &&
        !!(comment.nonce_id || comment.comment_id) && (comment.nonce_id || '').length <= 512 && (comment.comment_id || '').length <= 200 && (comment.next_marker || '').length <= 8192 &&
        !command.keyword && !command.type && !command.next_marker && !userPage && !feedProfile;
      const validUserPage = userPage && typeof userPage.username === 'string' && userPage.username.length > 0 && userPage.username.length <= 100 &&
        typeof (userPage.next_marker || '') === 'string' && (userPage.next_marker || '').length <= 8192 &&
        !comment && !command.keyword && !command.type && !command.next_marker && !feedProfile;
      const validFeedProfile = feedProfile && typeof feedProfile.object_id === 'string' && feedProfile.object_id.length > 0 && feedProfile.object_id.length <= 200 &&
        typeof (feedProfile.nonce_id || '') === 'string' && (feedProfile.nonce_id || '').length <= 512 &&
        !comment && !userPage && !command.keyword && !command.type && !command.next_marker;
      const validSearch = typeof command.keyword === 'string' && command.keyword && Array.from(command.keyword).length <= 100 &&
        [1,3].includes(command.type) && typeof (command.next_marker || '') === 'string' && (command.next_marker || '').length <= 8192 &&
        !comment && !userPage && !feedProfile;

      const hasCapability = comment ? comments_ready : userPage ? userpage_ready : feedProfile ? detail_ready : ready;
      const isValid = comment ? validComments : userPage ? validUserPage : feedProfile ? validFeedProfile : validSearch;

      if (!hasCapability || typeof id !== 'string' || !/^[a-zA-Z0-9-]{1,100}$/.test(id) || runs.has(id)) continue;
      if (runs.size >= 8 || !isValid || !Number.isFinite(command.timeout_ms) || command.timeout_ms <= 0 || command.timeout_ms > 60000) {
        responses.push({ request_id: id, error: 'invalid_request' }); continue;
      }
      const run = { deadline: now + command.timeout_ms };
      runs.set(id, run);
      Promise.resolve().then(() => {
        if (disposed || runs.get(id) !== run) return null;
        if (comment) {
          const payload = { objectId: comment.object_id, direction: 2, identityScene: 2,
            lastBuffer: comment.next_marker ? decodeURIComponent(comment.next_marker) : undefined };
          if (comment.comment_id) payload.rootCommentId = comment.comment_id;
          else Object.assign(payload, { finderBasereq: { objectBaseInfos: [] }, objectNonceId: comment.nonce_id, enterSessionId: String(Date.now()) });
          return Promise.resolve(api.comments.finderGetCommentList(payload)).then(value => ({ ...value, payload }));
        }
        if (userPage) {
          const cursor = userPage.next_marker ? decodeURIComponent(userPage.next_marker) : '';
          const payload = {
            finderBasereq: { objectBaseInfos: [] },
            username: userPage.username,
            lastBuffer: cursor || undefined,
            lastBuff: cursor || undefined
          };
          return Promise.resolve(api.userPage(payload)).then(value => ({ ...value, payload }));
        }
        if (feedProfile) {
          const payload = {
            finderBasereq: { objectBaseInfos: [] },
            objectId: feedProfile.object_id,
            objectNonceId: feedProfile.nonce_id
          };
          return Promise.resolve(api.commentDetail(payload)).then(value => ({ ...value, payload }));
        }
        const cursor = command.next_marker ? decodeURIComponent(command.next_marker) : '';
        const payload = { query: command.keyword, scene: command.type === 3 ? 19 : 13,
          requestId: String(Date.now()), lastBuffer: cursor, lastBuff: cursor };
        return api.search.finderSearch(payload).then(value => ({ ...value, payload }));
      }).then(value => {
        if (disposed || runs.get(id) !== run) return;
        const raw = JSON.stringify(value);
        run.result = typeof raw === 'string' && raw.length <= (2 << 20) ? { request_id: id, raw } : { request_id: id, error: 'response_too_large' };
      }).catch(() => {
        if (!disposed && runs.get(id) === run) run.result = { request_id: id, error: 'query_failed' };
      });
    }
    return { ready, comments_ready, userpage_ready, detail_ready, responses };
  }
  const control = { version, tick, dispose };
  root[key] = control;
})(globalThis);
