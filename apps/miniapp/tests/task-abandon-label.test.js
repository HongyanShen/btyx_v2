const assert = require("node:assert/strict");
const test = require("node:test");
const { taskProgress } = require("../src/services/task-progress");
const { marketingTaskStatus } = require("../src/services/marketing-task-status");
test("用户主动放弃与工作人员撤回分别显示", () => {
  const record={status:"revoked",steps:[],submissions:[]};
  assert.match(taskProgress(record).hint,/工作人员已撤回/);
  record.member_cancelled=true;
  assert.equal(taskProgress(record).hint,"任务已放弃");
  assert.equal(marketingTaskStatus(record).message,"任务已放弃");
});
