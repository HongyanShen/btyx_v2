const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const root = path.resolve(__dirname, "../src");
const manifest = require("../src/app.json");

test("每个已注册页面都有全局水印，任务图片查看器打开时隐藏", () => {
  assert.equal(
    manifest.usingComponents?.["page-watermark"],
    "/components/page-watermark/index",
  );
  const routes = [
    ...manifest.pages,
    ...manifest.subpackages.flatMap((pack) =>
      pack.pages.map((page) => pack.root + "/" + page),
    ),
  ];
  for (const route of routes) {
    const template = fs.readFileSync(path.join(root, route + ".wxml"), "utf8");
    assert.equal((template.match(/<page-watermark\b/g) || []).length, 1, route);
    if (route === "subpackages/task/detail/index")
      assert.match(template, /<page-watermark wx:if="{{!galleryOpen}}"/);
  }
});

test("水印只展示已登录成员编号末八位，退出后立即清除", () => {
  const { memberKey, tokenKey } = require("../src/services/config");
  const session = require("../src/services/session");
  const cache = new Map([
    [tokenKey, "fixture"],
    [memberKey, "example-12345678"],
  ]);
  const previous = global.wx;
  global.wx = {
    getStorageSync: (k) => cache.get(k),
    removeStorageSync: (k) => cache.delete(k),
  };
  let component;
  const previousComponent = global.Component;
  global.Component = (value) => {
    component = value;
  };
  let instance;
  try {
    require("../src/components/page-watermark/index");
    instance = {
      data: { ...component.data },
      setData(update) {
        Object.assign(this.data, update);
      },
      ...component.methods,
    };
    component.lifetimes.attached.call(instance);
    assert.equal(instance.data.suffix, "12345678");
    session.clearSession("fixture");
    assert.equal(instance.data.suffix, "");
  } finally {
    if (instance) component.lifetimes.detached.call(instance);
    global.wx = previous;
    global.Component = previousComponent;
  }
});
