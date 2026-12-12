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

test("水印展示当前微信昵称和手机号末四位，切换会话后清除", () => {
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
    session.setWatermarkProfile({ id: "example-12345678", nickname: "小兔", verified_phone: "138****1234" }, "fixture");
    assert.equal(instance.data.nickname, "小兔");
    assert.equal(instance.data.suffix, "1234");
    const independent = {
      id: "example-12345678",
      status: "none",
      identity_verified: true,
      name: "张三",
      nickname: "小兔",
      contact_phone: "139****4321",
      verified_phone: "138****1234",
    };
    session.setWatermarkProfile(independent, "fixture");
    assert.equal(instance.data.nickname, "张三");
    assert.equal(instance.data.suffix, "4321");
    session.setWatermarkProfile({ ...independent, contact_phone: "" }, "fixture");
    assert.equal(instance.data.suffix, "");
    session.setWatermarkProfile({ id: "example-12345678", status: "approved", name: "张三", enrollment_contact_phone: "13900005678", contact_phone: "13900004321", verified_phone: "13800001234", nickname: "小兔" }, "fixture");
    assert.equal(instance.data.nickname, "张三");
    assert.equal(instance.data.suffix, "5678");
    session.setWatermarkProfile({ id: "other", nickname: "其他账号", verified_phone: "9999" }, "stale");
    assert.equal(instance.data.nickname, "张三");
    session.clearSession("fixture");
    assert.equal(instance.data.suffix, "");
  } finally {
    if (instance) component.lifetimes.detached.call(instance);
    global.wx = previous;
    global.Component = previousComponent;
  }
});
