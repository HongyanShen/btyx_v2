const assert = require("node:assert/strict");
const test = require("node:test");

test("创作交链接显示提交状态，失败保留输入，重试成功后提示并刷新结果", async (t) => {
  const original = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, original));
  let page;
  const requests = [], toasts = [];
  global.Page = (config) => {
    page = { ...config, setData(patch) { Object.assign(this.data, patch); } };
  };
  global.wx = {
    getStorageSync: () => "session",
    request: (options) => requests.push(options),
    showToast: ({ title }) => toasts.push(title),
  };
  require("../src/subpackages/task/creative/index");
  let reloads = 0;
  page.load = async () => { reloads++; };
  page.data.work = { id: "work", status: "approved" };
  page.data.task = { platforms: ["dy"] };
  page.data.platformRows = [{id:"dy", editable:true}];
  await page.submitLinks();
  assert.match(page.data.actionError, /抖音/);
  assert.equal(requests.length, 0);

  const url = "https://www.douyin.com/video/123";
  page.data.urls = { dy: url };
  const first = page.submitLinks();
  assert.equal(page.data.busy, "links");
  assert.equal(page.data.actionError, "");
  await page.submitLinks();
  assert.equal(requests.length, 1);
  requests[0].fail();
  await first;
  assert.match(page.data.actionError, /网络/);
  assert.equal(page.data.urls.dy, url);
  assert.ok(!page.data.busy);
  assert.deepEqual(toasts, []);
  assert.equal(reloads, 0);

  const retry = page.submitLinks();
  assert.deepEqual(requests[1].data.links, [{ platform: "dy", url }]);
  requests[1].success({ statusCode: 200, data: { code: 0 } });
  await retry;
  assert.deepEqual(toasts, ["链接已提交"]);
  assert.equal(reloads, 1);
  page.data.platformRows = [{id:"xhs", editable:false}, {id:"dy", editable:true, link:{revision:1}}];
  page.data.urls = {dy:url};
  const resubmission = page.submitLinks();
  assert.deepEqual(requests[2].data.links, [{platform:"dy",url, revision:1}]);
  requests[2].success({statusCode:200,data:{code:0}});
  await resubmission;
  assert.ok(!page.data.busy);
});
