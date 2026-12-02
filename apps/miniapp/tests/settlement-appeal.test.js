const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");

test("分发与创作结算异常都在任务详情原位打开申诉弹框", () => {
  for (const file of ["detail/index.wxml", "creative/work.wxml"]) {
    const template = fs.readFileSync(path.join(__dirname, "../src/subpackages/task", file), "utf8");
    assert.ok(template.includes("<settlement-appeal "), file);
    assert.ok(!template.includes("我要申诉 / 查看答复"), file);
  }
});

test("异常平台单独申诉，失败保留草稿，提交成功收起弹框并显示处理状态", async (t) => {
  const previous = { wx: global.wx, Component: global.Component };
  t.after(() => Object.assign(global, previous));
  let definition, posted = false, fail = true;
  global.Component = (options) => { definition = options; };
  global.wx = {
    getStorageSync: () => "session",
    request(options) {
      if (options.method === "POST") {
        assert.equal(new URL(options.url).pathname, "/api/v1/creative/works/w/appeals");
        assert.deepEqual(options.data, { revision: 2, link_id: "xhs-link", explanation: "版权下架", files: ["file"] });
        if (fail) return options.success({ statusCode: 409, data: { code: 1, msg: "请重试" } });
        posted = true;
      }
      const history = [{ id: "other", submission_id: "other-link", revision: 2, status: "pending", settlement_exception: true }];
      if (posted) history.unshift({ id: "mine", submission_id: "xhs-link", revision: 2, status: "pending", settlement_exception: true });
      options.success({ statusCode: 200, data: { code: 0, data: options.method === "POST" ? null : history } });
    },
    showToast() {},
  };
  require("../src/subpackages/task/components/settlement-appeal/index");
  const component = {
    ...definition.methods,
    data: { ...definition.data, submissionId: "xhs-link", workId: "w", revision: 2, unavailable: true, days: 5 },
    setData(fields) { Object.assign(this.data, fields); },
  };
  await component.load();
  component.open();
  assert.equal(component.data.opened, true);
  await component.submit();
  assert.equal(component.data.error, "请写申诉理由");
  component.edit({ detail: { value: "版权下架" } });
  await component.submit();
  assert.equal(component.data.error, "请上传平台的违规 / 下架通知截图");
  component.setData({ files: [{ id: "file", src: "local" }] });
  await component.submit();
  assert.equal(component.data.opened, true);
  assert.equal(component.data.files.length, 1);
  fail = false;
  await component.submit();
  assert.equal(component.data.opened, false);
  assert.equal(component.data.current.status, "pending");
  component.open();
  assert.equal(component.data.opened, false);
});
