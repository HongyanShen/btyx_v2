const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const test = require("node:test");
const { tokenKey, request } = require("../src/services/request");
const session = require("../src/services/session");

let application;
global.App = (definition) => {
  application = definition;
};
require("../src/app");
delete global.App;

function mockWx({ failRequests = false } = {}) {
  const storage = new Map();
  const requests = [];
  const navigations = [];
  let loginCalls = 0;
  global.wx = {
    getStorageSync: (key) => storage.get(key),
    setStorageSync: (key, value) => storage.set(key, value),
    removeStorageSync: (key) => storage.delete(key),
    login: ({ success }) => {
      loginCalls++;
      success({ code: "wx-login-code" });
    },
    navigateTo: (options) => navigations.push(options.url),
    request: (options) => {
      requests.push(options);
      if (failRequests) options.fail();
    },
  };
  return { storage, requests, navigations, loginCalls: () => loginCalls };
}

function ok(request, data) {
  request.success({ statusCode: 200, data: { code: 0, data } });
}

function expired(request) {
  request.success({
    statusCode: 401,
    data: { code: 401, msg: "登录已失效" },
  });
}

function flushRequests() {
  return new Promise(setImmediate);
}

function page(path) {
  global.Page = (definition) => {
    global.definition = definition;
  };
  delete require.cache[require.resolve(path)];
  require(path);
  const definition = global.definition;
  return {
    ...definition,
    data: { ...definition.data },
    setData(values) {
      for (const [key, value] of Object.entries(values)) {
        const [field, property] = key.split(".");
        if (property) {
          this.data[field] = { ...this.data[field], [property]: value };
        } else {
          this.data[field] = value;
        }
      }
    },
  };
}

test("disabled local demo login does not need a device information API", async () => {
  const fake = mockWx();
  await assert.rejects(session.localLogin(), /本地联调登录仅限开发者工具/);
  assert.deepEqual(fake.requests, []);
});

test("home retains its network error when device information is unavailable", async () => {
  const fake = mockWx({ failRequests: true });
  fake.storage.set(tokenKey, "saved-session");
  const home = page("../src/pages/home/index");

  await home.load();

  assert.match(home.data.error, /网络连接失败/);
  assert.equal(home.data.localDemo, false);
  assert.equal(home.data.loading, false);
});

test("我的 keeps the profile entry without a WeChat avatar prompt", () => {
  const markup = readFileSync(join(__dirname, "../src/pages/me/index.wxml"), "utf8");
  assert.match(markup, /bindtap="openProfile"/);
  assert.doesNotMatch(markup, /用微信头像|open-type="chooseAvatar"/);
});

test("app startup signs in once and 我的 opens the profile after login", async () => {
  const fake = mockWx();
  const startup = application.onShow();
  const me = page("../src/pages/me/index");
  const load = me.load();
  const privateRequest = request("/wallet");
  await flushRequests();

  assert.equal(fake.loginCalls(), 1);
  assert.equal(fake.requests.length, 1);
  assert.match(fake.requests[0].url, /\/auth\/wechat$/);
  ok(fake.requests[0], { token: "signed-in" });
  await flushRequests();

  const fetch = (path) =>
    fake.requests.find((request) => request.url.endsWith(path));
  const profile = fetch("/me");
  const wallet = fetch("/wallet");
  assert.equal(profile.header.Authorization, "Bearer signed-in");
  assert.equal(wallet.header.Authorization, "Bearer signed-in");
  ok(profile, { nickname: "微信用户Awdx" });
  ok(wallet, {});
  await flushRequests();
  ok(fetch("/notifications"), []);
  await Promise.all([startup, load, privateRequest]);

  assert.equal(me.data.user.nickname, "微信用户Awdx");
  me.openProfile();
  assert.deepEqual(fake.navigations, ["/subpackages/member/profile/index"]);
});

test("an expired stored session is renewed automatically at startup", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "old-session");
  const startup = application.onShow();
  assert.match(fake.requests[0].url, /\/me$/);
  expired(fake.requests[0]);
  await flushRequests();

  assert.equal(fake.loginCalls(), 1);
  assert.match(fake.requests[1].url, /\/auth\/wechat$/);
  ok(fake.requests[1], { token: "renewed-session" });
  await startup;
  assert.equal(fake.storage.get(tokenKey), "renewed-session");
});

test("我的 distinguishes missing saved identity from a first-time verification", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "saved-session");
  const me = page("../src/pages/me/index");
  const loading = me.load();
  await flushRequests();
  ok(fake.requests[0], {
    identity_verified: false,
    identity_resubmission_required: true,
  });
  await flushRequests();
  ok(fake.requests[1], []);
  await loading;

  assert.equal(me.data.identityTag, "实名待补交");
  assert.equal(me.data.identityAction, "去补交");
});

