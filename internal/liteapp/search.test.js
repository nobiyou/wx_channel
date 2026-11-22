const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function environment(api, comments) {
  const chunks = [[[965], { 87318: function () { const path = '/cgi-bin/micromsg-bin/pc_findersearch'; return path + 'finderSearch'; } }]];
  chunks.push = function (entry) { entry[2](() => ({ u8: api, mh: comments })); return Array.prototype.push.call(this, entry); };
  const timers = new Map();
  const root = { location: { origin: 'https://liteapp.weixin.qq.com', pathname: '/a/finder/wxalite28e098851253e34f4777f7ca024236fd/pages/lite/home' },
    document: { getElementById: () => ({ __vue_app__: {} }) }, webpackChunk: chunks,
    setTimeout(fn) { timers.set(1,fn); return 1; }, clearTimeout(id) { timers.delete(id); } };
  const context={globalThis:root,URL};
  vm.runInNewContext(fs.readFileSync(`${__dirname}/route.js`, 'utf8'),context);
  vm.runInNewContext(fs.readFileSync(`${__dirname}/search.js`, 'utf8'),context);
  return { root, api: root.__wxChannelLiteAppSearch, timers };
}
const settle = () => new Promise(resolve => setImmediate(resolve));

test('native comments use the comment export with exact root/reply IDs and decoded cursors', async () => {
  for (const reply of [false,true]) {
    const calls=[],env=environment({}, {async finderGetCommentList(payload) { calls.push(payload); return {errCode:0,data:{commentInfo:[{commentId:'18446744073709551615',content:'评论'}],lastBuffer:''}}; }});
    const comments={object_id:'18446744073709551614',nonce_id:reply?'':'nonce',comment_id:reply?'18446744073709551613':'',next_marker:encodeURIComponent('cursor+/%')};
    const tick=env.api.tick([{request_id:'comments-1',comments,timeout_ms:1000}],[]);
    assert.equal(tick.ready,false); assert.equal(tick.comments_ready,true);
    await settle(); assert.equal(calls.length,1);
    assert.equal(calls[0].objectId,comments.object_id); assert.equal(calls[0].lastBuffer,'cursor+/%');
    assert.equal(calls[0].direction,2); assert.equal(calls[0].identityScene,2);
    if(reply) assert.equal(calls[0].rootCommentId,comments.comment_id);
    else { assert.equal(calls[0].objectNonceId,'nonce'); assert.ok(calls[0].finderBasereq); }
    const response=env.api.tick([],[]).responses[0];
    assert.equal(JSON.parse(response.raw).data.commentInfo[0].commentId,'18446744073709551615');
  }
});

test('invalid comment identities and cancelled replies cannot produce data', async () => {
  let complete; const calls=[];
  const env=environment({}, {finderGetCommentList(payload){calls.push(payload);return new Promise(resolve=>{complete=resolve;});}});
  const invalid=env.api.tick([{request_id:'invalid',comments:{object_id:'1'},timeout_ms:1000}],[]);
  assert.equal(invalid.responses[0].error,'invalid_request');await settle();assert.equal(calls.length,0);
  env.api.tick([{request_id:'cancel-comment',comments:{object_id:'1',comment_id:'2'},timeout_ms:1000}],[]);await settle();
  env.api.tick([],['cancel-comment']);complete({errCode:0,data:{commentInfo:[]}});await settle();
  assert.equal(env.api.tick([],[]).responses.length,0);
});

test('search uses the existing scene mapping and cursor, preserving exact IDs', async () => {
  for (const type of [1, 3]) {
    const calls = [], env = environment({ async finderSearch(payload) { calls.push(payload); return { errCode: 0, data: { objectList: [{ id: '18446744073709551615' }] } }; } });
    const command = { request_id: 'request-1', keyword: '测试', type, next_marker: encodeURIComponent('cursor+/%'), timeout_ms: 1000 };
    assert.equal(env.api.tick([command], []).ready, true);
    env.api.tick([command], []); await settle();
    assert.equal(calls.length, 1);
    assert.equal(calls[0].scene, type === 3 ? 19 : 13);
    assert.equal(calls[0].lastBuff, 'cursor+/%'); assert.equal(calls[0].lastBuffer, 'cursor+/%');
    const result = env.api.tick([], []).responses[0];
    assert.equal(result.request_id, command.request_id);
    assert.equal(JSON.parse(result.raw).data.objectList[0].id, '18446744073709551615');
    assert.equal(env.api.tick([], []).responses.length, 0);
  }
});

