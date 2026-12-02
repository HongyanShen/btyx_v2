const assert = require("node:assert/strict");
const test = require("node:test");

test("创作列表使用单项创作费，展示奖励、已领状态，并在返回刷新后保留搜索", async (t) => {
  const video = {
    id: "video",
    title: "冬日 BGM",
    requirements: "拍自己的冬日日常",
    platforms: ["dy"],
    media_type: "video/mp4",
    creation_fen: "2000",
    publish_fen: "750",
    tiers: [{ likes: 100, reward_fen: "150000" }, { likes: 200, reward_fen: "10000" }],
    starts_at: "2026-10-01T00:00:00Z",
    ends_at: "2026-10-24T16:00:00Z",
    reward_at: "2026-10-31T00:00:00Z",
  };
  const photo = {
    ...video, id: "photo", title: "穿搭", media_type: "image/jpeg",
    platforms: ["dy", "xhs"], creation_fen: "9007199254740993",
  };
  const catalog = {
    online: true, limit: 1, used: 1, tasks: [video, photo],
    mine: [{ id: "work", status: "draft", revision: 1, task: video }],
  };
  let page, url, title;
  const original = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, original));
  global.Page = (config) => {
    page = { ...config, setData(values) { Object.assign(this.data, values); } };
  };
  global.wx = {
    getStorageSync: () => "session",
    setNavigationBarTitle: (opts) => { title = opts.title; },
    navigateTo: (opts) => { url = opts.url; },
    request: (opts) => opts.success({ statusCode: 200, data: { code: 0, data: catalog } }),
  };
  require("../src/subpackages/task/creative/index");
  page.onLoad({});
  await page.onShow();
  assert.equal(title, "营销分发");
  const [first, second] = page.data.tasks;
  assert.equal(first.baseAmount, "20.00");
  assert.equal(first.maxReward, "1500.00");
  assert.equal(first.kind, "视频");
  assert.equal(first.deadline, "2026-10-25 00:00");
  assert.equal(first.workId, "work");
  assert.equal(second.baseAmount, "90071992547409.93");
  assert.equal(second.kind, "图文");
  page.select({ currentTarget: { dataset: { task: first.id, work: first.workId } } });
  assert.match(url, /\?work=work$/);
  page.select({ currentTarget: { dataset: { task: second.id } } });
  assert.match(url, /\?task=photo$/);
  page.search({ detail: { value: "小红书" } });
  assert.deepEqual(page.data.tasks.map((item) => item.id), ["photo"]);
  assert.equal(page.data.mine.length, 0);
  await page.onShow();
  assert.equal(page.data.tasks.length, 1);
  page.search({ detail: { value: "无匹配内容" } });
  assert.equal(page.data.tasks.length, 0);
  page.clearSearch();
  assert.equal(page.data.mine.length, 1);
  assert.equal(page.data.tasks.length, 2);
  catalog.online = false;
  catalog.tasks = [];
  await page.onShow();
  assert.equal(page.data.online, false);
  assert.equal(page.data.mine[0].id, "work");
  page.onLoad({ work: "work" });
  await page.onShow();
  assert.equal(page.data.task.endsAt, first.deadline);
  assert.equal(page.data.task.rewardAt, "2026-10-31 08:00");
});
