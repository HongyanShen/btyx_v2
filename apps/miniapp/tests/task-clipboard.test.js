const assert = require("node:assert/strict");
const test = require("node:test");

test("任务详情复制先取得隐私授权，再原样写入，失败时提示长按原文", (t) => {
  const original = { Page: global.Page, wx: global.wx };
  t.after(() => Object.assign(global, original));
  let detail, authorization, clipboard;
  const notices = [];
  global.Page = (page) => { detail = page; };
  global.wx = {
    requirePrivacyAuthorize(options) { authorization = options; },
    setClipboardData(options) { clipboard = options; },
    showToast({ title }) { notices.push(title); },
  };
  require("../src/subpackages/task/detail/index");
  const value = "发布第一行\n  第二行 #话题 @账号";
  const tap = () => detail.copy({ currentTarget: { dataset: { value } } });

  tap();
  assert.equal(clipboard, undefined);
  authorization.fail({ errMsg: "privacy permission is not authorized" });
  assert.match(notices.pop(), /未同意隐私指引.*长按/);
  assert.equal(clipboard, undefined);

  tap();
  authorization.success();
  assert.equal(clipboard.data, value);
  assert.deepEqual(notices, []);
  clipboard.fail({ errMsg: "setClipboardData:fail" });
  assert.match(notices.pop(), /长按/);

  tap();
  authorization.success();
  clipboard.success();
  assert.deepEqual(notices, ["已复制"]);
});

test("复制失败的提示区分小程序声明、剪贴板写入错误和客户端能力", (t) => {
  const { copyText } = require("../src/services/clipboard");
  const oldWx = global.wx;
  t.after(() => { global.wx = oldWx; });
  let notice;
  global.wx = { showToast({ title }) { notice = title; } };
  copyText("标题");
  assert.match(notice, /当前微信不支持.*长按/);

  for (const error of [
    { errno: 112 },
    { errMsg: "setClipboardData:fail api scope is not declared in the privacy agreement" },
  ]) {
    global.wx.setClipboardData = ({ fail }) => fail(error);
    copyText("标题");
    assert.match(notice, /小程序未声明剪贴板用途.*长按/);
  }
  global.wx.setClipboardData = ({ fail }) => fail({ errno: 9876 });
  copyText("标题");
  assert.match(notice, /剪贴板写入失败.*9876.*长按/);
});
