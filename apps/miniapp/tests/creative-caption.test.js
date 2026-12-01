const test = require("node:test");
const assert = require("node:assert/strict");
const { missingTopics } = require("../src/subpackages/task/creative/presentation");

test("创作提交标出全部缺项并区分相似话题和账号", () => {
  const topics = "后会有期 #新歌# @歌手";
  assert.deepEqual(missingTopics(topics, "#后会有期啦 #新歌# @歌手甲"), ["#后会有期", "@歌手"]);
  assert.deepEqual(missingTopics(topics, "#后会有期，#新歌# @歌手！"), []);
});
