const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const inviter = "aB3z";

test("邀请页将两个操作放在渐变卡内，统计、名单和规则依次展示", () => {
  const template = fs.readFileSync(path.join(__dirname, "../src/subpackages/member/invite/index.wxml"), "utf8");
  assert.match(template, /class="invite-hero">[\s\S]+?class="invite-actions">\s*<button[^>]+open-type="share"[^>]*>[\s\S]+?<button[^>]+bindtap="poster"[^>]*>[\s\S]+?<\/button>\s*<\/view>\s*<\/view>\s*<view class="invite-stats">/);
  assert.equal((template.match(/class="invite-stat"/g) || []).length, 4);
  assert.match(template, /<view class="invite-stat"><text>待结算邀请奖励<\/text><text class="stat-value">{{pending}}<\/text><text>元<\/text><\/view>/);
  assert.equal(template.split("{{pending}}").length - 1, 1);
  assert.ok(template.indexOf('class="invite-list"') < template.indexOf('class="invite-rules"'));
  assert.doesNotMatch(template, /我的邀请码|复制/);
});

function load(file, globals) {
  let definition;
  const register = (value) => { definition = value; };
  const source = fs.readFileSync(path.join(__dirname, "../src", file), "utf8");
  vm.runInNewContext(source, { App: register, Page: register, ...globals });
  return definition;
}

test("邀请名单显示好友注册和报名状态，统计卡显示已邀请人数", () => {
  const template = fs.readFileSync(path.join(__dirname, "../src/subpackages/member/invite/index.wxml"), "utf8");
  assert.match(template, /item\.enrolled \? '报名已通过' : '已邀请'/);
  assert.match(template, /wx:if="{{!item\.enrolled}}"[^>]*>{{friendRewardHint}}/);
  assert.match(template, /<text>已邀请<\/text>\s*<text class="stat-value">{{friendCount}}<\/text>/);
});

test("好友行随当前邀请配置更新提示，不用现行金额推断历史入账", async () => {
  let rules;
  const page = load("subpackages/member/invite/index.js", {
    wx: { showShareMenu() {} },
    require: () => ({
      request: async () => ({ code: inviter, rules, friends: [], total_fen: "0" }),
      formatFen: require("../src/services/money").formatFen,
    }),
  });
  page.setData = patch => Object.assign(page.data, patch);
  const off = { invite_fen: "0", enrollment_fen: "0", first_order_fen: "0" };
  for (const [overrides, expected] of [
    [{ enrollment_fen: "150", invite_fen: "30" }, /报名审核通过后，你可获得 1\.50 元报名奖励/],
    [{ enrollment_fen: "1", first_order_fen: "100" }, /0\.01 元报名奖励/],
    [{ first_order_fen: "50" }, /首单基础报酬入账后.*0\.50 元待结算奖励/],
    [{ invite_fen: "80" }, /当前仅设注册奖励/],
    [{}, /当前未设置邀请奖励/],
  ]) {
    rules = { ...off, ...overrides };
    await page.onShow();
    assert.match(page.data.friendRewardHint, expected);
  }
});

test("邀请名单和奖励明细各自触底追加，统计包含全量，刷新和末页不重复", async () => {
  const friends = Array.from({ length: 26 }, (_, i) => ({ id: "f" + i }));
  const receipts = Array.from({ length: 23 }, (_, i) => ({ id: "r" + i, amount_fen: "100" }));
  const page = load("subpackages/member/invite/index.js", {
    wx: { showShareMenu() {} },
    require: () => ({
      request: async () => ({ code: inviter, rules: {}, friends, receipts, enrolled: 14, total_fen: "2300" }),
      formatFen: v => v,
    }),
  });
  page.setData = (patch, done) => {
    for (const [key, value] of Object.entries(patch)) {
      const item = /^(friends|receipts)\[(\d+)\]$/.exec(key);
      if (item) page.data[item[1]][Number(item[2])] = value;
      else page.data[key] = value;
    }
    done?.();
  };
  await page.onShow();
  assert.equal(page.data.friendCount, 26);
  assert.equal(page.data.receiptCount, 23);
  assert.equal(page.data.friends.length, 10);
  page.onReachBottom();
  assert.equal(page.data.friends.length, 20);
  assert.equal(page.data.receipts.length, 10);
  page.setTab({ currentTarget: { dataset: { tab: "rewards" } } });
  page.onReachBottom();
  await page.onShow();
  assert.equal(page.data.receipts.length, 20);
  page.onReachBottom();
  page.onReachBottom();
  assert.deepEqual(Array.from(page.data.receipts, row => row.id), receipts.map(row => row.id));
  page.setTab({ currentTarget: { dataset: { tab: "people" } } });
  assert.equal(page.data.friends.length, 20);
  page.onReachBottom();
  assert.deepEqual(Array.from(page.data.friends, row => row.id), friends.map(row => row.id));
});

