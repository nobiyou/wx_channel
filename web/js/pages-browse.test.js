const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {test} = require('node:test');
const assert = require('node:assert/strict');

function loadConsoleBrowse() {
    const html = fs.readFileSync(path.join(__dirname, '../console.html'), 'utf8');
    assert.match(html, /src="js\/pages-browse\.js\?/);
    const requests = [], messages = [];
    const sandbox = {
        console, URL, Set,
        document: {getElementById() { return {checked:false}; }, addEventListener() {}},
        escapeHtml: s => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g,'&quot;'),
        formatBytes: n => String(n),
        showMessage: (text, type) => messages.push({text,type}),
        ApiClient: {async addToQueue(videos) { requests.push(JSON.parse(JSON.stringify(videos))); }},
    };
    sandbox.window = sandbox;
    vm.createContext(sandbox);
    vm.runInContext(fs.readFileSync(path.join(__dirname,'pages-browse.js'),'utf8'),sandbox);
    vm.runInContext('renderBrowseTable = () => {}; updateBrowseBatchActions = () => {};', sandbox);
    return {sandbox, requests, messages, evaluate: script => vm.runInContext(script,sandbox)};
}

test('actual console history route uses matching size for single and selected records', async () => {
    const {sandbox,requests,messages,evaluate} = loadConsoleBrowse();
    const original = {fileFormat:'original', videoUrl:'https://example.test/full',size:94,resolution:'1080x1920'};
    const best = {fileFormat:'best',videoUrl:'https://example.test/base?X-snsvideoflag=best',size:11,resolution:'720x1280'};
    const unknown = {fileFormat:'unknown',videoUrl:'https://example.test/base?X-snsvideoflag=unknown',size:0};
    const legacy = {id:'legacy',videoUrl:'https://example.test/legacy',size:94,resolution:'1080p'};
    const noOriginal = {id:'specific',videoUrl:'https://example.test/base',size:94,downloadOptions:[best,unknown]};
    const withOriginal = {id:'full',videoUrl:'https://example.test/base',size:94,downloadOptions:[original,best,unknown]};
    sandbox.fixtures = [legacy,noOriginal,withOriginal];
    evaluate('browseState.records = fixtures');
    await sandbox.downloadBrowseRecord('specific');
    assert.equal(requests[0][0].videoUrl,best.videoUrl);
    assert.equal(requests[0][0].size,11);
    assert.equal(requests[0][0].resolution,'720x1280');
    await sandbox.downloadBrowseRecord('full','unknown');
    assert.equal(requests[1][0].size,0);
    assert.equal(requests[1][0].resolution,'');
    await sandbox.downloadBrowseRecord('full','original');
    assert.equal(requests[2][0].size,94);
    await sandbox.downloadBrowseRecord('full','fabricated');
    assert.equal(requests.length,3);
    assert.equal(messages.at(-1).type,'error');
    evaluate("browseState.selectedIds = new Set(['legacy','specific','full'])");
    await sandbox.downloadSelectedBrowse();
    assert.deepEqual(requests[3].map(v=>[v.videoUrl,v.size]), [[legacy.videoUrl,94],[best.videoUrl,11],[original.videoUrl,94]]);
    assert.doesNotMatch(sandbox.renderBrowseQualitySelector(legacy),/<select/);
    assert.match(sandbox.renderBrowseQualitySelector(legacy),/重新打开视频/);
    assert.match(sandbox.renderBrowseQualitySelector(noOriginal),/最高可用画质/);
    assert.doesNotMatch(sandbox.renderBrowseQualitySelector(noOriginal),/原始视频<\/option>/);
});

test('queue-to-batch keeps chosen URL and unknown size instead of substituting original metadata', async () => {
    const {sandbox,evaluate} = loadConsoleBrowse();
    const batchRequests=[];
    sandbox.ApiClient.startBatchDownload = async videos => {
        batchRequests.push(JSON.parse(JSON.stringify(videos)));
        return {success:true};
    };
    vm.runInContext(fs.readFileSync(path.join(__dirname,'pages-download.js'),'utf8'),sandbox);
    evaluate('renderQueueList=()=>{}; updateQueueStats=()=>{}; pollBatchProgress=()=>{};');
    sandbox.queueFixture={id:'q',videoId:'new',videoUrl:'https://example.test/video?sign=a%2Fb&X-snsvideoflag=low',decryptKey:'synthetic',totalSize:0,resolution:'',title:'clip',author:'author',status:'pending'};
    evaluate('queueState.items = [queueFixture]');
    await sandbox.startQueueItemDownload('q');
    assert.equal(batchRequests.length,1);
    assert.equal(batchRequests[0][0].url,sandbox.queueFixture.videoUrl);
    assert.equal(batchRequests[0][0].size,0);
    assert.equal(batchRequests[0][0].resolution,'');
});
