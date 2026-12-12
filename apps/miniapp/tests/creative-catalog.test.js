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
    online: true, limit: 1, used: 1, account_options: null, tasks: [video, photo],
    mine: [{ id: "work", status: "draft", revision: 1, task: video }],
  };
  let page, redirected;
  const original = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, original));
  global.Page = (config) => {
    page = { ...config, setData(values) { Object.assign(this.data, values); } };
  };
  global.wx = {
    getStorageSync: () => "session",
    setNavigationBarTitle() {},
    redirectTo: ({ url }) => { redirected = url; },
    request: (opts) => {
      const responses = {
        "/me": { status: "approved", consented: true },
        "/assignments": [],
        "/tasks/today": { creative_online: true, price_fen: "750" },
        "/creative/catalog": catalog,
      };
      const path = new URL(opts.url).pathname.slice("/api/v1".length);
      opts.success({ statusCode: 200, data: { code: 0, data: responses[path] } });
    },
  };
  require("../src/subpackages/task/market/index");
  page.onLoad({ tab: "creative" });
  await page.onShow();
  assert.equal(require("../src/subpackages/task/market/index.json").navigationBarTitleText, "营销分发");
  assert.equal(page.data.creativeTab, true);
  const [first, second] = page.data.tasks;
  assert.equal(first.baseAmount, "20.00");
  assert.equal(first.maxReward, "1500.00");
  assert.equal(first.kind, "视频");
  assert.equal(first.deadline, "2026-10-25 00:00");
  assert.equal(first.workId, "work");
  assert.equal(second.baseAmount, "90071992547409.93");
  assert.equal(second.kind, "图文");
  assert.match(first.url, /\?work=work$/);
  assert.match(second.url, /\?task=photo$/);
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
  assert.equal(page.data.mine[0].workId, "work");
  require("../src/subpackages/task/creative/index");
  page.onLoad({});
  assert.equal(redirected, "/subpackages/task/market/index?tab=creative");
  page.onLoad({ work: "work" });
  await page.onShow();
  assert.equal(page.data.task.endsAt, first.deadline);
  assert.equal(page.data.task.rewardAt, "2026-10-31 08:00");
});

test("创作列表识别链接审核中和待重交，包括只有状态的卡片", () => {
  const {creativeWorkStatus} = require("../src/services/creative-catalog");
  const work = {task:{}, status:"links_review"};
  assert.equal(creativeWorkStatus(work).label,"发布链接审核中");
  assert.equal(creativeWorkStatus({...work,status:"links_rejected"}).label,"发布链接待重交");
  assert.equal(creativeWorkStatus({...work,links:[{review_status:"rejected"},{review_status:"pending"}]}).button,"修改链接");
});