test("邀请名单和奖励明细有固定的切换入口，默认显示名单并可来回切换", () => {
  const template = fs.readFileSync(path.join(__dirname, "../src/subpackages/member/invite/index.wxml"), "utf8");
  const tabs = [...template.matchAll(/<button\b([^>]*\bbindtap="setTab"[^>]*)>([^<]+)<\/button>/g)];
  assert.deepEqual(tabs.map(([, attrs, label]) => [attrs.match(/data-tab="([^"]+)"/)?.[1], label]), [
    ["people", "我邀请的人"],
    ["rewards", "奖励明细"],
  ]);
  const page = load("subpackages/member/invite/index.js", { require: () => ({}) });
  page.setData = patch => Object.assign(page.data, patch);
  assert.equal(page.data.tab, "people");
  for (const tab of ["rewards", "people"]) {
    page.setTab({ currentTarget: { dataset: { tab } } });
    assert.equal(page.data.tab, tab);
  }
});

function invitationStartup(storage, sendRequest, fixture = {}) {
  const wx = {
    getStorageSync: key => storage.get(key),
    setStorageSync: (key, value) => storage.set(key, value),
    removeStorageSync: key => storage.delete(key),
    login: ({ success }) => success({ code: "wechat-login" }),
  };
  const config = { tokenKey: "token", memberKey: "member" };
  const trace = { exports: {} };
  load("services/invite-entry.js", { wx, module: trace });
  const session = { exports: {} };
  load("services/session.js", {
    wx, module: session,
    require: name => name === "./http" ? { sendRequest } : name.endsWith("invite-entry") ? trace.exports : config,
  });
  const deps = name => name.endsWith("/session") ? session.exports
    : name.endsWith("/http") ? { sendRequest: async () => {} }
    : name.endsWith("invite-entry") ? trace.exports
    : name.endsWith("/config") ? config : { flushPending: async () => {} };
  wx.switchTab = () => {};
  fixture.page = () => load("pages/invite-entry/index.js", { wx, require: deps });
  return load("app.js", { wx, require: deps });
}

test("卡片启动参数为空时先等落地页，登录时带上页面收到的邀请码和同一分享标识", async () => {
  const fixture = {};
  const sent = [];
  const app = invitationStartup(new Map(), async (path, options) => {
    sent.push(options);
    return { token: "session", user_id: "new" };
  }, fixture);
  const route = { path: "pages/invite-entry/index", query: {} };
  app.onLaunch(route);
  await app.onShow(route);
  assert.equal(sent.length, 0);
  const page = fixture.page();
  page.setData = patch => Object.assign(page.data, patch);
  await page.onLoad({});
  assert.equal(sent.length, 0);
  await page.onLoad({ invite: inviter, share_id: "abcdef123456" });
  assert.equal(sent.length, 1);
  assert.equal(sent[0].data.invite, inviter);
  assert.equal(sent[0].inviteHeaders["X-Invite-Page"], inviter);
  assert.equal(sent[0].inviteHeaders["X-Invite-Share"], "abcdef123456");
  assert.equal(sent[0].inviteHeaders["X-Mini-Build"], "0.1.22");
});

test("旧会话失效后，注册请求携带本次卡片的邀请码，网络重试和重复进入保留首个来源", async () => {
  const storage = new Map([["token", "expired"]]);
  const received = [];
  const app = invitationStartup(storage, async (path, options) => {
    if (path === "/me") throw Object.assign(Error("已失效"), { status: 401 });
    assert.equal(path, "/auth/wechat");
    received.push(options.data.invite);
    if (received.length === 1) throw Error("网络中断");
    return { user_id: "new-member", token: "new-session" };
  });
  app.onLaunch({ query: { invite: inviter } });
  await app.onShow({ query: { invite: inviter } });
  await app.onShow({ query: { scene: "Z9qp" } });
  assert.deepEqual(received, [inviter, inviter]);
  assert.equal(storage.get("token"), "new-session");
  assert.equal(storage.has("firstInvite"), false);
});

test("从分享或扫码进入时保留首个邀请，登录重试和热启动不会丢失来源", async () => {
  const storage = new Map();
  const app = invitationStartup(storage, async path => {
    if (path === "/me") return { id: "existing-member" };
    throw Error("登录待重试");
  });
  app.onLaunch({ query: { invite: inviter } });
  app.onLaunch({});
  assert.equal(storage.get("firstInvite"), inviter);
  await app.onShow({ query: { scene: "0".repeat(27) } });
  assert.equal(storage.get("firstInvite"), inviter);
  storage.clear();
  const legacy = "3NAlLO9381EzSp917k4ZKIZeqKd";
  app.onLaunch({ query: { invite: legacy } });
  assert.equal(storage.get("firstInvite"), legacy);
  storage.clear();
  await app.onShow({ query: { scene: inviter } });
  assert.equal(storage.get("firstInvite"), inviter);
  storage.clear();
  storage.set("token", "existing");
  await app.onShow({ query: { invite: inviter } });
  assert.equal(storage.has("firstInvite"), false);
});