test("failed automatic login keeps the manual login entrances available", async () => {
  const fake = mockWx({ failRequests: true });
  const startup = application.onShow();
  const me = page("../src/pages/me/index");
  await Promise.all([startup, me.load()]);
  assert.equal(me.data.user, null);
  assert.equal(fake.loginCalls(), 1);
  assert.equal(fake.requests.length, 1);
  me.openProfile();
  me.openLogin();
  assert.deepEqual(fake.navigations, [
    "/subpackages/member/login/index",
    "/subpackages/member/login/index",
  ]);
});

test("protected requests stay logged out and explicit login is shared across taps", async () => {
  const fake = mockWx();
  await assert.rejects(request("/me"), /请先登录/);
  assert.equal(fake.loginCalls(), 0);

  const first = session.login();
  const second = session.login();
  await Promise.resolve();
  assert.equal(fake.loginCalls(), 1);
  assert.deepEqual(fake.requests[0].data, { code: "wx-login-code" });
  ok(fake.requests[0], { token: "signed-in" });
  await Promise.all([first, second]);
  assert.equal(fake.storage.get(tokenKey), "signed-in");

  const logout = session.logout();
  assert.match(fake.requests[1].url, /\/auth\/logout$/);
  assert.equal(fake.requests[1].header.Authorization, "Bearer signed-in");
  ok(fake.requests[1], null);
  await logout;
  assert.equal(fake.storage.has(tokenKey), false);
});

test("an expired response from an older request leaves a newer session intact", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "old-session");
  const pending = request("/me");
  fake.storage.set(tokenKey, "new-session");
  expired(fake.requests[0]);
  await assert.rejects(pending, /登录已失效/);
  assert.equal(fake.storage.get(tokenKey), "new-session");
});

test("foreground expiry renews once and retries concurrent profile requests", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "old-session");
  const fetchProfile = request("/me");
  const saveProfile = request("/me", {
    method: "PUT",
    data: { nickname: "新昵称", avatar_file_id: "ready-avatar" },
  });
  const completed = Promise.allSettled([fetchProfile, saveProfile]);

  expired(fake.requests[0]);
  expired(fake.requests[1]);
  await flushRequests();
  assert.equal(fake.loginCalls(), 1);
  assert.match(fake.requests[2].url, /\/auth\/wechat$/);
  ok(fake.requests[2], { token: "renewed-session" });
  await flushRequests();

  assert.equal(fake.requests.length, 5);
  assert.equal(fake.requests[3].header.Authorization, "Bearer renewed-session");
  assert.equal(fake.requests[4].header.Authorization, "Bearer renewed-session");
  assert.equal(fake.requests[4].method, "PUT");
  assert.deepEqual(fake.requests[4].data, fake.requests[1].data);
  ok(fake.requests[3], { nickname: "微信用户Awdx" });
  ok(fake.requests[4], null);
  assert.deepEqual(await completed, [
    { status: "fulfilled", value: { nickname: "微信用户Awdx" } },
    { status: "fulfilled", value: null },
  ]);
});

test("a second unauthorized response ends recovery without a retry loop", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "old-session");
  const result = assert.rejects(request("/me"), /登录已失效/);
  expired(fake.requests[0]);
  await flushRequests();
  assert.equal(fake.loginCalls(), 1);
  ok(fake.requests[1], { token: "renewed-session" });
  await flushRequests();
  expired(fake.requests[2]);
  await result;

  assert.equal(fake.requests.length, 3);
  assert.equal(fake.storage.has(tokenKey), false);
});

test("我的 shows the returned profile when refreshing its session in the foreground", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "old-session");
  const me = page("../src/pages/me/index");
  const load = me.load();
  await flushRequests();

  expired(fake.requests[0]);
  await flushRequests();
  ok(fake.requests[1], { token: "renewed-session" });
  await flushRequests();
  ok(fake.requests[2], { nickname: "联调兔", verified_phone: "138****0000" });
  await flushRequests();
  ok(fake.requests[3], []);
  await load;

  assert.equal(me.data.user.nickname, "联调兔");
  assert.equal(me.data.user.verified_phone, "138****0000");
  assert.equal(me.data.signedIn, true);
});

test("个人信息页只展示资料编辑，保存后没有协议或订阅入口", () => {
  const markup = readFileSync(join(__dirname, "../src/subpackages/member/profile/index.wxml"), "utf8");
  assert.doesNotMatch(markup, /营销分发任务协议|订阅任务提醒|\.\.\/agreement\/index/);
  assert.match(markup, /form-type="submit"[^>]*>保存<\/button>/);
});

