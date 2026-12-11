const assert = require("node:assert/strict");
const test = require("node:test");

test("a rejected application prefills its accounts and lets the owner reuse both photos", async (t) => {
  let definition;
  global.Page = (options) => {
    definition = options;
  };
  require("../src/subpackages/member/enrollment/index");
  delete global.Page;

  const page = {
    ...definition,
    data: { ...definition.data },
    setData(updates, done) {
      for (const [key, value] of Object.entries(updates)) {
        const [parent, field] = key.split(".");
        if (field) this.data[parent][field] = value;
        else this.data[parent] = value;
      }
      done?.();
    },
  };
  const submissions = [];
  const subscriptionReceipts = [];
  let accountIssues = [];
  let accountCheckUnavailable = false;
  const checks = [];
  const warnings = [];
  let agreementReads = 0;
  let lateIssues;
  let agreementUnavailable = false;
  let agreement = {
    id: "agreement-one",
    title: "营销分发任务协议",
    body: "协议正文",
  };
  t.mock.timers.enable({ apis: ["setInterval"] });
  let observeBottom;
  function finishReading() {
    observeBottom({ intersectionRatio: 0.92 });
    t.mock.timers.tick(3000);
  }
  global.wx = {
    pageScrollTo() {},
    createIntersectionObserver() {
      return {
        relativeTo() { return this; },
        observe(selector, callback) { observeBottom = callback; },
        disconnect() {},
      };
    },
    showModal: (options) => warnings.push(options),
    getStorageSync: (key) => (key === "btyx-session" ? "test-session" : ""),
    requestSubscribeMessage({ tmplIds, success }) {
      success(Object.fromEntries(tmplIds.map((id) => [id, "reject"])));
    },
    showToast() {},
    request({ method, url, data, success }) {
      if (url.endsWith("/notifications/subscriptions")) {
        subscriptionReceipts.push(data);
        success({ statusCode: 200, data: { code: 0, data: null } });
        return;
      }

      if (url.endsWith("/tasks/today")) {
        success({ statusCode: 200, data: { code: 0, data: { account_limit: 4, daily_limit: 2, price_fen: "1250" } } });
        return;
      }

      if (url.endsWith("/enrollment/check-accounts")) {
        checks.push(data);
        if (accountCheckUnavailable) {
          success({ statusCode: 503, data: { code: 503, msg: "平台数据暂时无法核实，请稍后重试", data: { issues: [
            { platform: "dy", index: 0, message: "未找到该账号，请核对账号后再试" },
            { platform: "xhs", index: 0, message: "平台数据暂时无法核实，请稍后重试" },
          ] } } });
          return;
        }
        success({ statusCode: 200, data: { code: 0, data: { issues: accountIssues } } });
        return;
      }

      if (url.endsWith("/agreement")) {
        agreementReads++;
        if (agreementUnavailable) {
          success({
            statusCode: 409,
            data: { code: 409, msg: "当前营销分发任务协议尚未发布" },
          });
          return;
        }

        success({ statusCode: 200, data: { code: 0, data: agreement } });
        return;
      }

      if (method !== "GET") {
        if (lateIssues) {
          success({ statusCode: 409, data: { code: 409, msg: "该平台账号已经绑定", data: { issues: lateIssues } } });
          return;
        }
        submissions.push(data);
        if (data.agreement_id !== agreement.id) {
          success({
            statusCode: 409,
            data: { code: 409, msg: "协议已更新，请重新阅读并确认" },
          });
          return;
        }
      }
      success({
        statusCode: 200,
        data: {
          code: 0,
          data:
            method === "GET"
              ? {
                  id: "owner",
                  enrollment_id: "previous",
                  status: "rejected",
                  identity_verified: false,
                  name: "上次报名姓名",
                  reason: "小红书主页打不开",
                  douyin: "douyin-owner",
                  xhs: "https://xhslink.com/a/old-profile",
                  enrollment_document: {
                    number: "9900**********0017",
                    front_file_id: "previous-front",
                    back_file_id: "previous-back",
                  },
                }
              : null,
        },
      });
    },
  };

  try {
    await page.load();
    assert.equal(page.data.rejected, true);
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(page.data.dailyLimit, 2);
    assert.equal(page.data.referencePrice, "12.50");
    assert.equal(page.data.bothPlatformsPrice, "25.00");
    assert.equal(page.data.douyin, "douyin-owner");
    assert.equal(page.data.xhs, "");
    assert.equal(page.data.needsXiaohongshuNumber, true);
    assert.deepEqual(page.data.document, {
      name: "上次报名姓名",
      front_file_id: "previous-front",
      back_file_id: "previous-back",
    });

    page.data.xhs = "https://www.xiaohongshu.com/user/profile/old";
    await page.submit();
    assert.match(page.data.accountErrors.xhs[0], /请填写小红书号/);
    assert.equal(submissions.length, 0);

    page.data.xhs = "xhs_2026";
    await page.load();
    assert.equal(page.data.xhs, "xhs_2026");

    page.photoChanged({
      detail: { side: "front", fileID: "replacement-front" },
    });
    page.identityRecognized({ detail: { name: "测试姓名", identity: "990000202001010011" } });
    assert.match(warnings[0]?.content || "", /18 周岁/);
    await page.submit();
    assert.match(page.data.ageError, /18 周岁/);
    assert.equal(checks.length, 0);
    assert.equal(page.data.agreementOpen, false);
    page.changeName({ detail: { value: "更正姓名" } });
    page.changeIdentity({ detail: { value: "990000199001010017" } });
    assert.equal(page.data.ageError, "");
    page.changePhone({ detail: { value: "13800000000" } });
    await page.submit();
    assert.equal(page.pendingEnrollment.name, "更正姓名");
    assert.equal(page.pendingEnrollment.identity, "990000199001010017");
    page.dismissAgreement();
    await page.confirmEnrollment();
    assert.equal(page.data.agreementOpen, true);
    assert.equal(submissions.length, 0);
    t.mock.timers.tick(4000);
    assert.equal(page.data.readReady, false);
    observeBottom({ intersectionRatio: 1 });
    t.mock.timers.tick(2999);
    assert.equal(page.data.readReady, false);
    observeBottom({ intersectionRatio: 0 });
    t.mock.timers.tick(1);
    assert.equal(page.data.readReady, false);
    finishReading();
    page.dismissAgreement();
    page.changePhone({ detail: { value: "" } });
    checks.length = 0;
    agreementReads = 0;
    page.photoChanged({ detail: { side: "front", fileID: "corrected-front" } });
    assert.equal(page.data.ageError, "");
    await page.submit();
    assert.match(page.data.error, /真实姓名和完整身份证号/);
    assert.equal(submissions.length, 0);

    page.data.document = {
      name: "上次报名姓名",
      front_file_id: "previous-front",
      back_file_id: "previous-back",
    };
    await page.submit();
    assert.match(page.data.error, /手机号/);
    assert.equal(page.data.agreementOpen, false);
    page.data.phone = "13800000000";
    page.data.extraDy = ["missing"];
    accountIssues = [{ platform: "dy", index: 1, message: "未找到该账号，请核对账号后再试" }];
    await Promise.all([page.submit(), page.submit()]);
    assert.deepEqual(checks, [{ platform_accounts: { dy: ["douyin-owner", "missing"], xhs: ["xhs_2026"] } }]);
    assert.equal(agreementReads, 0);
    assert.equal(page.data.agreementOpen, false);
    assert.equal(page.data.accountErrors.dy[1], accountIssues[0].message);
    page.removeAccount({ currentTarget: { dataset: { field: "extraDy", index: 0 } } });
    assert.ok(!page.data.accountErrors.dy[1]);
    accountIssues = [];
    accountCheckUnavailable = true;
    await page.submit();
    assert.match(page.data.accountErrors.dy[0], /未找到/);
    assert.match(page.data.accountErrors.xhs[0], /稍后重试/);
    assert.equal(page.data.agreementOpen, false);
    assert.equal(agreementReads, 0);
    assert.equal(page.data.xhs, "xhs_2026");
    accountCheckUnavailable = false;
    agreementUnavailable = true;
    const attempt = page.submit();
    assert.equal(page.data.agreementOpen, false);
    assert.equal(page.data.agreementLoading, true);
    await attempt;
    assert.equal(page.data.agreementOpen, false);
    assert.equal(page.data.agreementLoading, false);
    assert.equal(page.data.error, "暂无协议");
    assert.equal(submissions.length, 0);

    agreementUnavailable = false;
    await page.submit();
    assert.equal(page.data.agreementOpen, true);
    assert.equal(page.data.agreement.id, "agreement-one");
    assert.equal(submissions.length, 0);
    finishReading();
    page.dismissAgreement();
    assert.equal(page.data.agreementOpen, false);
    assert.equal(submissions.length, 0);
    assert.equal(page.data.xhs, "xhs_2026");

    await page.submit();
    lateIssues = [{ platform: "xhs", index: 0, message: "该平台账号已经绑定" }];
    finishReading();
    await page.confirmEnrollment();
    assert.equal(page.data.agreementOpen, false);
    assert.equal(page.data.accountErrors.xhs[0], lateIssues[0].message);
    lateIssues = null;
    await page.submit();
    agreement = { ...agreement, id: "agreement-two", body: "新版协议正文" };
    finishReading();
    await page.confirmEnrollment();
    assert.equal(submissions.length, 1);
    assert.equal(submissions[0].agreement_id, "agreement-one");
    assert.equal(page.data.user.status, "rejected");
    assert.equal(page.data.agreement.body, "新版协议正文");
    assert.match(page.data.agreementError, /协议已更新/);
    await page.confirmEnrollment();
    assert.equal(submissions.length, 1);

    finishReading();
    await page.confirmEnrollment();
    assert.deepEqual(submissions[1], {
      phone: "13800000000",
      platform_accounts: { dy: ["douyin-owner"], xhs: ["xhs_2026"] },
      douyin: "douyin-owner",
      xhs: "xhs_2026",
      agreement_id: "agreement-two",
      previous_enrollment_id: "previous",
      front_file_id: "previous-front",
      back_file_id: "previous-back",
    });
    assert.equal(submissions.length, 2);
    assert.equal(page.data.agreementOpen, false);
    assert.equal(page.data.user.status, "pending");
    assert.equal(subscriptionReceipts.length, 3);
    for (const receipt of subscriptionReceipts) {
      assert.equal(receipt.scene, "enrollment");
      assert.equal(receipt.choices[0].template_id, "lRpXa_GcSSdTfsMcNX1vl4fC9jCsvAiQSr_fjp66nls");
      assert.equal(receipt.choices[0].result, "reject");
    }
  } finally {
    delete global.wx;
  }
});

test("营销分发账号先进入报名页，通过后可从报名页管理账号", () => {
  const { readFileSync } = require("node:fs");
  const { join } = require("node:path");
  const me = readFileSync(join(__dirname, "../src/pages/me/index.wxml"), "utf8");
  const form = readFileSync(join(__dirname, "../src/subpackages/member/enrollment/index.wxml"), "utf8");
  const card = me.match(/<navigator[^>]+marketing-accounts[^>]*>/)?.[0];
  assert.ok(card && card.includes('url="/subpackages/member/enrollment/index"'));
  assert.match(form, /url="\/subpackages\/member\/accounts\/index"/);
  assert.match(form, /你已经完成实名认证，不用再传/);
});
