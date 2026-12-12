const assert = require("node:assert/strict");
const test = require("node:test");

test("报名前保留公开预览，报名通过后也能看到库存已满的推荐及原因", async t => {
  const previous = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, previous));
  const member = { status: "none", identity_verified: false, consented: false };
  const platforms = ["dy", "xhs"];
  const responses = () => {
    const approved = member.status === "approved";
    const groups = ["d1", "d2", "d3"].map(id => ({ id, redacted: !approved, platforms, price_fen: "100", remaining: id === "d2" ? 0 : 1, listed_at: "2026-12-10T01:00:00Z" }));
    const tasks = ["c1", "c2", "c3"].map(id => ({ id, redacted: !approved, platforms, creation_fen: "100", claimed: 1, claim_limit: 1, listed_at: "2026-12-10T02:00:00Z" }));
    return {
      "/me": member,
      "/tasks/today": { groups, home_groups: groups, account_options: platforms.map(platform => ({ platform, remaining: 1 })), has_content: approved, recommended_group_id: approved ? "d1" : "", recommended_price_fen: "100" },
      "/assignments": [],
      "/creative/catalog": { online: true, tasks, mine: [], account_options: approved ? platforms.map(platform => ({ platform, remaining: 1 })) : [] },
    };
  };
  let page;
  global.Page = definition => {
    page = { ...definition, setData(fields) { Object.assign(this.data, fields); } };
  };
  global.wx = {
    getStorageSync: () => "session",
    request(options) {
      const key = new URL(options.url).pathname.slice("/api/v1".length);
      options.success({ statusCode: 200, data: { code: 0, data: responses()[key] } });
    },
  };
  require("../src/pages/home/index");
  async function counts() {
    await page.load();
    assert.equal(page.data.error, "");
    return page.data.recommendations.map(card => card.id);
  }
  assert.deepEqual(await counts(), ["c3","c2","c1","d3","d2","d1"]);
  member.identity_verified = true;
  assert.deepEqual(await counts(), ["c3","c2","c1","d3","d2","d1"]);
  member.status = "approved";
  member.consented = true;
  assert.deepEqual(await counts(), ["c3","c2","c1","d3","d2","d1"]);
  assert.match(page.data.recommendations.find(card => card.id === "d2").reason, /领取/);
  assert.match(page.data.recommendations.find(card => card.id === "c1").reason, /名额/);
  assert.equal(page.data.recommendations.find(card => card.id === "d2").reasonLabel, "已领完");
  assert.equal(page.data.recommendations.find(card => card.id === "c1").reasonLabel, "名额已满");
  assert.equal(page.data.recommendations.find(card => card.id === "d1").reasonLabel, "");
});

test("混排第二页接续首屏，匹配标签只加提示", () => {
  const { distributionCards, feedPage } = require("../src/pages/home/recommendations");
  const group = day => ({ id: "d" + day, listed_at: "2026-12-" + String(day).padStart(2, "0") + "T10:00:00Z", price_fen: "100", remaining: 1, platforms: ["dy"], matched: day === 1 });
  const cards = distributionCards(Array.from({length:12}, (_, i) => group(12-i)), [{platform:"dy",remaining:1}], "");
  const feed = { distribution: new Map(cards.slice(0,10).map(c => [c.id,c])), creative: [
    { id:"c", feedKey:"creative-c", listedAt:"2026-12-09T11:00:00Z" }
  ], cursor:"next", limit:10 };
  const first = feedPage(feed);
  assert.equal(first.recommendations.length,10);
  assert.equal(first.recommendations[3].id,"c");
  for (const card of cards.slice(10)) feed.distribution.set(card.id, card);
  feed.cursor="";
  feed.limit=20;
  const last = feedPage(feed);
  assert.deepEqual(last.recommendations.slice(0,10),first.recommendations);
  assert.equal(last.recommendations.length,13);
  assert.equal(last.recommendations.at(-1).matched,true);
  assert.equal(last.moreRecommendations,false);
});

test("两种推荐卡片都只在灰色按钮内显示短原因", () => {
  for (const name of ["distribution-preview", "creative-card"]) {
    const template = require("node:fs").readFileSync(require.resolve("../src/templates/" + name + ".wxml"), "utf8");
    assert.match(template, /<button[^>]+disabled[^>]*>\s*{{item.reasonLabel[^}]*}}\s*<\/button>/);
    assert.doesNotMatch(template, /<text[^>]*>\s*{{item.reason/);
  }
});

test("推荐按钮区分放弃、跨任务领取限制和账号审核原因", () => {
  const { feedPage } = require("../src/pages/home/recommendations");
  const cases = [
    ["该发布账号不能重领已放弃的素材", "放弃后不可重领"],
    ["该发布账号今天已领创作任务，不能再领分发任务", "今日已领创作"],
    ["该发布账号今天已领分发任务，不能再领创作任务", "今日已领分发"],
    ["账号审核未通过：主页链接未能打开", "账号审核未过"],
    ["缺少小红书发布账号", "缺小红书账号"],
    ["已取消两次任务，今日不可再领", "放弃次数达限"],
    ["今日已无领取名额", "今日名额已用完"],
  ];
  for (const [reason, label] of cases) {
    const feed = { distribution: new Map(), creative: [{reason}], limit: 10 };
    const [card] = feedPage(feed).recommendations;
    assert.equal(card.reasonLabel, label);
    assert.equal(card.reason, reason);
  }
});
