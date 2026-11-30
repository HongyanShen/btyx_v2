const assert = require("node:assert/strict");
const test = require("node:test");
const { homeTasks } = require("../src/pages/home/tasks");

const task = (id) => ({
  id, title: id, platforms: ["dy"], media_type: "video/mp4", creation_fen: "1000", publish_fen: "750",
  requirements: "拍视频", tiers: [], ends_at: "2026-12-08T12:00:00Z",
});
const active = { id: "claimed", task: task("winter"), status: "draft" };
const assignment = {
  id: "assigned", title: "今日营销分发", status: "in_progress", expires_at: "2026-12-07T12:00:00Z",
  platforms: ["dy"], submissions: [], steps: [],
};
const catalog = { online: true, limit: 2, used: 1, tasks: [task("new"), task("winter")], mine: [active] };

test("首页同时续做两类任务，已领作品去执行页，未领任务去要求页", () => {
  const { claimed, available, groups } = homeTasks([assignment], catalog);
  assert.deepEqual(groups.map((g) => g.kind), ["distribution", "creative"]);
  assert.equal(groups[0].rows[0].url, "/subpackages/task/detail/index?id=assigned");
  assert.equal(groups[1].rows[0].url, "/subpackages/task/creative/index?work=claimed&focus=action");
  assert.equal(groups[1].rows[0].button, "去交作品");
  assert.deepEqual(claimed.map((c) => c.id), ["winter"]);
  assert.deepEqual(available.map((c) => c.id), ["new"]);
  assert.equal(available[0].url, "/subpackages/task/creative/index?task=new");
});

test("下架的在做作品仍能续做，多条同类按待办与截止时间排序，已结算退出续做", () => {
  const closed = { ...active, id: "paid", task: task("paid"), status: "rewarded", earnings: [{ batch_id: "batch" }] };
  const waiting = { ...active, id: "pending", task: task("wait"), status: "pending" };
  const other = { ...assignment, id: "expired", status: "expired" };
  const { groups, claimed, available } = homeTasks([other], { ...catalog, online: false, mine: [closed, waiting, active] });
  assert.equal(groups.length, 1);
  assert.deepEqual(groups[0].rows.map((r) => r.id), ["claimed", "pending"]);
  assert.deepEqual(claimed.map((r) => r.workId), ["claimed", "pending", "paid"]);
  assert.deepEqual(available, []);
});

test("从任务页返回后立刻点第三步会等刷新，同时领取时保留两个入口，单条时直达", async (t) => {
  const prev = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, prev));
  let page, sendCatalog;
  const opened = [], scrolled = [];
  const { marketingBusinessDate } = require("../src/services/marketing-tasks");
  let assignments = [{ ...assignment, date: marketingBusinessDate(), price_fen: "750" }];
  global.Page = (definition) => {
    page = { ...definition, setData(fields) { Object.assign(this.data, fields); } };
  };
  global.wx = {
    getStorageSync: () => "session", navigateTo: ({ url }) => opened.push(url),
    nextTick: (fn) => fn(), pageScrollTo: ({ selector }) => scrolled.push(selector),
    request(options) {
      const path = new URL(options.url).pathname;
      const send = (data) => options.success({ statusCode: 200, data: { code: 0, data } });
      if (path.endsWith("/creative/catalog")) {
        sendCatalog = (data) => data instanceof Error ? options.fail() : send(data);
        return;
      }
      if (path.endsWith("/assignments")) return send(assignments);
      if (path.endsWith("/me")) return send({ status: "approved", consented: true });
      send({ daily_limit: 1, creative_online: true, price_fen: "750" });
    },
  };
  require("../src/pages/home/index");
  async function refresh(result, tapImmediately) {
    const loading = page.onShow();
    if (tapImmediately) page.followGuide();
    await new Promise((resolve) => setImmediate(resolve));
    sendCatalog(result);
    await loading;
  }
  await refresh({ ...catalog, mine: [] }, false);
  page.followGuide();
  assert.equal(opened.pop(), "/subpackages/task/detail/index?id=assigned");
  page.onHide();
  await refresh(catalog, true);
  assert.deepEqual(opened, []);
  assert.deepEqual(scrolled, ["#home-resume"]);
  assignments = [];
  page.onHide();
  await refresh(catalog, true);
  assert.deepEqual(opened, ["/subpackages/task/creative/index?work=claimed&focus=action"]);
  assert.equal(page.data.distributionGuide.action, "tasks");
  assignments = [{ ...assignment, date: marketingBusinessDate(), price_fen: "750" }];
  page.onHide();
  await refresh(new Error("offline"), true);
  assert.ok(page.data.creativeError);
  assert.equal(page.data.error, "");
  assert.equal(page.data.groups[0].kind, "distribution");
  assert.equal(opened.length, 1);
  assert.equal(scrolled.length, 2);
});