test("个人信息 submits the native form nickname and exchanges only the WeChat phone code", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "signed-in");
  const profile = page("../src/subpackages/member/profile/index");
  profile.setData({ user: { nickname: "微信用户Awdx" }, loading: false });
  const phone = profile.getPhone({ detail: { code: "one-time-phone-code" } });
  assert.deepEqual(fake.requests[0].data, { code: "one-time-phone-code" });
  ok(fake.requests[0], { verified_phone: "138****0000" });
  await phone;
  assert.equal(profile.data.user.verified_phone, "138****0000");

  let wentBack = false;
  wx.navigateBack = () => {
    wentBack = true;
  };
  wx.showToast = () => {};
  const save = profile.save({
    detail: { value: { nickname: "我的微信昵称" } },
  });
  assert.deepEqual(fake.requests[1].data, { nickname: "我的微信昵称" });
  ok(fake.requests[1], null);
  await save;
  assert.equal(wentBack, true);
});

function finishOverview(requests, user = { status: "approved", consented: true }) {
  for (const req of requests) {
    const result = {
      "/api/v1/me": user,
      "/api/v1/tasks/today": { has_content: true, price_fen: "825" },
      "/api/v1/assignments": [],
      "/api/v1/creative/catalog": { online: false, tasks: [], mine: [] },
    }[new URL(req.url).pathname];
    assert.ok(result);
    ok(req, result);
  }
}

test("首页首次点击只执行一次，离开首页后取消待跳转", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "cold");
  const home = page("../src/pages/home/index");
  const first = home.load();
  home.followGuide();
  home.followGuide();
  assert.deepEqual(fake.navigations, []);
  await flushRequests();
  finishOverview(fake.requests);
  await first;
  assert.deepEqual(fake.navigations, ["/subpackages/task/today/index"]);

  const other = page("../src/pages/home/index");
  const next = other.load();
  other.followGuide();
  other.onHide();
  await flushRequests();
  finishOverview(fake.requests.slice(4));
  await next;
  assert.equal(fake.navigations.length, 1);
});

test("首页刷新时直接打开详情，复用在途或刚完成的查询，返回详情重新检查", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "warm");
  const home = page("../src/pages/home/index");
  home.route = "pages/home/index";
  const first = home.load();
  await flushRequests();
  finishOverview(fake.requests);
  await first;

  const previous = global.getCurrentPages;
  try {
    const detail = page("../src/subpackages/task/today/index");
    global.getCurrentPages = () => [home, detail];
    const refresh = home.load();
    home.followGuide();
    assert.deepEqual(fake.navigations, ["/subpackages/task/today/index"]);
    detail.onLoad();
    const opened = detail.onShow();
    await flushRequests();
    assert.equal(fake.requests.length, 8);
    finishOverview(fake.requests.slice(4));
    await Promise.all([refresh, opened]);
    assert.equal(detail.data.action, "claim");

    const reopened = page("../src/subpackages/task/today/index");
    global.getCurrentPages = () => [home, reopened];
    reopened.onLoad();
    await reopened.onShow();
    assert.equal(fake.requests.length, 8);
    assert.equal(reopened.data.price, "8.25");
    const returned = reopened.onShow();
    await flushRequests();
    assert.equal(fake.requests.length, 11);
    finishOverview(fake.requests.slice(8), { blocked: true });
    await returned;
    assert.equal(reopened.data.actionLabel, "账号已暂停领取");
  } finally {
    global.getCurrentPages = previous;
  }
});

test("个人资料在头像返回前可以编辑，迟到的头像保留用户已选图片", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "profile");
  const profile = page("../src/subpackages/member/profile/index");
  const load = profile.load();
  await flushRequests();
  ok(fake.requests[0], { nickname: "联调兔", avatar_file_id: "old-avatar" });
  await flushRequests();
  assert.equal(profile.data.user.nickname, "联调兔");
  assert.equal(profile.data.loading, false);
  assert.equal(fake.requests.length, 2);
  profile.chooseAvatar({ detail: { avatarUrl: "wxfile://new-avatar" } });
  ok(fake.requests[1], { url: "https://example.test/old-avatar" });
  await load;
  await flushRequests();
  assert.equal(profile.data.avatar, "wxfile://new-avatar");
  let previewed;
  global.wx.previewImage = (options) => { previewed = options; };
  await profile.previewAvatar();
  assert.deepEqual(previewed, { current: "wxfile://new-avatar", urls: ["wxfile://new-avatar"] });
});