test('cancel and disposal discard a late native response', async () => {
  for (const mode of ['cancel', 'dispose']) {
    let complete;
    const env = environment({ finderSearch() { return new Promise(resolve => { complete = resolve; }); } });
    env.api.tick([{ request_id: 'cancelled', keyword: '测试', type: 1, timeout_ms: 1000 }], []);
    await settle();
    if (mode === 'cancel') env.api.tick([], ['cancelled']); else env.api.dispose();
    complete({ errCode: 0, data: { infoList: [] } }); await settle();
    if (mode === 'cancel') assert.equal(env.api.tick([], []).responses.length, 0);
    else { assert.equal(env.root.__wxChannelLiteAppSearch, undefined); assert.equal(env.timers.size, 0); }
  }
});

test('unsupported pages and unavailable modules never advertise search readiness', () => {
  const env = environment({}); assert.equal(env.api.tick([], []).ready, false);
  const other = environment({ finderSearch() { throw new Error('must not be invoked'); } });
  other.root.location.origin = 'https://example.com';
  assert.equal(other.api.tick([], []).ready, false);
  assert.equal(other.root.__wxChannelLiteAppSearch, undefined);
  const noVue = environment({ finderSearch() { throw new Error('must not be invoked'); } });
  noVue.root.document.getElementById = () => ({});
  assert.equal(noVue.api.tick([], []).ready, false);
});

test('the existing 100 character search limit counts Unicode characters', async () => {
  const calls = [], env = environment({ async finderSearch(payload) { calls.push(payload); return { errCode: 0, data: { objectList: [] } }; } });
  const keyword = '😀'.repeat(100);
  const tick = env.api.tick([{ request_id: 'unicode', keyword, type: 3, timeout_ms: 1000 }], []);
  await settle();
  assert.equal(tick.responses.length, 0);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].query, keyword);
});

test('search remains usable under a different Finder application ID', async () => {
  for(const app of ['wxalite0123456789abcdef0123456789abcdef','wxaliteclient_v2-2026']) {
    const calls=[],env=environment({async finderSearch(payload) {calls.push(payload);return {errCode:0};}});
    env.root.location.pathname=`/a/finder/${app}/pages/lite/s`;
    assert.equal(env.api.tick([{request_id:'dynamic-app',keyword:'测试',type:3,timeout_ms:1000}],[]).ready,true);
    await settle(); assert.equal(calls.length,1);
  }
});

test('native user_page and feed_profile use dynamically discovered methods and correct payloads', async () => {
  const userPageCalls = [];
  const feedProfileCalls = [];
  const env = environment({
    async finderUserPage(payload) {
      userPageCalls.push(payload);
      return { errCode: 0, data: { objectList: [{ id: 'feed-user-1' }] } };
    },
    async finderGetCommentDetail(payload) {
      feedProfileCalls.push(payload);
      return { errCode: 0, data: { object: { id: 'feed-detail-1' } } };
    }
  });

  const tick = env.api.tick([
    { request_id: 'up-1', user_page: { username: 'user_v_test', next_marker: encodeURIComponent('up-cursor') }, timeout_ms: 1000 },
    { request_id: 'fp-1', feed_profile: { object_id: 'feed-detail-1', nonce_id: 'nonce-fp-1' }, timeout_ms: 1000 }
  ], []);

  assert.equal(tick.userpage_ready, true);
  assert.equal(tick.detail_ready, true);
  await settle();

  assert.equal(userPageCalls.length, 1);
  assert.equal(userPageCalls[0].username, 'user_v_test');
  assert.equal(userPageCalls[0].lastBuffer, 'up-cursor');
  assert.ok(userPageCalls[0].finderBasereq);

  assert.equal(feedProfileCalls.length, 1);
  assert.equal(feedProfileCalls[0].objectId, 'feed-detail-1');
  assert.equal(feedProfileCalls[0].objectNonceId, 'nonce-fp-1');
  assert.ok(feedProfileCalls[0].finderBasereq);

  const r1 = env.api.tick([], []).responses;
  const r2 = env.api.tick([], []).responses;
  const responses = [...r1, ...r2];
  assert.equal(responses.length, 2);
  const upResp = responses.find(r => r.request_id === 'up-1');
  const fpResp = responses.find(r => r.request_id === 'fp-1');
  assert.ok(upResp && JSON.parse(upResp.raw).data.objectList[0].id === 'feed-user-1');
  assert.ok(fpResp && JSON.parse(fpResp.raw).data.object.id === 'feed-detail-1');
});
