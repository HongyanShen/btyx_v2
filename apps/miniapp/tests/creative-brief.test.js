const assert = require("node:assert/strict");
const test = require("node:test");
const { taskView, taskBrief, rewardRows } = require("../src/subpackages/task/creative/presentation");

const task = {
  id: "winter", platforms: ["dy", "xhs"], media_type: "video/mp4",
  creation_fen: "2000", publish_fen: "750", combined_likes: false,
  starts_at: "2026-11-29T00:00:00Z", ends_at: "2027-01-01T11:30:00Z",
  reward_at: "2027-01-08T01:00:00Z", topics: "#冬日 #BGM", ideas: "街景、穿搭",
  tiers: [{ likes: 100, reward_fen: "10000" }, { likes: 1000, reward_fen: "9000" }],
};

test("创作要求按任务快照展示总价、原话题、阶梯和北京时间", () => {
  const view = taskView(task);
  const brief = taskBrief(view);
  assert.equal(view.baseAmount, "20.00");
  assert.equal(view.maxReward, "100.00");
  assert.equal(view.hasRewardTiers, true);
  assert.equal(taskView({ ...task, tiers: [] }).hasRewardTiers, false);
  assert.equal(view.hasMaterials, false);
  assert.equal(taskView({ ...task, files: ["video"] }).hasMaterials, true);
  assert.deepEqual(brief.topics, ["#冬日", "#BGM"]);
  assert.deepEqual(brief.ideas, ["街景", "穿搭"]);
  assert.deepEqual(brief.ladder.map((row) => row.range), ["1K 起", "100 – 1K"]);
  assert.deepEqual(brief.ladder.map((row) => row.amount), ["90.00", "100.00"]);
  assert.equal(brief.endsAt, "2027-01-01 19:30");
  assert.equal(brief.rewardUntil, "");
  assert.equal(task.tiers[0].likes, 100);
});

test("最高档保留配置的上界，缺省建议、话题和素材仍可查看详情", () => {
  const view = taskView({
    ...task, topics: "", ideas: "", platforms: ["xhs"],
    tiers: [{ likes: 500, upper_likes: 1000, reward_fen: "15000" }],
  });
  const brief = taskBrief(view);
  assert.deepEqual(brief.topics, []);
  assert.deepEqual(brief.ideas, []);
  assert.equal(brief.ladder[0].range, "500 – 1K+");
  assert.equal(view.perPlatformReward, false);
  assert.equal(view.baseAmount, "20.00");
});

test("微信拒绝写剪贴板时展开可手动复制的完整话题，原生写入成功后才显示已复制", (t) => {
  const original = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, original));
  let page, clipboard;
  global.Page = (config) => {
    page = { ...config, setData(update) { Object.assign(this.data, update); } };
  };
  global.wx = { setClipboardData(options) { clipboard = options; }, showToast() {} };
  require("../src/subpackages/task/creative/index");
  page.data.brief = taskBrief(taskView(task));
  page.copyTopics();
  assert.equal(clipboard.data, "#冬日 #BGM");
  clipboard.fail({ errMsg: "api scope is not declared in the privacy agreement" });
  assert.equal(page.data.manualCopy, true);
  assert.equal(page.data.copiedTopics, "");
  page.copyTopics();
  clipboard.success();
  assert.equal(page.data.copiedTopics, "#冬日 #BGM");
  assert.equal(page.data.manualCopy, false);
});

test("兑奖结果按任务规则展示运营核实的点赞数，零赞平台显示未达档", () => {
  const links = [{ platform: "dy", likes: 1000 }, { platform: "xhs", likes: 0 }];
  const separate = rewardRows({ task, links });
  assert.deepEqual(separate.map(row => [row.likes, row.reward]), [[1000, "¥90.00"], [0, "未达奖励档"]]);
  const highest = rewardRows({ task: { ...task, reward_mode: "highest" }, links: [links[0], { platform: "xhs", likes: 100 }] });
  assert.deepEqual(highest.map(row => row.reward), ["¥100.00"]);
  const selected = rewardRows({ task: { ...task, reward_mode: "xhs" }, links });
  assert.deepEqual(selected.map(row => row.reward), ["未达奖励档"]);
  const combined = rewardRows({ task: { ...task, combined_likes: true }, links });
  assert.equal(combined.length, 1);
  assert.equal(combined[0].likes, 1000);
  assert.equal(combined[0].reward, "¥90.00");
});
