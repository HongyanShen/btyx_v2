const assert = require("node:assert/strict");
const test = require("node:test");
const config = require("../src/services/config");

test("小程序使用正式 API 并关闭本地演示登录", () => {
  assert.equal(config.apiBase, "https://btyx-mini-api.baituber.cn/api/v1");
  assert.equal(config.allowLocalDemo, false);
});
