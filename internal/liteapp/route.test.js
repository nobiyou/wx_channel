const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const source = fs.readFileSync(`${__dirname}/route.js`, 'utf8');
const origin = 'https://liteapp.weixin.qq.com';
const path = '/a/finder/wxaliteclient_v2-2026/pages/lite/home';
function environment(location = { origin, pathname: path }) {
  const root = { location };
  const context = vm.createContext({ globalThis: root });
  vm.runInContext(source, context);
  return { root, context, route: root.__wxChannelLiteAppRoute };
}

test('Finder routes derive the application prefix from the current location', () => {
  const { route } = environment();
  for (const appId of ['wxalite28e098851253e34f4777f7ca024236fd', 'wxaliteclient_v2-2026', 'wxalitex']) {
    for (const page of ['home', 'feed', 'profile', 's', 'account/like']) {
      const base = '/a/finder/' + appId, pathname = base + '/pages/lite/' + page;
      const result = route.resolve({ origin, pathname, search: '?session=private', hash: '#private' });
      assert.deepEqual(JSON.parse(JSON.stringify(result)), { appId, base, page, url: origin + pathname });
    }
  }
});

test('Finder route recognition keeps the trusted origin and path boundaries', () => {
  const { route } = environment();
  for (const location of [
    undefined, {}, { origin, pathname: null },
    ...['http://liteapp.weixin.qq.com', 'https://liteapp.weixin.qq.com.evil.test', 'https://example.com'].map(origin => ({ origin, pathname: path })),
    ...[
      '/a/other/wxaliteclient_v2-2026/pages/lite/home',
      '/a/finder/another-app/pages/lite/home',
      '/a/finder/wxalite/pages/lite/home',
      '/a/finder/wxalite' + 'a'.repeat(129) + '/pages/lite/home',
      path + '/', path + '/..', path + '%2felsewhere', path.replace('/pages/lite/', '/pages/other/'),
      path + '/x'.repeat(1024)
    ].map(pathname => ({ origin, pathname }))
  ]) assert.equal(route.resolve(location), null, JSON.stringify(location));
  assert.equal(environment({ origin: 'https://example.com', pathname: path }).route, undefined);
});

test('route bootstrap is idempotent and resolution follows subsequent navigation', () => {
  const { root, context, route } = environment();
  vm.runInContext(source, context);
  assert.equal(root.__wxChannelLiteAppRoute, route);
  root.location.pathname = path.replace('wxaliteclient_v2-2026', 'wxaliteanother');
  assert.equal(route.resolve(root.location).appId, 'wxaliteanother');
  root.location.origin = 'https://example.com';
  assert.equal(route.resolve(root.location), null);
});
