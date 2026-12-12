const test = require("node:test");
const assert = require("node:assert/strict");
const { workbenchCards, workTabs } = require("../src/services/work-view");

const now = Date.parse("2026-11-29T03:00:00Z");
const distribution = {
  id: "same", title: "冬装分发", source: "claim", status: "in_progress",
  platforms: ["dy"], date: "2026-11-29", expires_at: "2026-11-30T12:00:00Z",
  steps: [{ key: "content", done: true }, { key: "publish", done: true }],
};
const task = {
  id: "brief", title: "冬日氛围感", platforms: ["dy"], media_type: "video/mp4",
  ends_at: "2026-11-29T08:00:00Z", reward_at: "2026-12-01T08:00:00Z",
};
const work = { id: "same", task, status: "draft", business_date: "2026-11-28" };

test("两类已领任务按待办、实际截止时间排序，筛选和跳转按领取记录区分", () => {
  const cards = workbenchCards([distribution], [
    { ...work, id: "paid", status: "rewarded", earnings: [{ batch_id: "batch" }] },
    { ...work, id: "waiting", status: "pending" }, work,
  ], now);
  assert.deepEqual(cards.map(c => c.action), ["去交作品", "交发布链接", "看审核进度", "查看奖励"]);
  assert.equal(cards[0].url, "/subpackages/task/creative/index?work=same&focus=action");
  assert.equal(cards[1].url, "/subpackages/task/detail/index?id=same");
  assert.notEqual(cards[0].key, cards[1].key);
  assert.equal(workTabs(cards).find(t => t.label === "进行中").count, 2);
  assert.equal(workTabs(cards).find(t => t.label === "待审核").count, 1);
  const later = { ...work, task: { ...task, ends_at: "2026-12-05T08:00:00Z" } };
  assert.equal(workbenchCards([distribution], [later], now)[0].url, cards[1].url);
});

test("驳回与补材料优先，已提交、已过期和待结算的记录可查看", () => {
  const payout = { ...work, id: "payout", status: "rewarded", earnings: [{ amount_fen: "50" }] };
  const expired = { ...work, id: "old", task: { ...task, ends_at: "2026-11-27T03:00:00Z" } };
  const linked = { ...work, id: "linked", status: "linked", links: [{ platform: "dy", reason: "历史退回记录" }],
    task: { ...task, reward_at: "2026-11-26T03:00:00Z", reward_until: "2026-11-30T01:00:00Z" } };
  const rejected = { ...work, id: "correct", status: "rejected", reason: "请补上话题" };
  const playback = { ...distribution, status: "pending_settlement", playback_deadline: "2026-12-02T03:00:00Z",
    submissions: [{ platform: "dy", url: "link", status: "approved" }] };
  const cards = workbenchCards([playback], [payout, expired, linked, rejected], now);
  assert.deepEqual(cards.filter(c => c.actionable).map(c => c.action), ["去修改"]);
  assert.equal(cards[0].footer, "请补上话题");
  assert.equal(cards.find(c => c.id === "linked").statusLabel, "点赞待核实");
  assert.equal(cards.find(c => c.key === "distribution-same").url, "/subpackages/task/detail/index?id=same");
  assert.equal(cards.find(c => c.id === "old").statusLabel, "投稿已截止");
  assert.equal(cards.find(c => c.id === "payout").statusLabel, "奖励待结算");
});

test("双平台分发分别识别缺少的链接和已通过平台的待交截图", () => {
  const mixed = {
    ...distribution, platforms: ["dy", "xhs"], status: "pending_review",
    submissions: [{ platform: "dy", status: "pending", url: "submitted" }],
  };
  const [partial] = workbenchCards([mixed], [], now);
  assert.equal(partial.actionable, true);
  assert.equal(partial.action, "交发布链接");
  mixed.steps = [...mixed.steps, { key: "links", done: true }];
  mixed.submissions.push({ platform: "xhs", status: "approved", url: "approved" });
  const [evidence] = workbenchCards([mixed], [], now);
  assert.equal(evidence.actionable, false);
  assert.equal(evidence.action, "等待审核");
  assert.equal(evidence.url, "/subpackages/task/detail/index?id=same");
  mixed.submissions[1].screenshot = "saved";
  assert.equal(workbenchCards([mixed], [], now)[0].actionable, false);
});

test("工作台从个人已领记录取数，支持下架、返回刷新和单类加载失败后重试", async t => {
  const previous = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, previous));
  let page, offline = false;
  let mine = { ...work, task: { ...task, ends_at: "2099-11-29T08:00:00Z" } };
  const opened = [];
  global.Page = definition => {
    page = { ...definition, data: structuredClone(definition.data), setData(patch) { Object.assign(this.data, patch); } };
  };
  global.wx = {
    getStorageSync: () => "test-session",
    navigateTo(options) { opened.push(options.url); options.complete(); },
    request(options) {
      const path = new URL(options.url).pathname;
      let data = { status: "approved" };
      if (path.endsWith("/assignments")) data = [distribution];
      if (path.endsWith("/creative/catalog")) {
        if (offline) return options.fail({});
        data = { online: false, tasks: [], mine: [mine] };
      }
      options.success({ statusCode: 200, data: { code: 0, data } });
    },
  };
  require("../src/pages/work/index");
  await page.load();
  assert.equal(page.data.tasks.length, 2);
  for (const card of page.data.tasks) page.open({ currentTarget: { dataset: { url: card.url } } });
  assert.ok(opened.includes("/subpackages/task/creative/index?work=same&focus=action"));
  assert.ok(opened.includes("/subpackages/task/detail/index?id=same"));
  mine = { ...mine, status: "pending" };
  await page.load();
  page.select({ currentTarget: { dataset: { value: "pending_review" } } });
  assert.deepEqual(page.data.tasks.map(c => c.action), ["看审核进度"]);
  offline = true;
  await page.load();
  page.select({ currentTarget: { dataset: { value: "" } } });
  assert.match(page.data.error, /创作任务/);
  assert.equal(page.data.tasks.length, 1);
  offline = false;
  await page.load();
  assert.equal(page.data.error, "");
  assert.equal(page.data.tasks.length, 2);
});

test("本人已取消的创作任务仍可预览，不进入继续执行", () => {
  const { homeTasks } = require("../src/pages/home/tasks");
  const brief = {...task, creation_fen: "500"};
  const result = homeTasks([], {online: true, tasks: [brief], mine: [{...work, task: brief, status: "cancelled"}]});
  assert.deepEqual(result.available.map(card=>card.id),[brief.id]);
  assert.equal(result.available[0].noAccount,true);
  assert.deepEqual(result.groups,[]);
  assert.deepEqual(result.recent,[]);
});

test("创作链接按逐平台审核结果归入待审核或已驳回", () => {
  const cards = workbenchCards([], [
    { ...work, id: "pending", status: "links_review", links: [{platform: "dy", review_status: "approved"}, {platform: "xhs", review_status: "pending"}] },
    { ...work, id: "mixed", status: "links_review", links: [{platform: "dy", review_status: "pending"}, {platform: "xhs", review_status: "rejected", review_reason: "链接有误"}] },
    { ...work, id: "rejected", status: "links_rejected" },
  ], now);
  assert.equal(workTabs(cards).find(tab => tab.label === "待审核").count, 1);
  assert.equal(workTabs(cards).find(tab => tab.label === "已驳回").count, 2);
  assert.match(cards.find(card => card.id === "mixed").footer, /小红书.*链接有误/);
});
