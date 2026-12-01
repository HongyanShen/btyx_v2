const assert = require("node:assert/strict");
const test = require("node:test");
for (const [version, host, tokenKey] of [
  ["develop", "dev-btyx-mini-api.baituber.cn", "btyx-dev-session"],
  ["trial", "btyx-mini-api.baituber.cn", "btyx-session"],
  ["release", "btyx-mini-api.baituber.cn", "btyx-session"],
]) {
  test(`${version} 版本使用对应 API 与会话，关闭演示登录`, (t) => {
    global.wx = { getAccountInfoSync: () => ({ miniProgram: { envVersion: version } }) };
    const modules = ["../src/services/config", "../src/services/http", "../src/services/session"];
    t.after(() => {
      delete global.wx;
      for (const name of modules) delete require.cache[require.resolve(name)];
    });
    const config = require("../src/services/config");
    assert.equal(config.apiBase, `https://${host}/api/v1`);
    assert.equal(require("../src/services/session").tokenKey, tokenKey);
    assert.equal(config.allowLocalDemo, false);
  });
}