test("详情只复用同一会话、同一业务日内的新鲜首页结果", async () => {
  const fake = mockWx();
  const home = page("../src/pages/home/index");
  home.route = "pages/home/index";
  const clock = Date.now;
  const pages = global.getCurrentPages;
  let now = Date.parse("2026-11-21T12:00:00+08:00");
  Date.now = () => now;
  async function openAndExpectRequests() {
    const detail = page("../src/subpackages/task/today/index");
    global.getCurrentPages = () => [home, detail];
    const before = fake.requests.length;
    detail.onLoad();
    const load = detail.onShow();
    await flushRequests();
    assert.equal(fake.requests.length - before, 3);
    finishOverview(fake.requests.slice(before));
    await load;
  }
  async function refreshHome() {
    const before = fake.requests.length;
    const load = home.load();
    await flushRequests();
    finishOverview(fake.requests.slice(before));
    await load;
  }
  try {
    fake.storage.set(tokenKey, "account-a");
    await refreshHome();
    fake.storage.set(tokenKey, "account-b");
    await openAndExpectRequests();
    await refreshHome();
    now += 60000;
    await openAndExpectRequests();
    now = Date.parse("2026-11-21T23:59:59+08:00");
    await refreshHome();
    now += 2000;
    await openAndExpectRequests();
  } finally {
    Date.now = clock;
    global.getCurrentPages = pages;
  }
});

test("查看重派任务先跳转，目标页从一次列表查询中取得重派与原任务", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "reissued");
  const source = page("../src/subpackages/task/detail/index");
  source.onLoad({ id: "original" });
  let route = "";
  wx.redirectTo = ({ url }) => { route = url; };
  source.openReissue({ currentTarget: { dataset: { platform: "dy" } } });
  assert.equal(fake.requests.length, 0);
  const target = new URL(route, "https://example.test");
  assert.equal(target.pathname, "/subpackages/task/detail/index");
  const detail = page("../src/subpackages/task/detail/index");
  detail.onLoad(Object.fromEntries(target.searchParams));
  const load = detail.load();
  await flushRequests();
  const original = { id: "original", body: "旧要求", files: [] };
  ok(fake.requests[0], [
    original,
    { ...original, id: "new", source: "reissued", source_id: original.id,
      platforms: ["dy"], steps: [], submissions: [], status: "in_progress",
      body: "新要求", price_fen: "750" },
  ]);
  await load;
  assert.equal(detail.data.task.id, "new");
  assert.equal(detail.data.task.bodyUpdated, true);
  assert.equal(fake.requests.length, 1);
});

test("我的按审核通过账号显示两个平台数量，隐藏完整手机号", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "active");
  const me = page("../src/pages/me/index");
  const pending = me.onShow();
  await flushRequests();
  ok(fake.requests[0], { status: "approved", verified_phone: "13800000000" });
  await flushRequests();
  ok(
    fake.requests.find((r) => r.url.endsWith("/me/accounts")),
    {
      limit: 3,
      daily_limit: 1,
      accounts: [
        { platform: "dy", status: "approved", remaining: 1 },
        { platform: "dy", status: "pending", remaining: 0 },
      ],
    },
  );
  ok(
    fake.requests.find((r) => r.url.endsWith("/notifications")),
    [],
  );
  await pending;
  assert.equal(
    me.data.accountCaption,
    "抖音 1 个 · 小红书 0 个（每个平台最多 3 个）",
  );
  assert.equal(me.data.phoneLabel, "手机 138****0000");
});

test("分发账号切换平台、提交失败后更正和受限删除", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "active");
  const accounts = page("../src/subpackages/member/accounts/index");
  const pending = accounts.onShow();
  await flushRequests();
  const response = {
    limit: 2,
    daily_limit: 1,
    accounts: [
      {
        id: "a",
        platform: "dy",
        status: "approved",
        handle: "dy1",
        remaining: 1,
        remove_reason: "至少保留一个账号",
      },
    ],
  };
  ok(fake.requests[0], response);
  await pending;
  accounts.remove({ currentTarget: { dataset: { id: "a" } } });
  await accounts.confirmRemove();
  assert.equal(accounts.data.removing.remove_reason, "至少保留一个账号");
  assert.equal(fake.requests.length, 1);
  accounts.dismiss();
  accounts.select({ currentTarget: { dataset: { index: 1 } } });
  assert.equal(accounts.data.group.slots.length, 2);
  accounts.showForm();
  accounts.input({ detail: { value: " red " } });
  const failed = accounts.bind();
  fake.requests.at(-1).fail();
  await failed;
  assert.equal(accounts.data.value, " red ");
  assert.match(accounts.data.actionError, /网络连接失败/);
  const saved = accounts.bind();
  const submit = fake.requests.at(-1);
  assert.deepEqual(submit.data, { platform: "xhs", value: "red" });
  ok(submit, null);
  await flushRequests();
  ok(fake.requests.at(-1), {
    ...response,
    accounts: [
      ...response.accounts,
      { id: "b", platform: "xhs", status: "pending", remaining: 0 },
    ],
  });
  await saved;
  assert.equal(accounts.data.adding, false);
  assert.equal(accounts.data.group.slots.length, 1);
  assert.equal(accounts.data.group.rows[0].status, "pending");
});

