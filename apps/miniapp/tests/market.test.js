const assert = require("node:assert/strict");
const test = require("node:test");
const { marketingBusinessDate } = require("../src/services/marketing-tasks");

test("营销分发列表按当前进度继续任务，仍有名额和内容时才引导再领", async (t) => {
  const original = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, original));
  const today = {
    id: "assigned", date: marketingBusinessDate(), status: "in_progress",
    price_fen: "10", platforms: ["dy"], submissions: [], steps: [],
  };
  const availability = { daily_limit: 1, used: 1, price_fen: "750", has_content: true, creative_online: true };
  const responses = {
    "/me": { status: "approved", consented: true },
    "/tasks/today": availability,
    "/assignments": [today],
    "/creative/catalog": { online: true, limit: 1, used: 0, tasks: [], mine: [] },
  };
  let page, destination;
  global.Page = (definition) => {
    page = { ...definition, setData(update) { Object.assign(this.data, update); } };
  };
  global.wx = {
    getStorageSync: () => "session",
    navigateTo: ({ url }) => { destination = url; },
    request(options) {
      assert.equal(options.method, "GET");
      const path = new URL(options.url).pathname.slice("/api/v1".length);
      options.success({ statusCode: 200, data: { code: 0, data: responses[path] } });
    },
  };
  require("../src/subpackages/task/market/index");
  await page.onShow();
  assert.equal(page.data.card.message, "已领取 · 第 1/4 步 拿内容和要求");
  assert.equal(page.data.card.button, "继续做");
  assert.equal(page.data.price, "0.10");
  await page.switchTab({ currentTarget: { dataset: { tab: "creative" } } });
  assert.equal(page.data.creativeTab, true);
  assert.equal(destination, undefined);
  await page.onShow();
  assert.equal(page.data.creativeTab, true);
  page.switchTab({ currentTarget: { dataset: { tab: "distribution" } } });
  assert.equal(page.data.creativeTab, false);
  assert.equal(destination, undefined);
  page.followCard();
  assert.equal(destination, "/subpackages/task/detail/index?id=assigned");
  page.openOffer();
  assert.equal(destination, "/subpackages/task/today/index");

  availability.daily_limit = 2;
  await page.onShow();
  assert.equal(page.data.card.message, "今天已领 1 / 2 条");
  assert.equal(page.data.card.button, "再领一条");
  assert.equal(page.data.price, "7.50");
  page.followCard();
  assert.equal(destination, "/subpackages/task/today/index");

  availability.has_content = false;
  today.status = "pending_settlement";
  today.submissions = [{ platform: "dy", status: "approved", url: "link" }];
  await page.onShow();
  assert.equal(page.data.card.button, "查看");
  page.followCard();
  assert.equal(destination, "/subpackages/task/detail/index?id=assigned");

  page.search({ detail: { value: "不存在的关键词" } });
  assert.equal(page.data.matches, false);
  await page.onShow();
  assert.equal(page.data.matches, false);
  page.clearSearch();
  assert.equal(page.data.matches, true);
  responses["/assignments"] = [];
  availability.used = 0;
  await page.onShow();
  assert.equal(page.data.card.button, "查看详情");
  await page.switchTab({ currentTarget: { dataset: { tab: "creative" } } });
  availability.creative_online = false;
  await page.onShow();
  responses["/me"] = { status: "pending", verified: true };
  availability.home_groups = [{ id: "masked", title: "夏***日", excerpt: "大***好", redacted: true, price_fen: "880", platforms: ["xhs"], remaining: 1 }];
  await page.onShow();
  assert.equal(page.data.previewGroups.length, 1);
  assert.deepEqual(page.data.previewGroups, [{
    distribution:true, feedKey:"distribution-masked", listedAt:undefined, unlocked:false, matched:false, reason:"需报名审核通过", reasonLabel:"需通过报名",
    id: "masked", title: "夏***日", price: "8.80", platformNames: "小红书", remaining: 1, deadline: "", kind: "", url: "/subpackages/task/today/index?task=masked",
  }]);
  assert.equal(page.data.hasPreviews, true);
  assert.equal(page.data.gate.button, "查看进度");
  responses["/me"] = { status: "none" };
  await page.onShow();
  assert.equal(page.data.gate, null, "未报名的分发列表不应再显示招募卡片");
  assert.equal(page.data.previewMode, true);
  assert.equal(page.data.hasPreviews, true);
  availability.home_groups = [];
  await page.onShow();
  assert.equal(page.data.previewMode, true);
  assert.equal(page.data.hasPreviews, false);
  assert.equal(page.data.gate, null);
  assert.equal(page.data.creativeOnline, false);
  assert.equal(page.data.creativeTab, false);

  availability.creative_online = true;
  responses["/creative/catalog"].tasks = [{ id: "creative", title: "创作任务", redacted: true, platforms: [], creation_fen: "2000" }];
  await page.onShow();
  await page.switchTab({ currentTarget: { dataset: { tab: "creative" } } });
  assert.equal(page.data.tasks[0].baseAmount, "20.00");
  assert.equal(page.data.showCreativeEmpty, false);
  page.search({ detail: { value: "无匹配" } });
  assert.equal(page.data.showCreativeEmpty, true);
});
