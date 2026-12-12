const assert = require("node:assert/strict");
const test = require("node:test");
const {
  withdrawalAmountError,
  presentWallet,
  presentLedger,
} = require("../src/services/wallet-view");

test("收益统计使用服务端金额，收支流水保留每笔的正负方向", () => {
  const wallet = presentWallet({
    earned_fen: "900719925474099300",
    pending_fen: "750",
    announcement: "本周五起提现",
    month_earned_fen: "2000",
    available_fen: "3750",
    min_withdrawal_fen: "10",
    max_withdrawal_fen: "20000",
  });
  assert.equal(wallet.earned, "9007199254740993.00");
  assert.equal(wallet.pending, "7.50");
  assert.equal(wallet.announcement, "本周五起提现");
  assert.equal(wallet.monthEarned, "20.00");
  assert.equal(wallet.defaultAmount, "37.50");
  assert.equal(
    presentLedger({
      kind: "withdrawal_freeze",
      amount_fen: "-1050",
      created_at: "2026-11-18T16:02:00Z",
    }).signedAmount,
    "−¥10.50",
  );
  assert.equal(
    presentLedger({
      kind: "settlement_credit",
      amount_fen: "750",
      created_at: "2026-11-18T16:02:00Z",
    }).time,
    "2026-11-19 00:02",
  );
});

test("提现默认金额受单笔限额约束，校验余额和最小金额", () => {
  const limits = {
    min_withdrawal_fen: "10",
    max_withdrawal_fen: "20000",
    earned_fen: "0",
    pending_fen: "0",
    month_earned_fen: "0",
  };
  const wallet = presentWallet({ ...limits, available_fen: "30000" });
  assert.equal(wallet.defaultAmount, "200.00");
  assert.match(withdrawalAmountError("200.01", wallet), /单笔最多/);
  assert.match(withdrawalAmountError("0.09", wallet), /单笔最少/);
  assert.match(withdrawalAmountError("1.555", wallet), /两位小数/);
  assert.equal(withdrawalAmountError("20.00", wallet), "");
  const small = presentWallet({ ...limits, available_fen: "50" });
  assert.match(withdrawalAmountError("1.00", small), /超过可提现余额/);
  assert.equal(
    presentWallet({ ...limits, available_fen: "9" }).canWithdraw,
    false,
  );
});

test("收益页首次加载使用不可操作的金额、余额卡和明细骨架", () => {
  const {readFileSync} = require("node:fs");
  const template = readFileSync(require.resolve("../src/pages/wallet/index.wxml"), "utf8");
  assert.match(template, /loading && !wallet/);
  assert.match(template, /wallet-skeleton-amount/);
  assert.match(template, /wallet-skeleton-balance/);
  assert.match(template, /wallet-skeleton-row/);
});

test("点击提现重新读取开放日期，关闭时提示，下次开放后进入提现页", async (t) => {
  const originalPage = global.Page;
  const originalWx = global.wx;
  t.after(() => {
    global.Page = originalPage;
    global.wx = originalWx;
  });
  const notices = [];
  const routes = [];
  let page;
  let open = false;
  let verified = true;
  global.Page = (definition) => {
    page = { ...definition, setData(update) { Object.assign(this.data, update); } };
  };
  global.wx = {
    getStorageSync: () => "wallet-session",
    showToast: ({ title }) => notices.push(title),
    showModal: ({content, success})=>{notices.push(content);success({confirm:true})},
    navigateTo: ({ url, complete }) => { routes.push(url); complete(); },
    request({ url, success }) {
      if (url.endsWith("/me")) {success({statusCode:200,data:{code:0,data:{identity_verified:verified}}});return;}
      assert.ok(url.endsWith("/wallet"));
      const data = {
        available_fen: "100", earned_fen: "100", pending_fen: "0", month_earned_fen: "100",
        min_withdrawal_fen: "10", max_withdrawal_fen: "1000",
        withdrawal_open: open, withdrawal_days: "周五至周日", withdrawal_hint: "本周五可提现",
      };
      success({ statusCode: 200, data: { code: 0, data } });
    },
  };
  require("../src/pages/wallet/index");
  await page.openWithdrawals();
  assert.deepEqual(notices, ["本周五可提现"]);
  assert.deepEqual(routes, []);
  assert.equal(page.data.wallet.withdrawalDays, "周五至周日");
  open = true;
  await page.openWithdrawals();
  assert.deepEqual(routes, ["/subpackages/member/withdrawal/index"]);
  assert.deepEqual(notices, ["本周五可提现"]);
  verified = false;
  await page.openWithdrawals();
  assert.equal(routes.at(-1),"/subpackages/member/identity/index");
  assert.match(notices.at(-1), /实名/);
});

test("待结算逐条金额以整数分格式化", () => {
  const { presentWallet } = require("../src/services/wallet-view");
  const wallet = presentWallet({ available_fen: "0", min_withdrawal_fen: "10", max_withdrawal_fen: "100000", earned_fen: "0", month_earned_fen: "0", pending_fen: "123", pending_items: [{ id: "r", title: "人工补发", amount_fen: "123" }] });
  assert.equal(wallet.pendingItems[0].amount, "1.23");
});
