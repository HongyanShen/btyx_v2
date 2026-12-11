const test = require("node:test");
const assert = require("node:assert/strict");
const { homeTasks } = require("../src/pages/home/tasks");

test("已结算的分发任务可从主页回看，不进入待办", () => {
  const { groups, recent } = homeTasks([{ id: "one", title: "已完成的发布", status: "settled" }]);
  assert.equal(groups.length, 0);
  assert.equal(recent[0].title, "已完成的发布");
  assert.match(recent[0].url, /detail.*id=one/);
});

test("最近参与按参与日期展示三条，保留进行中和已结算记录", () => {
  const assignments = [
    { id: "a", date: "2026-12-08", status: "settled" },
    { id: "b", date: "2026-12-11", status: "in_progress" },
    { id: "c", date: "2026-12-09", status: "settled" },
    { id: "d", date: "2026-12-10", status: "settled" },
  ];
  assert.deepEqual(homeTasks(assignments).recent.map(row => row.id), ["b", "d", "c"]);
});
