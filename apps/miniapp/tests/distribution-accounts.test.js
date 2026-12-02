const test = require("node:test");
const assert = require("node:assert/strict");
const { accountGroups } = require("../src/services/distribution-accounts");

test("账号页按平台展示空位和可用数，双平台任务的剩余名额不重复相加", () => {
  const summary = accountGroups({
    limit: 3,
    daily_limit: 2,
    accounts: [
      {
        id: "a",
        platform: "dy",
        handle: "抖音一",
        status: "approved",
        today_used: 1,
        remaining: 1,
      },
      {
        id: "b",
        platform: "xhs",
        handle: "小红书一",
        status: "approved",
        today_used: 0,
        remaining: 2,
      },
      {
        id: "c",
        platform: "dy",
        handle: "抖音二",
        status: "pending",
        remaining: 0,
      },
      {
        id: "d",
        platform: "dy",
        handle: "抖音三",
        status: "rejected",
        reason: "主页不符",
        remaining: 0,
      },
    ],
  });
  assert.equal(summary.remaining, 2);
  assert.deepEqual(
    summary.groups.map((g) => [g.count, g.approved, g.slots.length]),
    [
      [3, 1, 0],
      [1, 1, 2],
    ],
  );
  assert.equal(summary.groups[0].rows[2].reason, "主页不符");
  assert.equal(summary.dailyLimit, 2);
});
