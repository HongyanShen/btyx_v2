const assert = require("node:assert/strict");
const test = require("node:test");

test("未通过报名也能查看脱敏任务列表和单价，详情引导报名而不能领取", async (t) => {
  const original = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, original));
  const user = { status: "none", verified: true };
  const group = { id: "public-id", title: "分发任务", redacted: true, price_fen: "850", platforms: [] };
  let definition;
  global.Page = page => { definition = page; };
  global.wx = { getStorageSync: () => "session" };
  const modulePath = require.resolve("../src/subpackages/task/today/index");
  delete require.cache[modulePath];
  require(modulePath);
  delete require.cache[modulePath];
  const page = { ...definition, data: { ...definition.data }, setData(data) { Object.assign(this.data, data); } };
  for (const status of ["none", "pending", "rejected"]) {
    user.status = status;
    for (const id of ["", group.id]) {
      page.groupID = id;
      page.initialOverview = { user, groups: [group], priceFen: "850" };
      await page.load();
      assert.equal(page.data.error, "");
      assert.equal(page.data.listMode, !id);
      assert.equal(page.data.hasGroups, true);
      assert.equal(page.data.groups[0].price, "8.50");
      if (id) assert.equal(page.data.action, "enrollment");
    }
  }
});

test("任务列表触底只发一次请求，失败可重试，最后一页停止", async () => {
  let page;
  let respond;
  let calls = 0;
  global.Page = definition => {
    page = { ...definition, data: { ...definition.data }, setData(data) { Object.assign(this.data, data); } };
  };
  global.wx = {
    getStorageSync: () => "session",
    request(options) { calls++; respond = options; },
  };
  require("../src/subpackages/task/today/index");
  Object.assign(page.data, { listMode: true, loading: false, groups: [{id: "first"}], nextCursor: "page2" });
  const pending = page.onReachBottom();
  await page.onReachBottom();
  assert.equal(calls, 1);
  respond.fail();
  await pending;
  assert.equal(page.data.groups.length, 1);
  assert.ok(page.data.moreError);
  const retry = page.loadMore();
  respond.success({statusCode: 200, data: {code: 0, data: {groups: [{id: "second", title: "任务二", remaining: 1, platforms: ["dy"]}]}}});
  await retry;
  assert.deepEqual(page.data.groups.map(g => g.id), ["first", "second"]);
  await page.onReachBottom();
  assert.equal(calls, 2);

  const previews = [];
  global.wx.previewImage = options => previews.push(options);
  page.data.groups[1].thumbnails = [{url: "cover.jpg"}, {url: "expired.jpg", failed: true}];
  page.previewGroupMedia({currentTarget:{dataset:{group:1,media:0}}});
  assert.deepEqual(previews, [{current:"cover.jpg",urls:["cover.jpg"]}]);

  page.data.groups[1].thumbnails.push({file_id: "clip", video: true, url: "poster.jpg", failed: true});
  const tap = {currentTarget: {dataset: {group: 1, media: 2}}};
  const opening = page.previewGroupMedia(tap);
  assert.deepEqual(respond.data, {group_id: "second", preview_file_id: "clip"});
  respond.success({statusCode: 200, data: {code: 0, data: {groups: [{id: "second", thumbnails: [
    {file_id: "other", playback_url: "wrong.mp4"},
    {file_id: "clip", preview_state: "ready", playback_url: "clip.mp4"},
  ]}]}}});
  await opening;
  assert.equal(page.data.playingVideo, "clip.mp4");
  page.closeVideo();
  assert.equal(page.data.playingVideo, "");

  let message;
  global.wx.showToast = ({title}) => { message = title; };
  const pendingVideo = page.previewGroupMedia(tap);
  respond.success({statusCode: 200, data: {code: 0, data: {groups: [{id: "second", thumbnails: [
    {file_id: "clip", preview_state: "running"},
  ]}]}}});
  await pendingVideo;
  assert.match(message, /转码/);
  assert.equal(page.data.playingVideo, "");
});

test("预览卡点击领取先提示报名，取消留在当前页，确认后进入报名页", (t) => {
  const { promptTaskEnrollment, openTaskCard } = require("../src/services/task-preview");
  const previous = global.wx;
  t.after(() => { global.wx = previous; });
  const visits = [];
  let modal;
  global.wx = {
    showModal(options) { modal = options; },
    navigateTo({ url }) { visits.push(url); },
  };
  promptTaskEnrollment();
  assert.match(modal.content, /报名.*通过审核/);
  modal.success({ confirm: false });
  assert.deepEqual(visits, []);
  promptTaskEnrollment();
  modal.success({ confirm: true });
  assert.deepEqual(visits, ["/subpackages/member/enrollment/index"]);
  openTaskCard({ currentTarget: { dataset: { url: "/subpackages/task/today/index?group=first" } } });
  assert.equal(visits[1], "/subpackages/task/today/index?group=first");
});
