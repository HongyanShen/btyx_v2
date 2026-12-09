const test = require("node:test");
const assert = require("node:assert/strict");
const {
  accountGroups,
  openAccounts,
  selectAccount,
} = require("../src/subpackages/task/account-picker");
test("账号选择展示所有平台与审核状态，只提交符合任务要求的账号", () => {
  const page = {
    data: {
      accountGroups: accountGroups(
        ["dy"],
        [
          { id: "ready", platform: "dy", remaining: 1 },
          {
            id: "pending",
            platform: "dy",
            remaining: 0,
            disabled_reason: "账号审核中",
          },
          { id: "used", platform: "dy", remaining: 0 },
          { id: "other", platform: "xhs", remaining: 3 },
        ],
      ),
    },
    setData(patch) {
      Object.assign(this.data, patch);
    },
  };
  openAccounts.call(page);
  assert.equal(page.data.accountsReady, true);
  assert.deepEqual(page.data.selected, { dy: "ready" });
  assert.deepEqual(
    page.data.accountGroups.flatMap((g) => g.options.map((x) => x.reason)),
    ["", "账号审核中", "今日名额已用完", "本任务不需要该平台"],
  );
  for (const [platform, id] of [
    ["dy", "pending"],
    ["xhs", "other"],
  ]) {
    selectAccount.call(page, { currentTarget: { dataset: { platform, id } } });
    assert.deepEqual(page.data.selected, { dy: "ready" });
  }
});