test("我的按报名状态打开账号管理或报名，并保留设计稿的独立二级入口", () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "active");
  const me = page("../src/pages/me/index");
  for (const [status, target] of [
    ["approved", "accounts"],
    ["pending", "enrollment"],
    ["rejected", "enrollment"],
    ["none", "enrollment"],
  ]) {
    me.setData({ user: { status } });
    me.openAccounts();
    assert.equal(
      fake.navigations.at(-1),
      "/subpackages/member/" + target + "/index",
    );
  }
  const markup = readFileSync(
    join(__dirname, "../src/pages/me/index.wxml"),
    "utf8",
  );
  for (const text of [
    "管理",
    "guide/index",
    "type=orders",
    "type=history",
    "type=me-points",
  ])
    assert.ok(markup.includes(text), text);
  assert.doesNotMatch(markup, /订阅任务提醒|营销分发任务协议/);
});

test("消息通知按审核、任务和结算筛选，其他通知仍在全部中", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "active");
  const messages = page("../src/subpackages/member/notifications/index");
  const finished = messages.load();
  await flushRequests();
  const titles = [
    "报名审核结果",
    "发布链接提交提醒",
    "分发结算已入账",
    "结算入账未通过",
    "反馈已回复",
  ];
  ok(
    fake.requests[0],
    titles.map((title, i) => ({
      title,
      id: String(i),
      created_at: "2026-12-02T01:00:00Z",
    })),
  );
  await finished;
  for (const [tab, expected] of [
    ["审核", titles.slice(0, 1)],
    ["任务", titles.slice(1, 2)],
    ["结算", titles.slice(2, 4)],
    ["全部", titles],
  ]) {
    messages.selectTab({ currentTarget: { dataset: { tab } } });
    assert.deepEqual(
      messages.data.visible.map((item) => item.title),
      expected,
    );
  }
});

test("已读任务消息先打开详情，点查看任务才进入执行页", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "active");
  const messages = page("../src/subpackages/member/notifications/index");
  const finished = messages.load();
  await flushRequests();
  const url = "/subpackages/task/creative/index?work=work1";
  ok(fake.requests[0], [{id:"n", title:"任务内容已更新", read:true, task_path:url, created_at:"2026-12-02T01:00:00Z"}]);
  await finished;
  await messages.read({currentTarget:{dataset:{id:"n"}}});
  assert.equal(messages.data.detail.id, "n");
  assert.equal(fake.navigations.length, 0);
  messages.viewTask();
  assert.equal(fake.navigations.at(-1), url);
});

test("实名表单先上传身份证照片，再显示姓名和证件号", () => {
  const markup = readFileSync(
    join(__dirname, "../src/subpackages/member/identity/index.wxml"),
    "utf8",
  );
  const photos = markup.indexOf("<identity-photos");
  const name = markup.indexOf('id="name"');
  const identity = markup.indexOf('id="identity"');
  assert.ok(photos >= 0 && photos < name && name < identity);
});

test("挂车指引提交文字反馈，失败后保留原文，重复点击只提交一次", async () => {
  const fake = mockWx();
  fake.storage.set(tokenKey, "active");
  const feedback = page("../src/subpackages/member/feedback/index");
  await feedback.submit();
  assert.equal(fake.requests.length, 0);
  feedback.input({ detail: { value: " 在第二步找不到商品橱窗 " } });
  const attempt = feedback.submit();
  await feedback.submit();
  await flushRequests();
  assert.equal(fake.requests.length, 1);
  assert.deepEqual(fake.requests[0].data, { body: "在第二步找不到商品橱窗" });
  fake.requests[0].fail();
  await attempt;
  assert.equal(feedback.data.body, " 在第二步找不到商品橱窗 ");
  assert.ok(feedback.data.error);
  const retry = feedback.submit();
  await flushRequests();
  ok(fake.requests[1], null);
  await retry;
  assert.equal(feedback.data.body, "");
  assert.ok(feedback.data.sent);
});