test("邀请海报先预览，可直接关闭，仅在确认保存时写入同一张图片", async () => {
  const saved = [];
  const drawn = [];
  let exported;
  const ctx = {
    setFillStyle() {}, fillRect() {}, setFontSize() {}, fillText() {},
    drawImage: (file) => drawn.push(file), draw: (_, done) => done(),
  };
  const wx = {
    env: { USER_DATA_PATH: "/files" },
    getAccountInfoSync: () => ({ miniProgram: { envVersion: "develop" } }),
    getFileSystemManager: () => ({ writeFile: (v) => v.success() }),
    createCanvasContext: () => ctx,
    canvasToTempFilePath: (v) => {
      exported = v;
      v.success({ tempFilePath: "/poster.png" });
    },
    showToast() {}, previewImage() {},
  };
  const page = load("subpackages/member/invite/index.js", {
    wx,
    require: name => name.endsWith("invite-entry") ? (() => {
      const mod = { exports: {} };
      load("services/invite-entry.js", { wx, module: mod });
      return mod.exports;
    })() : ({
      request: async (url) => {
        assert.equal(url, "/me/invite-code?version=develop");
        return { image: "iVBORw0KGgo=" };
      },
      saveToAlbum: async (file) => saved.push(file),
      FileMediaType: { FilePNG: "image/png" },
    }),
  });
  page.data.inviterId = inviter;
  page.setData = (patch) => Object.assign(page.data, patch);
  const card = page.onShareAppMessage();
  assert.equal(card.title, "用简单创作，让内容变成收入");
  assert.match(card.path, /^\/pages\/invite-entry\/index\?invite=aB3z&share_id=[a-f0-9]{12}$/);
  assert.equal(card.imageUrl, "/subpackages/member/invite/share-cover.jpg");
  assert.ok(fs.existsSync(path.join(__dirname, "../src", card.imageUrl)));
  await page.poster();
  assert.deepEqual(drawn, [card.imageUrl, "/files/invite-code.png"]);
  assert.equal(exported.destWidth, 1000);
  assert.equal(exported.destHeight, 1280);
  assert.deepEqual(saved, []);
  assert.equal(page.data.posterPath, "/poster.png");
  page.closePoster();
  assert.equal(page.data.posterPath, "");
  assert.deepEqual(saved, []);
  await page.poster();
  page.posterLoaded();
  await Promise.all([page.savePoster(), page.savePoster()]);
  assert.deepEqual(saved, ["/poster.png"]);
  assert.equal(page.data.posterPath, "");
});

test("相册保存失败后可以留在预览重试", async () => {
  let attempts = 0;
  let settings = 0;
  let dialog;
  const page = load("subpackages/member/invite/index.js", {
    wx: { showModal: options => { dialog = options; }, openSetting: () => { settings++; }, showToast() {} },
    require: () => ({
      FileMediaType: { FilePNG: "image/png" },
      saveToAlbum: async () => { if (++attempts === 1) throw Error("保存失败"); },
    }),
  });
  page.setData = patch => Object.assign(page.data, patch);
  page.setData({ posterPath: "/preview.png", posterReady: false });
  await page.savePoster();
  assert.equal(attempts, 0);
  page.posterLoaded();
  await page.savePoster();
  assert.equal(page.data.posterPath, "/preview.png");
  assert.equal(page.data.savingPoster, false);
  dialog.success({ confirm: true });
  assert.equal(settings, 1);
  await page.savePoster();
  assert.equal(attempts, 2);
  assert.equal(page.data.posterPath, "");
});

test("海报按钮在原位置切换忙碌文案，避免微信加载图标把文字挤换行", () => {
  const file = path.join(__dirname, "../src/subpackages/member/invite/index.wxml");
  const template = fs.readFileSync(file, "utf8");
  for (const [action, state, busy, idle] of [
    ["poster", "generating", "生成中…", "生成邀请海报"],
    ["savePoster", "savingPoster", "保存中…", "保存到相册"],
  ]) {
    const button = [...template.matchAll(/<button\b([^>]+)>([^<]*)<\/button>/g)]
      .find(([, attrs]) => attrs.includes('bindtap="' + action + '"'));
    assert.ok(button);
    assert.doesNotMatch(button[1], /\bloading=/);
    assert.ok(button[1].includes("disabled=") && button[1].includes(state));
    assert.equal(button[2].trim(), "{{" + state + " ? '" + busy + "' : '" + idle + "'}}");
  }
});

test("未实名可看邀请记录，分享及海报引导实名", async () => {
  let destination;
  const page = load("subpackages/member/invite/index.js", {
    wx:{hideShareMenu(){},showShareMenu(){throw Error("未实名打开分享菜单")},showModal: async()=>({confirm:true}),navigateTo:({url})=>{destination=url}},
    require:()=>({request:async()=>({code:"",rules:{},friends:[{id:"friend"}],total_fen:"0"}),formatFen:v=>v}),
  });
  page.setData = patch => Object.assign(page.data,patch);
  await page.onShow();
  assert.equal(page.data.friendCount,1);
  assert.equal(page.onShareAppMessage(),undefined);
  await page.poster();
  assert.equal(destination,"/subpackages/member/identity/index");
});
