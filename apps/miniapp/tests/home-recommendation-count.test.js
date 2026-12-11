const assert = require("node:assert/strict");
const test = require("node:test");

test("三组分发与三个创作在实名、审核通过前后保持同序，满额也展示", async t => {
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
      "/tasks/today": { groups, home_groups: groups, has_content: approved, recommended_group_id: approved ? "d1" : "", recommended_price_fen: "100" },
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
  assert.equal(page.data.recommendations.find(card => card.id === "c2").reason, "今日已无领取名额");
  assert.equal(page.data.recommendations.find(card => card.id === "d2").reason, "今日已无领取名额");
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
