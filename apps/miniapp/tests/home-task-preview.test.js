const assert = require("node:assert/strict");
const test = require("node:test");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");

test("未报名未实名的账号在任务首页直接看到真实任务单价，并可打开脱敏详情", async (t) => {
  const previous = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, previous));
  let page, destination;
  const responses = {
    "/me": { status: "none", verified: false },
    "/tasks/today": {
      groups: [{ id: "first", title: "新***战", excerpt: "欢迎***参加", redacted: true, price_fen: "1280", platforms: ["dy", "xhs"], remaining: 2, media_type: "video/mp4", deadline: "2026-12-31" }],
      price_fen: "750", creative_online: true, next_group_cursor: "next",
    },
    "/assignments": [],
    "/creative/catalog": { online: true, mine: [], tasks: [{
      id: "creative", title: "创***频", media_type: "video/mp4", copy_text: "旧版***摘要", platforms: [], redacted: true,
      creation_fen: "2000", tiers: [{ likes: 100, reward_fen: "5000" }],
    }] },
  };
  global.Page = definition => { page = { ...definition, setData(fields) { Object.assign(this.data, fields); } }; };
  global.wx = {
    navigateTo: ({ url }) => { destination = url; },
    getStorageSync: () => "session",
    request(options) {
      const data = responses[new URL(options.url).pathname.slice("/api/v1".length)];
      options.success({ statusCode: 200, data: { code: 0, data } });
    },
  };
  require("../src/pages/home/index");
  await page.load();
  assert.equal(page.data.error, "");
  assert.deepEqual(page.data.previewGroups, [{ id: "first", title: "新***战", price: "12.80", platformNames: "抖音 + 小红书", remaining: 2, deadline: "2026-12-31", kind: "视频", url: "/subpackages/task/today/index?group=first" }]);
  assert.equal(page.data.morePreviews, true);
  page.selectStep({ currentTarget: { dataset: { step: 2 } } });
  assert.equal(destination, "/subpackages/task/today/index");
  assert.equal(page.data.available[0].kind, "视频");
  assert.equal(page.data.available[0].copyText, "");
  assert.equal(page.data.available[0].baseAmount, "20.00");
  assert.equal(page.data.available[0].maxReward, "50.00");
  assert.equal(page.data.showPreviewEmpty, false);
  responses["/tasks/today"].groups = [];
  responses["/tasks/today"].next_group_cursor = "";
  responses["/creative/catalog"].tasks = [];
  await page.load();
  assert.deepEqual(page.data.previewGroups, []);
  assert.equal(page.data.showPreviewEmpty, true);
});

test("首页推荐和任务市场的创作卡在报名通过前共用分发文案覆盖层", () => {
  const template = (path) => readFileSync(join(__dirname, "../src", path), "utf8");
  for (const page of ["pages/home/index.wxml", "subpackages/task/market/index.wxml"]) {
    assert.match(template(page), /is="creative-card"/);
  }
  const creative = template("templates/creative-card.wxml");
  const locked = creative.match(/<block wx:if="{{item\.redacted}}">([\s\S]*?)<\/block>/)?.[1];
  assert.ok(locked);
  assert.match(locked, /src="distribution-copy-lock\.wxml"/);
  assert.doesNotMatch(locked, /item\.copyText/);
  assert.match(template("templates/distribution-copy-lock.wxml"), /报名审核通过后解锁分发文案/);
});
