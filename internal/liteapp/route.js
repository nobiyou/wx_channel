// One route recognizer for native discovery, page controls and search.
(function (root) {
  'use strict';
  const origin = 'https://liteapp.weixin.qq.com', version = 1;
  if (root.location?.origin !== origin || root.__wxChannelLiteAppRoute?.version === version) return;
  function resolve(location) {
    if (location?.origin !== origin || typeof location.pathname !== 'string' || location.pathname.length > 2048) return null;
    const match = /^\/a\/finder\/(wxalite[A-Za-z0-9_-]{1,128})\/pages\/lite\/([A-Za-z0-9_-]+(?:\/[A-Za-z0-9_-]+)*)$/.exec(location.pathname);
    if (!match) return null;
    const base = '/a/finder/' + match[1];
    return { appId: match[1], base, page: match[2], url: origin + location.pathname };
  }
  root.__wxChannelLiteAppRoute = Object.freeze({ version, resolve });
})(globalThis);
