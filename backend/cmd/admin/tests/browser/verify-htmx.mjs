import { verifyCreatorRewards } from "./verify-creator-rewards.mjs";
import { verifyStatistics } from "./verify-statistics.mjs";
import { verifyCreativeTasks } from "./verify-creative-tasks.mjs";
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import { chromium } from "playwright-core";
import { verifyEnrollment } from "./verify-enrollment.mjs";
import { verifyDateTimePicker } from "./verify-date-time-picker.mjs";
import { verifyIdentityRecords } from "./verify-identity-records.mjs";
import { verifySettlementCategories } from "./verify-settlement-categories.mjs";
import { recordVideoFixture, verifyDirectUpload } from "./verify-upload.mjs";

const base = process.env.BTYX_BROWSER_URL;
const username = process.env.BTYX_BROWSER_USER;
const password = process.env.BTYX_BROWSER_PASSWORD;
const reviewer = process.env.BTYX_BROWSER_REVIEWER;
const file = process.env.BTYX_BROWSER_FILE;
assert.ok(
  base && username && password && reviewer && file,
  "Run through TestAdminBrowser",
);

const screenshotDirectory = path.resolve(
  import.meta.dirname,
  "../../../../../artifacts/screenshots",
);
await fs.mkdir(screenshotDirectory, { recursive: true });
const browser = await chromium.launch({ channel: "msedge", headless: true });
const context = await browser.newContext({
  viewport: { width: 1440, height: 1000 },
  locale: "zh-CN",
  timezoneId: "Asia/Shanghai",
  reducedMotion: "reduce",
});
const page = await context.newPage();
page.setDefaultTimeout(10000);
const browserErrors = [];
page.on("pageerror", (error) => browserErrors.push(error.message));
page.on("console", (message) => {
  if (
    message.type() === "error" &&
    /Content Security Policy|Refused to|hydration|not a valid selector/.test(
      message.text(),
    )
  ) {
    browserErrors.push(message.text());
  }
});

const tasks = "营销分发 · 分发任务";
const reviews = "营销分发 · 发布链接审核";
const destinations = [
  ["分发任务", tasks],
  ["分发员报名审核", "营销分发 · 分发员报名审核"],
  ["分发员管理", "营销分发 · 分发员管理"],
  ["发布链接审核", reviews],
  ["分发结算", "营销分发 · 分发结算"],
  ["创作者激励管理", "创作者激励管理"],
  ["营销设置", "营销分发 · 营销设置"],
  ["财务劳务报表", "每周应付劳务报表"],
  ["数据统计", "营销分发 · 数据统计"],
  ["提现记录", "提现记录"],
  ["实名认证记录", "报名审核 · 实名认证记录"],
  ["余额流水", "余额流水"],
  ["分发协议", "分发协议"],
  ["反馈与咨询", "反馈与咨询"],
  ["操作审计", "操作审计"],
  ["运营账号", "运营账号"],
];

async function visit(menu, title = menu, useMobileMenu = false) {
  if (useMobileMenu) {
    await page.getByRole("button", { name: "打开导航菜单" }).click();
  }

  const nav = useMobileMenu
    ? page.getByRole("dialog", { name: "导航菜单" })
    : page;
  const section = (useMobileMenu ? nav : page.locator(".sidebar"))
    .locator("details")
    .filter({
      has: page.getByRole("link", {
        name: menu,
        exact: true,
        includeHidden: true,
      }),
    });
  if (!(await section.evaluate((el) => el.open)))
    await section.locator("summary").click();
  const link = nav.getByRole("link", { name: menu, exact: true });
  const linkURL = await link.getAttribute("href");
  const html = page.waitForResponse(
    (response) =>
      response.request().headers()["hx-request"] === "true" &&
      response.request().method() === "GET" &&
      new URL(response.url()).pathname === new URL(linkURL, base).pathname,
  );
  await link.click();
  const response = await html;
  assert.equal(response.status(), 200);
  assert.match(response.headers()["content-type"], /text\/html/);
  await page.getByRole("heading", { name: title, exact: true }).waitFor();
  if (useMobileMenu && (await page.locator("[data-table-filters]").count())) {
    await page.waitForURL(
      (url) =>
        url.pathname === new URL(linkURL, base).pathname && url.search !== "",
    );
    await page.getByRole("heading", { name: title, exact: true }).waitFor();
  }
  if (useMobileMenu) await nav.waitFor({ state: "hidden" });
}

async function screenshot(name, locator = page) {
  await locator.screenshot({
    path: path.join(screenshotDirectory, `htmx-${name}.png`),
    animations: "disabled",
  });
}

async function expectNoOverflow() {
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    true,
  );
}

async function login(account, secret) {
  await page.getByLabel("用户名").fill(account);
  await page.getByLabel("密码", { exact: true }).fill(secret);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL((url) => url.pathname !== "/login", {
    waitUntil: "load",
  });
}

async function verifyPageWatermark(surface, operator) {
  const style = await surface.evaluate((element) => {
    const overlay = getComputedStyle(element, "::after");
    return {
      content: overlay.content,
      image: overlay.backgroundImage,
      repeat: overlay.backgroundRepeat,
      pointer: overlay.pointerEvents,
    };
  });
  if (operator === null) {
    assert.equal(style.content, "none");
    return;
  }
  assert.equal(style.pointer, "none");
  assert.equal(style.repeat, "repeat");
  const tile = /base64,([^")]+)/.exec(style.image);
  assert.ok(tile, "缺少页面水印");
  const markup = Buffer.from(tile[1], "base64").toString("utf8");
  const labels = await surface.evaluate((_, svg) => {
    const tile = new DOMParser().parseFromString(svg, "image/svg+xml");
    return Array.from(
      tile.querySelectorAll("text"),
      (node) => node.textContent,
    );
  }, markup);
  assert.deepEqual(labels, [operator]);
}

async function verifyVideoWatermark() {
  const videoBytes = await recordVideoFixture(page);
  await verifyDirectUpload(page, {
    uploadID: "browser-upload-video",
    file: {
      name: "预览验收视频.mp4",
      mimeType: "video/mp4",
      buffer: videoBytes,
    },
  });
  const files = "**/api/v1/files/*/download*";
  const videoURL = "**/qa-video-preview.mp4";
  await page.route(files, (route) =>
    route.fulfill({
      json: {
        code: 0,
        data: {
          name: "预览验收视频.mp4",
          media_type: "video/mp4",
          storage: "tos",
          url: `${base}/qa-video-preview.mp4`,
          preview_state: "ready",
          poster_url:
            "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jQa0AAAAASUVORK5CYII=",
        },
      },
    }),
  );
  await page.route(videoURL, (route) =>
    route.fulfill({ body: videoBytes, contentType: "video/mp4" }),
  );
  try {
    await poolVideoPreview();
  } finally {
    await page.unroute(videoURL);
    await page.unroute(files);
  }
}

async function poolVideoPreview() {
  const cover = page
    .locator(".marketing-content-row")
    .filter({ hasText: "指派撤回验收任务" })
    .locator("[hx-preserve]");
  const stable = await cover.elementHandle();
  assert.ok(stable);
  await page.evaluate(() => document.activeElement?.blur());
  await page.waitForResponse(
    (r) =>
      new URL(r.url()).pathname === "/tasks" && r.request().method() === "GET",
    { timeout: 16000 },
  );
  await page.waitForTimeout(350);
  assert.ok(
    await stable.evaluate(
      (el) => el.isConnected && document.getElementById(el.id) === el,
    ),
    "轮询须保留当前素材封面节点",
  );
  await page
    .locator(".marketing-content-row")
    .filter({ hasText: "指派撤回验收任务" })
    .getByRole("button", { name: "预览附件 1" })
    .click();
  const dialog = page.getByRole("dialog", { name: "附件预览" });
  const video = dialog.getByLabel("预览验收视频.mp4");
  await video.waitFor();
  await verifyPageWatermark(dialog, null);
  await verifyPageWatermark(page.locator("body"), null);
  assert.ok(await video.evaluate((element) => element.controls));
  await video.evaluate(async (element) => {
    element.muted = true;
    await element.play();
  });
  await screenshot("video-preview", dialog);
  await dialog.getByRole("button", { name: "全屏播放" }).click();
  await dialog.getByRole("button", { name: "退出全屏" }).waitFor();
  assert.ok(
    await video.evaluate((element) =>
      document.fullscreenElement.contains(element),
    ),
  );
  await verifyPageWatermark(dialog, null);
  await dialog.getByRole("button", { name: "退出全屏" }).click();
  await dialog.getByRole("button", { name: "全屏播放" }).waitFor();
  await dialog.getByRole("button", { name: /^关\s*闭$/ }).click();
  await dialog.waitFor({ state: "hidden" });
  await verifyPageWatermark(page.locator("body"), username);
}

try {
  await page.goto(`${base}/tasks`);
  await page.getByRole("heading", { name: "欢迎回来" }).waitFor();
  await verifyPageWatermark(page.locator("body"), null);
  assert.equal(
    await page.getByRole("button", { name: "上传营销内容" }).count(),
    0,
  );
  await page.getByLabel("用户名").fill(username);
  await page.getByLabel("密码", { exact: true }).fill("invalid-password");
  await page.getByRole("button", { name: "显示密码" }).click();
  assert.equal(await page.locator("#password").getAttribute("type"), "text");
  await page.getByRole("button", { name: "隐藏密码" }).click();
  const invalidLogin = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/login" &&
      response.status() === 401,
  );
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await invalidLogin;
  await verifyPageWatermark(page.locator("body"), null);
  await page.locator("#login-form [role=alert]").waitFor();
  assert.equal(await page.locator("#password").inputValue(), "");
  await login(username, password);
  await verifyCreatorRewards(page, base, screenshot);
  await page.goto(base + "/tasks");
  await page.getByRole("heading", { name: tasks, exact: true }).waitFor();
  await verifyPageWatermark(page.locator("body"), username);
  await page.locator(".marketing-content-row").first().waitFor();

  const marketingGroup = page.locator(".sidebar details").filter({
    has: page.locator('ul[aria-label="营销分发"]'),
  });
  const summary = marketingGroup.locator("summary");
  const totalBadge = summary.locator(".nav-pending");
  const reviewsBadge = marketingGroup.locator(
    'a[href="/reviews"] .nav-pending',
  );
  assert.equal(await totalBadge.isVisible(), true);
  assert.equal(await reviewsBadge.isVisible(), true);
  assert.equal(await reviewsBadge.textContent(), "4");
  assert.equal(
    await marketingGroup.locator('a[href="/users"] .nav-pending').textContent(),
    "1",
  );
  assert.equal(await totalBadge.textContent(), "5");
  assert.equal(await marketingGroup.locator("a .nav-pending").count(), 2);
  for (const badge of [totalBadge, reviewsBadge]) {
    assert.equal(
      await badge.evaluate((el) => getComputedStyle(el).backgroundColor),
      "rgb(232, 83, 107)",
    );
  }
  await summary.click();
  assert.equal(await totalBadge.isVisible(), true);
  assert.equal(await reviewsBadge.isVisible(), false);
  const pendingRoute = "**/api/v1/navigation/pending";
  await page.route(pendingRoute, async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.data["/creative/works"] = 2;
    await route.fulfill({ response, json });
  });
  const creativeBadges = page.locator('a[href="/creative/works"] .nav-pending');
  await totalBadge.filter({ hasText: /^7$/ }).waitFor({ timeout: 4000 });
  assert.deepEqual(await creativeBadges.allTextContents(), ["2", "2"]);
  assert.equal(await summary.evaluate((el) => el.parentElement.open), false);
  await page.unroute(pendingRoute);
  await totalBadge.filter({ hasText: /^5$/ }).waitFor({ timeout: 4000 });
  assert.equal(await creativeBadges.count(), 0);
  await summary.click();
  assert.equal(await totalBadge.isVisible(), true);
  assert.equal(await reviewsBadge.isVisible(), true);

  const enrollment = await context.newPage();
  try {
    const pageRequest = "**/users?**";
    await enrollment.goto(`${base}/users`);
    await enrollment.getByRole("columnheader", { name: "抖音号" }).waitFor();
    await enrollment.route(pageRequest, (route) => route.abort("failed"));
    await enrollment.getByRole("button", { name: "刷新" }).click();
    const loadError = enrollment
      .getByRole("alert")
      .filter({ hasText: "网络连接失败" });
    await loadError.waitFor({ timeout: 10000 });
    await enrollment.unroute(pageRequest);
    const beforeRecovery = await enrollment
      .locator("#admin-workspace")
      .elementHandle();
    await enrollment.getByRole("button", { name: "刷新" }).click();
    await beforeRecovery.waitForElementState("hidden");
    await enrollment
      .locator("#admin-workspace.htmx-settling")
      .waitFor({ state: "hidden" });
    await loadError.waitFor({ state: "hidden" });
    await enrollment.getByRole("columnheader", { name: "抖音号" }).waitFor();
    await enrollment
      .getByLabel("新标签", { exact: true })
      .fill("浏览器验收标签");
    await enrollment.getByRole("button", { name: "＋ 添加" }).click();
    await enrollment.getByText("#浏览器验收标签", { exact: true }).waitFor();
    const tagFilter = enrollment.getByLabel("按标签筛选", { exact: true });
    await tagFilter.fill("浏览器验收标签");
    await tagFilter.press("Tab");
    await enrollment.getByText("没有符合筛选条件的报名").waitFor();
    await enrollment
      .locator("#admin-workspace.htmx-settling")
      .waitFor({ state: "hidden" });
    await enrollment.getByRole("link", { name: "清除标签筛选" }).click();
    await enrollment
      .getByRole("button", { name: "— · 13800009003", exact: true })
      .waitFor();
    await verifyEnrollment(enrollment, screenshot);
  } finally {
    await enrollment.close();
  }

  await totalBadge.filter({ hasText: /^4$/ }).waitFor({ timeout: 4000 });
  assert.equal(
    await marketingGroup.locator('a[href="/users"] .nav-pending').count(),
    0,
  );

  const cookie = (await page.context().cookies()).find(
    ({ name }) => name === "btyx_admin_web",
  );
  assert.ok(cookie?.httpOnly && cookie.sameSite === "Strict");
  assert.equal(
    await page.evaluate(() => sessionStorage.getItem("btyx-admin-session")),
    null,
  );
  const initial = await page.evaluate(() => ({
    sidebar: document.querySelector(".sidebar").getBoundingClientRect().width,
    color: getComputedStyle(document.querySelector(".sidebar")).backgroundColor,
    active: getComputedStyle(document.querySelector(".ant-menu-item-selected"))
      .backgroundColor,
    padding: getComputedStyle(document.querySelector(".workspace-content"))
      .padding,
    button: document
      .querySelector(".marketing-toolbar .ant-btn")
      .getBoundingClientRect().height,
  }));
  assert.deepEqual(initial, {
    sidebar: 210,
    color: "rgb(45, 38, 84)",
    active: "rgb(139, 130, 190)",
    padding: "22px 28px",
    button: 35,
  });
  await screenshot("tasks-desktop");
  const marketing = page.getByRole("list", { name: "营销分发" });
  assert.deepEqual(await marketing.locator(".nav-label").allTextContents(), [
    "分发任务",
    "创作任务",
    "创作作品审核",
    "分发员报名审核",
    "分发员管理",
    "发布链接审核",
    "分发结算",
    "财务劳务报表",
    "数据统计",
    "提现记录",
    "创作者激励管理",
    "营销设置",
  ]);
  assert.deepEqual(
    (await page.locator(".sidebar summary").allTextContents()).map((text) =>
      text.replace(/[\d\s]/g, ""),
    ),
    ["营销分发", "报名审核", "通用管理"],
  );
  assert.equal(await page.locator(".workspace-nav [aria-disabled]").count(), 0);
  for (const [alias, path] of [
    ["mkt-people", "/users/manage"],
    ["realname", "/admin/realname"],
    ["mktapps", "/users"],
  ]) {
    await page.goto(`${base}/#/admin/${alias}`);
    await page.waitForURL(`${base}${path}`);
  }
  await page.goto(base);
  await page.waitForURL(`${base}/tasks`);
  await page.getByRole("heading", { name: tasks, exact: true }).waitFor();

  const poolViewport = page.viewportSize();
  await page.setViewportSize({ width: 600, height: 800 });
  const scrollArea = page.locator(
    "#marketing-pool-results .marketing-table-scroll",
  );
  const offset = await scrollArea.evaluate((area) => {
    document.activeElement?.blur();
    area.scrollLeft = area.scrollWidth;
    return area.scrollLeft;
  });
  assert.ok(offset > 0);
  const pool = await scrollArea.elementHandle();
  await page.waitForTimeout(10500);
  assert.ok(await pool.evaluate((area) => area.isConnected));
  assert.equal(await scrollArea.evaluate((area) => area.scrollLeft), offset);
  await scrollArea.evaluate((area) => {
    area.scrollLeft = 0;
  });
  await page.waitForFunction((old) => !old.isConnected, pool, {
    timeout: 15000,
  });
  await page.setViewportSize(poolViewport);
  await visit("营销设置", "营销分发 · 营销设置");
  assert.equal(
    await page.getByText("项目编号缩写", { exact: true }).count(),
    0,
  );
  await verifyStatistics(page, base, screenshot);
  await page.goto(base + "/tasks?dialog=new");
  const distributionEditor = page.getByRole("dialog", { name: /新建任务/ });
  const recipients = distributionEditor.locator("[data-recipient-picker]");
  await recipients.locator("summary").click();
  const dyOnly = recipients.getByRole("checkbox", { name: /9002/ });
  assert.equal(await dyOnly.isDisabled(), true);
  await distributionEditor.getByRole("radio", { name: "只发抖音" }).check();
  await recipients.locator("summary").click();
  assert.equal(await dyOnly.isEnabled(), true);
  await dyOnly.check();
  await distributionEditor
    .getByRole("radio", { name: "抖音 + 小红书" })
    .check();
  assert.equal(await recipients.locator("ol input[name=user_id]").count(), 0);
  await recipients
    .getByRole("status")
    .filter({ hasText: /已移除.*9002/ })
    .waitFor();
  await distributionEditor.getByRole("radio", { name: "只发抖音" }).check();
  await recipients.locator("summary").click();
  const options = recipients.locator("[data-recipient-option]:enabled");
  const firstTwo = [options.nth(1), options.nth(0)];
  const selection = [];
  for (const option of firstTwo) {
    selection.push(await option.getAttribute("value"));
    await option.check();
  }
  assert.deepEqual(
    await recipients
      .locator("ol input[name=user_id]")
      .evaluateAll((nodes) => nodes.map((node) => node.value)),
    selection,
  );
  const materialNumbers = recipients.getByRole("spinbutton", {
    name: "素材序号",
  });
  await materialNumbers.nth(0).fill("2");
  await materialNumbers.nth(1).fill("1");
  assert.equal(await materialNumbers.nth(0).inputValue(), "2");
  await screenshot("distribution-recipient-order", distributionEditor);
  await recipients
    .getByRole("button", { name: /^移除 / })
    .first()
    .click();
  assert.equal(await recipients.locator("ol input[name=user_id]").count(), 1);
  await recipients.locator("summary").click();
  await distributionEditor.getByRole("button", { name: "选择项目" }).click();
  await distributionEditor.getByRole("button", { name: "新增并选用" }).click();
  await distributionEditor.getByText("请输入项目名称").waitFor();
  await distributionEditor.getByPlaceholder("新项目名称").fill("跨任务项目");
  await distributionEditor.getByRole("button", { name: "新增并选用" }).click();
  await distributionEditor
    .locator('input[name="project"][value="跨任务项目"]')
    .waitFor({ state: "attached" });
  await page.goto(base + "/creative/tasks");
  await page.getByRole("button", { name: "＋ 新建创作任务" }).click();
  const creativeEditor = page.getByRole("dialog", { name: "新建创作任务" });
  await creativeEditor.getByRole("button", { name: "选择项目" }).click();
  await creativeEditor
    .getByRole("button", { name: "跨任务项目", exact: true })
    .click();
  assert.equal(
    await creativeEditor.locator('input[name="project"]').inputValue(),
    "跨任务项目",
  );
  await creativeEditor
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await visit("营销设置", "营销分发 · 营销设置");
  const marketingPolicyForm = page.locator(
    'form[action="/distribution/settings/marketing"]',
  );
  await page.getByRole("link", { name: "管理创作任务上架 / 下架" }).waitFor();
  const settingsViewport = page.viewportSize();
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 1000 : 844 });
    await expectNoOverflow();
    const toggle = marketingPolicyForm.getByLabel("开启派单");
    const bounds = await toggle.boundingBox();
    assert.ok(
      bounds.width <= 48 && bounds.height <= 28,
      "派单开关应为紧凑控件",
    );
    const link = page.getByRole("link", {
      name: "管理创作任务上架 / 下架",
    });
    const linkBounds = await link.boundingBox();
    assert.ok(linkBounds.x >= 0 && linkBounds.x + linkBounds.width <= width);
    if (width === 390) await screenshot("settings-mobile");
  }
  await page.setViewportSize(settingsViewport);
  await screenshot("1126-settings");
  const rewards = page.locator("#reward-settings");
  assert.equal(
    await rewards.locator('[name="hot0_type"]').inputValue(),
    "physical",
  );
  assert.equal(
    await rewards.getByLabel("首次报名通过（元）").inputValue(),
    "1.00",
  );
  await rewards.scrollIntoViewIfNeeded();
  await screenshot("reward-policy", rewards);
  await page.setViewportSize({ width: 390, height: 844 });
  await expectNoOverflow();
  await screenshot("reward-policy-mobile", rewards);
  await page.setViewportSize(settingsViewport);
  const mixedClaims = page.getByRole("checkbox", {
    name: /允许同一发布账号同日领取分发和创作任务/,
  });
  assert.equal(await mixedClaims.isChecked(), true);
  await mixedClaims.uncheck();
  const dispatchSwitch = marketingPolicyForm.getByLabel("开启派单");
  const wasOnline = await dispatchSwitch.isChecked();
  await dispatchSwitch.focus();
  await page.keyboard.press("Space");
  assert.equal(await dispatchSwitch.isChecked(), !wasOnline);
  await page.keyboard.press("Space");
  await marketingPolicyForm.getByLabel("每个平台单价（元）").fill("8.15");
  const dailyLimit = marketingPolicyForm.locator("[name=daily_limit]");
  await dailyLimit.fill("0");
  await marketingPolicyForm
    .getByRole("button", { name: "保存营销设置" })
    .click();
  assert.ok(
    await dailyLimit.evaluate(
      (input) =>
        input.validity.rangeUnderflow && input === document.activeElement,
    ),
  );
  await marketingPolicyForm.locator("[name=daily_limit]").fill("2");
  const write = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/distribution/settings/marketing" &&
      response.request().method() === "POST",
  );
  await marketingPolicyForm
    .getByRole("button", { name: "保存营销设置" })
    .click();
  const wrote = await write;
  assert.ok(wrote.status() >= 200 && wrote.status() < 400);
  assert.equal(wrote.request().headers().authorization, undefined);
  assert.ok(new URLSearchParams(wrote.request().postData()).get("csrf"));
  await page.reload();
  assert.equal(await mixedClaims.isChecked(), false);
  await mixedClaims.check();
  await marketingPolicyForm
    .getByRole("button", { name: "保存营销设置" })
    .click();
  await page.reload();
  assert.equal(await mixedClaims.isChecked(), true);
  const openHistory = marketingPolicyForm.getByRole("button", {
    name: "修改记录",
  });
  await openHistory.click();
  const settingsHistory = page.getByRole("dialog", { name: "修改记录" });
  await settingsHistory.getByText("单价修改记录", { exact: true }).click();
  await settingsHistory
    .locator("details")
    .getByText(/¥8\.15/)
    .waitFor();
  await settingsHistory.getByRole("button", { name: "关闭" }).click();
  await openHistory.click();
  await page.keyboard.press("Escape");
  await settingsHistory.waitFor({ state: "hidden" });
  const timing = page.locator("[data-distribution-settings]");
  await timing.getByLabel("首次提交发布链接").selectOption("end_of_day");
  assert.equal(await timing.getByLabel("发布链接时限").isVisible(), false);
  await timing.getByLabel("首次提交发布链接").selectOption("fixed_duration");
  await timing.getByLabel("发布链接时限").fill("13.5");
  await timing.getByRole("button", { name: "保存分发设置" }).click();
  await page.getByText("分发设置已保存").waitFor();
  assert.equal(await timing.getByLabel("发布链接时限").inputValue(), "13.5");
  await visit("创作任务", "营销分发 · 创作任务");
  await verifyCreativeTasks(page, screenshot, file);
  await visit("创作作品审核", "营销分发 · 创作作品审核");
  await page.getByText("暂无创作作品", { exact: true }).waitFor();
  for (const [menu, title] of destinations.slice(1)) {
    await visit(menu, title);
    await expectNoOverflow();
  }
  await visit("分发结算", "营销分发 · 分发结算");
  await page.locator(".settlement-week").first().waitFor();
  assert.equal(
    await page.locator(".settlement-page").getByText("导出劳务报表").count(),
    0,
  );
  await visit("财务劳务报表", "每周应付劳务报表");
  const laborFilter = page.getByRole("button", { name: "查询" });
  const field = page.getByRole("searchbox", { name: "项目或任务编号" });
  const fieldBox = await field.boundingBox();
  const queryBox = await laborFilter.boundingBox();
  assert.ok(
    queryBox.x - fieldBox.x - fieldBox.width < 32,
    "查询按钮应紧邻筛选条件",
  );
  await page.getByLabel("选择周内日期").fill("2026-11-16");
  await laborFilter.click();
  const laborTable = page.getByRole("region", { name: "劳务报表明细" });
  await laborTable.getByText("本周暂无符合条件的记录").waitFor();
  await page.setViewportSize({ width: 1920, height: 900 });
  const emptyRegion = await laborTable.boundingBox();
  const lastHeader = await laborTable
    .getByRole("columnheader")
    .last()
    .boundingBox();
  const emptyCell = await laborTable.getByRole("cell").boundingBox();
  assert.ok(
    Math.abs(
      lastHeader.x + lastHeader.width - emptyRegion.x - emptyRegion.width,
    ) <= 1 && Math.abs(emptyCell.width - emptyRegion.width) <= 1,
    "宽屏空表的末列表头和空状态行都应铺到工作区右侧",
  );
  await screenshot("labor-report-empty-1920");
  await page.setViewportSize({ width: 390, height: 900 });
  assert.ok(
    await laborTable.evaluate(
      (el) =>
        el.scrollWidth > el.clientWidth &&
        document.documentElement.scrollWidth <= innerWidth,
    ),
    "窄屏空表应在表格内滚动",
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByLabel("选择周内日期").fill("2026-11-23");
  await laborFilter.click();
  const workLink = laborTable.getByRole("link").first();
  await workLink.waitFor();
  const href = await workLink.getAttribute("href");
  assert.match(href, /^https:\/\//);
  await page
    .context()
    .route(href, (route) => route.fulfill({ status: 200, body: "Test work" }));
  const [linkedWork] = await Promise.all([
    page.waitForEvent("popup"),
    workLink.click(),
  ]);
  await linkedWork.waitForURL(href);
  await linkedWork.close();
  await page.context().unroute(href);
  assert.ok((await laborTable.locator("tbody td").count()) > 10);
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    const workspaceBox = await page.getByRole("main").boundingBox();
    const tableBox = await laborTable.boundingBox();
    assert.ok(
      Math.abs(tableBox.x - workspaceBox.x) <= 1 &&
        Math.abs(tableBox.width - workspaceBox.width) <= 1,
      `劳务报表明细应横向铺满 ${width}px 视口下的工作区`,
    );
    assert.ok(
      await laborTable.evaluate((el) => {
        el.scrollLeft = el.scrollWidth;
        return (
          el.scrollLeft > 0 &&
          document.documentElement.scrollWidth <= innerWidth
        );
      }),
    );
    await laborTable.evaluate((el) => {
      el.scrollLeft = 0;
    });
    await screenshot("labor-report-" + width);
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  const [laborDownload] = await Promise.all([
    page.waitForEvent("download"),
    page.getByRole("link", { name: "下载 Excel" }).click(),
  ]);
  assert.match(laborDownload.suggestedFilename(), /每周应付劳务报表.*\.xlsx$/u);
  const laborWorkbook = await fs.readFile(await laborDownload.path());
  assert.equal(laborWorkbook.subarray(0, 2).toString(), "PK");
  assert.ok(laborWorkbook.includes(Buffer.from("xl/worksheets/sheet1.xml")));
  assert.ok(
    laborWorkbook.includes(Buffer.from("xl/worksheets/_rels/sheet1.xml.rels")),
    "下载的财务工作簿应保留作品超链接",
  );
  await fs.writeFile(
    path.join(screenshotDirectory, "htmx-labor-report.xlsx"),
    laborWorkbook,
  );
  await verifyIdentityRecords(page, base, screenshot, expectNoOverflow);
  await visit("运营账号");
  await page.getByRole("button", { name: "新建运营账号" }).click();
  const newOperator = page.getByRole("dialog", { name: "新建运营账号" });
  await newOperator.waitFor();
  const pageGroup = newOperator.getByRole("group", { name: "页面权限" });
  const endpointGroup = newOperator.getByRole("group", { name: "接口权限" });
  for (const group of [pageGroup, endpointGroup]) {
    const all = group.getByRole("checkbox", { name: "全选", exact: true });
    const choices = group.locator("input:is([name=pages],[name=endpoints])");
    assert.ok((await choices.count()) > 1);
    await all.check();
    assert.equal(
      await choices.count(),
      await group
        .locator("input:is([name=pages],[name=endpoints]):checked")
        .count(),
    );
    assert.equal(
      await newOperator
        .locator("input:is([name=pages],[name=endpoints]):checked")
        .count(),
      await choices.count(),
    );
    await choices.first().uncheck();
    assert.equal(await all.evaluate((input) => input.indeterminate), true);
    await all.check();
    await all.uncheck();
    assert.equal(
      await group
        .locator("input:is([name=pages],[name=endpoints]):checked")
        .count(),
      0,
    );
    assert.equal(
      await newOperator
        .locator("input:is([name=pages],[name=endpoints]):checked")
        .count(),
      0,
    );
  }
  const endpointChoices = endpointGroup.locator('input[name="endpoints"]');
  const desktopViewport = page.viewportSize();
  for (const viewport of [desktopViewport, { width: 390, height: 844 }]) {
    await page.setViewportSize(viewport);
    assert.equal(await endpointGroup.getByRole("button").count(), 0);
    const readable = await endpointChoices.evaluateAll((inputs) =>
      inputs.every((input) => {
        const name = document.getElementById(
          input.getAttribute("aria-labelledby"),
        );
        const key = document.getElementById(
          input.getAttribute("aria-describedby"),
        );
        return (
          name &&
          key &&
          key.textContent === input.value &&
          key.getBoundingClientRect().height > 0 &&
          key.getBoundingClientRect().top >= name.getBoundingClientRect().bottom
        );
      }),
    );
    assert.equal(readable, true);
    assert.equal(
      await endpointGroup.evaluate(
        (group) => group.scrollWidth <= group.clientWidth,
      ),
      true,
    );
  }
  await page.setViewportSize(desktopViewport);
  await newOperator.getByLabel("用户名").fill(reviewer);
  await newOperator.getByLabel("初始密码").fill(password);
  const allPages = pageGroup.getByRole("checkbox", {
    name: "全选",
    exact: true,
  });
  await allPages.check();
  await newOperator.getByRole("button", { name: "保存" }).click();
  await newOperator.getByRole("alert").waitFor();
  assert.equal(await allPages.isChecked(), true);
  await allPages.uncheck();
  await newOperator.getByLabel("用户名").fill("browser-new-operator");
  await newOperator.getByLabel("初始密码").fill(password);
  await newOperator
    .getByRole("checkbox", { name: "实名认证记录", exact: true })
    .check();
  await newOperator
    .locator('input[value="GET /identity-verifications"]')
    .check();
  await newOperator.getByRole("button", { name: "保存" }).click();
  await page.getByText("运营账号已创建").waitFor();
  const newOperatorRow = page
    .getByRole("row")
    .filter({ hasText: "browser-new-operator" });
  await newOperatorRow.getByRole("button", { name: "编辑账号" }).click();
  const editOperator = page.getByRole("dialog", {
    name: "编辑运营账号 · browser-new-operator",
  });
  await editOperator.waitFor();
  for (const all of await editOperator
    .getByRole("checkbox", { name: "全选", exact: true })
    .all()) {
    assert.equal(await all.evaluate((input) => input.indeterminate), true);
  }
  assert.equal(
    await editOperator
      .getByRole("checkbox", { name: "实名认证记录", exact: true })
      .isChecked(),
    true,
  );
  for (const all of await editOperator
    .getByRole("checkbox", { name: "全选", exact: true })
    .all()) {
    await all.check();
  }
  await editOperator.getByRole("button", { name: "保存" }).click();
  await newOperatorRow
    .getByRole("cell", { name: "全部", exact: true })
    .nth(1)
    .waitFor();
  const accounts = (
    await (await page.request.get(base + "/api/v1/operators")).json()
  ).data;
  const fullAccount = accounts.find(
    (account) => account.username === "browser-new-operator",
  );
  assert.equal(fullAccount.all_pages, true);
  assert.equal(fullAccount.all_endpoints, true);
  assert.equal(fullAccount.super_admin, false);
  await newOperatorRow.getByRole("button", { name: "编辑账号" }).click();
  await editOperator.waitFor();
  await editOperator.getByRole("switch", { name: "停用账号" }).check();
  await editOperator.getByRole("button", { name: "保存" }).click();
  await newOperatorRow.getByText("已停用").waitFor();
  await page.goto(`${base}/contents`);
  await page.getByRole("heading", { name: "素材库", exact: true }).waitFor();
  await visit("操作审计");
  await verifyDateTimePicker(page, screenshot);
  const marketingEdits = page.getByText("修改营销分发设置", { exact: true });
  await marketingEdits.nth(1).waitFor();
  const auditTable = page.getByRole("region", { name: "操作审计表格" });
  await auditTable.getByText("更新运营账号", { exact: true }).first().waitFor();
  assert.deepEqual(
    await auditTable.getByRole("columnheader").allTextContents(),
    ["操作", "操作人", "平台", "接口结果", "原因 / 备注", "关联编号", "时间"],
  );
  await page.getByLabel("操作人名字").fill(username);
  await page.getByLabel("平台", { exact: true }).selectOption("admin");
  const endpointFilter = page.getByLabel("接口", { exact: true });
  await endpointFilter.selectOption("POST /operators");
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await page.waitForURL(
    (url) => url.searchParams.get("endpoint") === "POST /operators",
  );
  await auditTable
    .getByRole("cell", { name: /失败 HTTP [45]\d\d/ })
    .first()
    .waitFor();
  await auditTable
    .getByRole("cell", { name: /成功 HTTP [23]\d\d/ })
    .first()
    .waitFor();
  await endpointFilter.selectOption("POST /operators/:id");
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await page.waitForURL(
    (url) => url.searchParams.get("endpoint") === "POST /operators/:id",
  );
  const auditRows = auditTable.locator("tbody tr");
  await auditRows.first().getByText("更新运营账号").waitFor();
  for (const row of await auditRows.all()) {
    assert.equal(await row.locator("td").nth(1).innerText(), username);
    assert.equal(await row.locator("td").nth(2).innerText(), "管理后台");
  }
  await page.getByLabel("平台", { exact: true }).selectOption("miniapp");
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await auditTable.getByText("没有符合条件的审计记录").waitFor();
  await page.getByRole("link", { name: "重置", exact: true }).click();
  await marketingEdits.first().waitFor();
  assert.equal(await endpointFilter.inputValue(), "");
  await screenshot("audit-business-columns", auditTable);
  const auditViewport = page.viewportSize();
  await page.setViewportSize({ width: 390, height: 844 });
  await expectNoOverflow();
  await page.setViewportSize(auditViewport);
  await page.getByLabel("开始时间（北京时间）").fill("2099-01-01T00:00");
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await auditTable.getByText("没有符合条件的审计记录").waitFor();
  await page.getByLabel("结束时间（北京时间）").fill("2098-01-01T00:00");
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await page
    .getByRole("alert")
    .filter({ hasText: "结束时间不能早于开始时间" })
    .waitFor();
  await page.getByRole("link", { name: "重置", exact: true }).click();
  await marketingEdits.first().waitFor();
  await page.getByRole("link", { name: "下一页" }).click();
  await page.waitForURL(
    (url) => url.pathname === "/audits" && url.searchParams.get("page") === "2",
  );
  await expectNoOverflow();
  await visit("反馈与咨询");
  await page.goBack();
  await page.getByRole("heading", { name: "操作审计", exact: true }).waitFor();
  await page.goForward();
  await page
    .getByRole("heading", { name: "反馈与咨询", exact: true })
    .waitFor();
  const history = await page.evaluate(() =>
    sessionStorage.getItem("htmx-history-cache"),
  );
  assert.ok(history === null || history === "[]");

  await page.getByRole("link", { name: "查看 / 回复" }).click();
  const reply = page.getByRole("dialog", { name: "回复反馈" });
  const replyRoute = "**/feedback/*/reply?*";
  await page.route(replyRoute, (route) =>
    route.request().method() === "POST"
      ? route.abort("failed")
      : route.continue(),
  );
  await reply.getByLabel("回复内容").fill("断网时保留这段文字");
  await reply.getByRole("button", { name: "确定" }).click();
  await reply.getByText("网络连接失败，请检查网络后重试").waitFor();
  assert.equal(
    await reply.getByLabel("回复内容").inputValue(),
    "断网时保留这段文字",
  );
  await page.unroute(replyRoute);

  await reply.getByLabel("回复内容").fill("   ");
  await reply.getByRole("button", { name: "确定" }).click();
  await reply.getByText("回复内容不能为空").waitFor();
  await reply.getByLabel("回复内容").fill("已核实，验收回复。");
  await reply.getByRole("button", { name: "确定" }).click();
  await page.getByText("已回复，分发员可在小程序查看").waitFor();
  await page.getByRole("cell", { name: "已回复" }).waitFor();

  await visit("发布链接审核", reviews);
  const assignment = page
    .getByRole("row")
    .filter({ hasText: "双平台待审核任务" });
  await assignment
    .getByRole("button", { name: "审核链接", exact: true })
    .click();
  const rejection = page.getByRole("dialog", { name: "审核发布链接" });
  await rejection.getByLabel("发布平台").selectOption("dy:1");
  await rejection.getByRole("radio", { name: "不通过", exact: true }).check();
  await rejection.getByRole("button", { name: "提交审核结果" }).click();
  await rejection.getByText("驳回必须填写原因", { exact: true }).waitFor();
  await rejection.getByLabel("不通过原因").fill("抖音作品缺少指定话题");
  const reviewPost = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname.endsWith("/review"),
  );
  await rejection.getByRole("button", { name: "提交审核结果" }).click();
  const reviewed = await reviewPost;
  assert.equal(reviewed.status(), 200);
  const reviewedForm = new URLSearchParams(reviewed.request().postData());
  assert.deepEqual(reviewedForm.getAll("platforms"), ["dy:1"]);
  assert.equal(reviewedForm.get("decision"), "reject");
  assert.equal(reviewedForm.get("reason"), "抖音作品缺少指定话题");
  await rejection.waitFor({ state: "hidden" });

  {
    await visit("分发结算", "营销分发 · 分发结算");
    await verifySettlementCategories(page);
    const settlementPage = page.locator(".settlement-page");
    assert.equal(
      await settlementPage.getByText(/每周一结算上周的任务/).count(),
      0,
    );
    assert.equal(
      await settlementPage.getByText(/周一结算前核对链接可见性/).count(),
      0,
    );
    assert.equal(
      await settlementPage.getByText("营销单价", { exact: true }).count(),
      0,
    );
    const monthPicker = page.getByRole("button", { name: /选择结算月份/ });
    const monthPanel = page.getByRole("dialog", { name: "选择结算月份" });
    await monthPicker.press("Enter");
    await monthPanel.getByText("2026 年", { exact: true }).waitFor();
    assert.equal(
      await monthPanel
        .getByRole("button", { name: "12 月", exact: true })
        .isEnabled(),
      false,
    );
    await monthPanel.getByRole("button", { name: "上一年" }).click();
    await monthPanel.getByText("2025 年", { exact: true }).waitFor();
    await monthPanel.getByRole("button", { name: "下一年" }).click();
    await monthPanel.getByText("2026 年", { exact: true }).waitFor();
    await screenshot("settlement-month-picker");
    await page.keyboard.press("Escape");
    await monthPanel.waitFor({ state: "hidden" });
    assert.ok(
      await monthPicker.evaluate((button) => document.activeElement === button),
    );
    await monthPicker.click();
    await monthPanel.getByRole("button", { name: "9 月", exact: true }).click();
    await monthPanel.waitFor({ state: "hidden" });
    await page.getByText("9 月已入账", { exact: true }).waitFor();
    assert.match(await monthPicker.innerText(), /2026 年 9 月/);
    await page.getByRole("button", { name: "2026 年 10 月" }).click();
    const emptyWeek = page.getByText("这周没有要结算的").first();
    await emptyWeek.waitFor();
    await page.getByRole("button", { name: "2026 年 11 月" }).click();
    await page.getByText("¥20.50", { exact: true }).waitFor();
    const week = page
      .locator("section")
      .filter({
        has: page.getByRole("heading", { name: /11\/16.*11\/22/ }),
      })
      .last();
    assert.equal(await week.getByText(/等截图，晚交顺延/).count(), 0);
    await page.getByRole("button", { name: "刷新", exact: true }).click();
    await page.waitForFunction(
      () => !document.querySelector(".htmx-request, .htmx-settling"),
    );
    await screenshot("settlement-overview");
    await week.getByRole("button", { name: /^结算验收分发员 · / }).click();
    const person = page.getByRole("dialog", { name: "分发员详情" });
    await person.getByText("创作者", { exact: true }).waitFor();
    await screenshot("settlement-distributor", person);
    await person.getByRole("button", { name: "关闭" }).click();

    await week.getByRole("button", { name: "看明细" }).click();
    const detail = page.getByRole("dialog", { name: /结算明细/ });
    await detail.getByRole("cell", { name: "结算验收任务" }).first().waitFor();
    assert.equal(
      await detail.getByText("截图没交", { exact: true }).count(),
      0,
    );
    const workLink = detail.getByRole("link", { name: /v\.douyin\.com/ });
    assert.equal(await workLink.getAttribute("target"), "_blank");
    await page
      .context()
      .route("https://v.douyin.com/test-work/", async (route) =>
        route.fulfill({ body: "Local browser QA for the external work link" }),
      );
    const popupPromise = page.waitForEvent("popup");
    await workLink.click();
    const workPopup = await popupPromise;
    await workPopup.waitForURL("https://v.douyin.com/test-work/");
    await workPopup.close();
    await page
      .context()
      .grantPermissions(["clipboard-read", "clipboard-write"]);
    await detail.getByRole("button", { name: "复制" }).first().click();
    assert.equal(
      await page.evaluate(() => navigator.clipboard.readText()),
      "https://v.douyin.com/test-work/",
    );
    await verifyPageWatermark(detail, username);
    await screenshot("settlement-details", detail);
    await detail.getByRole("button", { name: "看截图" }).click();
    const playback = page.getByRole("dialog", { name: "抖音播放量截图" });
    const playbackImage = playback.getByRole("img", { name: "抖音播放量截图" });
    await playbackImage.waitFor();
    assert.equal(
      await playbackImage.evaluate((image) => image.naturalWidth),
      1,
    );
    await verifyPageWatermark(playback, null);
    await verifyPageWatermark(detail, null);
    await screenshot("settlement-playback", playback);
    await playback.getByRole("button", { name: "放大截图" }).click();
    await playback.getByRole("button", { name: "缩小截图" }).click();
    await playback.getByRole("button", { name: "关闭截图" }).click();
    await playback.waitFor({ state: "hidden" });
    await detail.getByText("和上面金额一致", { exact: false }).waitFor();
    await detail.getByRole("button", { name: "关闭", exact: true }).click();
    await week.getByRole("button", { name: /核对无误，确认入账/ }).click();
    const settlement = page.getByRole("dialog", { name: "确认入账" });
    await settlement.getByText(/2 条结算明细/).waitFor();
    await screenshot("settlement-confirm", settlement);
    await settlement.getByRole("button", { name: "取消" }).click();
    await settlement.waitFor({ state: "hidden" });
    await week.getByRole("button", { name: /核对无误，确认入账/ }).click();
    const settlementPost = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === "/settlements",
    );
    await settlement
      .getByRole("button", { name: "确认入账", exact: true })
      .click();
    const credited = await settlementPost;
    assert.equal(credited.status(), 200);
    assert.ok(credited.request().headers()["idempotency-key"]);
    await settlement.waitFor({ state: "hidden" });
    await week.getByText("已入账", { exact: true }).first().waitFor();
    const download = page.waitForEvent("download");
    await week.getByRole("link", { name: "导出入账明细（Excel）" }).click();
    const workbook = await download;
    assert.match(workbook.suggestedFilename(), /\.xlsx$/);
    const workbookPath = path.join(screenshotDirectory, "settlement-qc.xlsx");
    await workbook.saveAs(workbookPath);
    assert.equal(
      (await fs.readFile(workbookPath)).subarray(0, 2).toString(),
      "PK",
    );
    await screenshot("settlement-posted");

    await page
      .locator(".ant-message-notice")
      .last()
      .waitFor({ state: "hidden" });
    await page.setViewportSize({ width: 390, height: 844 });
    await monthPicker.click();
    await monthPanel.waitFor();
    await page.waitForFunction(() =>
      Boolean(document.activeElement?.closest(".month-picker-panel")),
    );
    await expectNoOverflow();
    const monthBounds = await monthPanel.boundingBox();
    assert.ok(
      monthBounds &&
        monthBounds.x >= 0 &&
        monthBounds.x + monthBounds.width <= 390 &&
        monthBounds.y >= 0 &&
        monthBounds.y + monthBounds.height <= 844,
    );
    await screenshot("settlement-month-picker-mobile");
    await page.getByRole("heading", { name: "营销分发 · 分发结算" }).click();
    await monthPanel.waitFor({ state: "hidden" });
    const tableScroll = week.locator(".settlement-scroll");
    assert.ok(
      await tableScroll.evaluate(
        (table) => table.scrollWidth > table.clientWidth,
      ),
    );
    assert.equal(
      await page.evaluate(() => document.documentElement.scrollWidth),
      390,
    );
    await screenshot("settlement-mobile");
    await week.getByRole("button", { name: "看明细" }).click();
    await detail.getByRole("button", { name: "关闭", exact: true }).waitFor();
    await screenshot("settlement-mobile-details", detail);
    await detail.getByRole("button", { name: "关闭", exact: true }).click();
    await page.setViewportSize({ width: 1440, height: 1000 });

    await page.getByRole("link", { name: "看提现记录 ›" }).click();
    await page.waitForURL("**/withdrawals?month=2026-11");
    await page
      .getByRole("heading", { name: "提现记录", exact: true })
      .waitFor();
    await page.getByText("当前月份 2026-11", { exact: false }).waitFor();
    await page.getByRole("cell", { name: "¥20.50" }).waitFor();
    await page.getByRole("link", { name: "刷新结果" }).click();
    await page.locator("#withdrawal-results").waitFor();
  }
  await visit("余额流水");
  const credit = page
    .getByRole("row")
    .filter({
      has: page.getByRole("cell", { name: "结算入账", exact: true }),
    })
    .first();
  await credit.getByRole("button", { name: "关联调整", exact: true }).click();
  const adjustment = page.getByRole("dialog", { name: "创建关联调整" });
  await adjustment.getByLabel(/调整金额/).fill("1.25");
  await adjustment.getByLabel("调整原因").fill("验收调整");
  await adjustment.getByRole("button", { name: "确定" }).click();
  await page.getByText("已创建关联调整流水").waitFor();
  await page.getByRole("cell", { name: "验收调整" }).waitFor();

  const assignTitle = "指派撤回验收任务";
  await verifyDirectUpload(page, {
    uploadID: file,
    transferStatus: 503,
    saveTitle: assignTitle,
  });
  await verifyVideoWatermark();
  const poolRow = page
    .locator(".marketing-content-row")
    .filter({ hasText: assignTitle });
  await poolRow.getByRole("button", { name: "修改", exact: true }).click();
  const editContent = page.getByRole("dialog", { name: "修改营销内容" });
  await editContent
    .getByRole("button", { name: "预览附件 1" })
    .locator("img")
    .evaluate((image) => image.decode());
  assert.equal(
    await editContent.getByLabel("任务标题").inputValue(),
    assignTitle,
  );
  await editContent.getByLabel("分发语").fill("浏览器验收的新版本分发语");
  await editContent.getByRole("button", { name: "保存修改" }).click();
  await page.getByText("已保存修改", { exact: true }).waitFor();
  await poolRow.getByRole("button", { name: "详情", exact: true }).click();
  const detailContent = page.getByRole("dialog", { name: /指派撤回验收任务/ });
  await detailContent.getByText("浏览器验收的新版本分发语").waitFor();
  assert.deepEqual(
    await detailContent.locator("footer button").allTextContents(),
    ["关闭"],
  );
  await detailContent
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  await poolRow.getByRole("button", { name: "手动指派" }).click();
  const dispatch = page.getByRole("dialog", {
    name: `手动指派 · ${assignTitle}`,
  });
  await dispatch.getByText("选择分发员", { exact: true }).click();
  await dispatch.getByRole("searchbox", { name: "搜索分发员" }).fill("9001");
  const branch = dispatch.getByRole("button", {
    name: "— · 13800009001",
    exact: true,
  });
  const reasonLayout = await branch.evaluate((button) => {
    const reason = button.parentElement.querySelector("[data-reason]");
    const original = reason.textContent;
    reason.textContent = "抖音账号今日名额已满、小红书账号今日名额已满";
    const below =
      reason.getBoundingClientRect().top >=
      button.getBoundingClientRect().bottom;
    reason.textContent = original;
    return below;
  });
  assert.ok(reasonLayout, "名额说明应独占一行，给姓名和手机号留出完整宽度");
  await branch.click();
  assert.equal(await branch.getAttribute("aria-expanded"), "true");
  const tree = dispatch.locator(".recipient-menu");
  const secondAccount = tree
    .getByRole("group", { name: "抖音号" })
    .getByRole("radio", { name: /qc-douyin-2/ });
  const bindingID = await secondAccount.getAttribute("value");
  await secondAccount.check();
  assert.equal(
    await dispatch
      .getByRole("checkbox", { name: "— · 13800009001" })
      .isChecked(),
    true,
  );
  assert.equal(
    await dispatch
      .locator("[data-recipient-order] input[name='user_id']")
      .count(),
    1,
  );
  const xhsAccount = tree
    .getByRole("group", { name: "小红书号" })
    .getByRole("radio", { name: /qc-xhs-1/ });
  assert.equal(await xhsAccount.isChecked(), true);
  await screenshot("assignment-account-tree", dispatch);
  await branch.click();
  assert.equal(await secondAccount.isVisible(), false);
  await dispatch
    .locator("[data-recipient-order]")
    .getByText(/qc-douyin-2.*qc-xhs-1/)
    .waitFor();
  await dispatch.getByText("选择分发员", { exact: true }).click();
  const assignmentRequest = page.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      /\/tasks\/[^/]+\/assign$/.test(new URL(request.url()).pathname),
    { timeout: 8000 },
  );
  await Promise.all([
    assignmentRequest,
    dispatch.getByRole("button", { name: "确认指派" }).click(),
  ]);
  const submitted = new URLSearchParams((await assignmentRequest).postData());
  assert.equal(
    submitted.get("account_" + submitted.get("user_id") + "_dy"),
    bindingID,
  );
  await page.getByText("已指派，已计入所选发布账号的今日名额").waitFor();

  await visit("发布链接审核", reviews);
  const creditedTask = page.getByRole("button", {
    name: "结算验收任务",
    exact: true,
  });
  await creditedTask.click();
  const creditedDrawer = page.getByRole("dialog", { name: "结算验收任务" });
  await creditedDrawer.getByRole("button", { name: "查看播放量截图" }).click();
  const reviewedScreenshot = page.getByRole("dialog", {
    name: "抖音播放量截图",
  });
  await reviewedScreenshot.waitFor();
  await verifyPageWatermark(reviewedScreenshot, null);
  await reviewedScreenshot.getByRole("button", { name: "关闭截图" }).click();
  await reviewedScreenshot.waitFor({ state: "hidden" });
  await creditedDrawer.locator(".ant-drawer-close").click();
  await creditedDrawer.waitFor({ state: "hidden" });
  await page.getByRole("button", { name: assignTitle, exact: true }).click();
  await page.getByRole("button", { name: "撤回指派", exact: true }).click();
  const revoke = page.getByRole("dialog", { name: "撤回这次指派？" });
  await revoke.getByLabel("撤回原因").fill("验收撤回并释放名额");
  await revoke.getByRole("button", { name: "确定" }).click();
  await page.getByText("已撤回，内容与当天名额已释放").waitFor();
  await revoke.waitFor({ state: "hidden" });
  const revokedAssignment = page.getByRole("dialog", { name: assignTitle });
  await revokedAssignment.locator(".ant-drawer-close").click();
  await revokedAssignment.waitFor({ state: "hidden" });

  async function selectReviewFilter(label, value) {
    const trigger = page.getByRole("button", {
      name: "筛选" + label,
      exact: true,
    });
    await trigger.click();
    const panel = page.getByRole("dialog", { name: "筛选" + label });
    await panel.getByRole("button", { name: "选择筛选值" }).click();
    await panel
      .locator('input[type="checkbox"][value="' + value + '"]')
      .check();
    await panel.getByRole("button", { name: "应用" }).click();
    await panel.waitFor({ state: "hidden" });
  }
  await selectReviewFilter("发布平台", "xhs");
  await page.waitForURL((url) => url.searchParams.get("platform") === "xhs");
  await page.reload();
  const reviewFilters = page.getByRole("region", { name: "当前筛选" });
  await reviewFilters.getByRole("button", { name: /小红书/ }).waitFor();
  await selectReviewFilter("状态", "result:pending");
  await page.waitForURL(
    (url) => url.searchParams.get("status") === "result:pending",
  );
  await reviewFilters.getByRole("button", { name: /待审核/ }).waitFor();
  const refreshReviews = page.waitForResponse((response) => {
    const url = new URL(response.url());
    return (
      response.request().method() === "GET" &&
      url.pathname === "/reviews" &&
      url.searchParams.get("platform") === "xhs" &&
      url.searchParams.get("status") === "result:pending"
    );
  });
  await page.getByRole("link", { name: "刷新", exact: true }).click();
  assert.equal((await refreshReviews).status(), 200);
  await page.goto(new URL("/reviews?platform=xhs", base).href);
  const approvalRow = page
    .getByRole("row")
    .filter({ hasText: "双平台通过验收任务" });
  await approvalRow.waitFor();
  const links = await approvalRow
    .locator(".publish-review-link a")
    .evaluateAll((anchors) => anchors.map((anchor) => anchor.href));
  assert.ok(links.some((url) => new URL(url).hostname === "v.douyin.com"));
  assert.ok(links.some((url) => new URL(url).hostname === "xhslink.cn"));
  const approve = approvalRow.getByRole("button", {
    name: "审核链接",
    exact: true,
  });
  const approval = page.getByRole("dialog", { name: "审核发布链接" });
  await approve.click();
  assert.equal(await approval.getByLabel("发布平台").inputValue(), "");
  assert.equal(
    await approval.locator("input[name=decision]:checked").count(),
    0,
  );
  await screenshot("review-approval", approval);
  await approval.getByRole("button", { name: "取消" }).click();
  await approval.waitFor({ state: "hidden" });
  const approvalTitle = "双平台通过验收任务";
  await approvalRow.getByRole("button", { name: approvalTitle }).click();
  const approvalDrawer = page.getByRole("dialog", { name: approvalTitle });
  await approvalDrawer
    .getByRole("button", { name: "审核链接", exact: true })
    .first()
    .click();
  const firstPlatform = await approval.getByLabel("发布平台").inputValue();
  assert.ok(["dy:1", "xhs:1"].includes(firstPlatform));
  await approval.getByRole("radio", { name: "通过", exact: true }).check();
  await approval.getByRole("button", { name: "提交审核结果" }).click();
  await approval.waitFor({ state: "hidden" });
  await approvalDrawer.locator(".ant-drawer-close").click();
  await approvalDrawer.waitFor({ state: "hidden" });
  await approve.click();
  assert.equal(
    await approval.getByLabel("发布平台").inputValue(),
    firstPlatform === "dy:1" ? "xhs:1" : "dy:1",
  );
  await approval.getByRole("radio", { name: "通过", exact: true }).check();
  await approval.getByRole("button", { name: "提交审核结果" }).click();
  await approval.waitFor({ state: "hidden" });
  await approvalRow.getByText("待结算", { exact: true }).waitFor();

  await visit("分发任务", tasks);
  await poolRow.getByRole("button", { name: "手动指派" }).waitFor();

  await visit("分发员管理", "营销分发 · 分发员管理");
  const member = page.getByRole("row").filter({ hasText: "— · 13800009001" });
  const searchMember = page.getByRole("searchbox", { name: "搜索分发员" });
  await searchMember.fill("— · 13800009001");
  await page.waitForURL(
    (url) => url.searchParams.get("q") === "— · 13800009001",
  );
  assert.equal(await page.locator(".distributor-table tbody tr").count(), 1);
  await page.getByRole("button", { name: "清除", exact: true }).click();
  await page.waitForURL((url) => !url.searchParams.get("q"));
  await member.waitFor();
  await member
    .getByRole("button", { name: "— · 13800009001", exact: true })
    .click();
  const profile = page.getByRole("dialog", { name: "分发员详情" });
  const taskTypes = profile.getByRole("radiogroup", { name: "任务类型" });
  assert.ok(
    await taskTypes.getByRole("radio", { name: /分发任务/ }).isChecked(),
  );
  await taskTypes.getByRole("radio", { name: /创作任务/ }).check();
  assert.ok(await profile.locator(".applicant-creative").isVisible());
  assert.ok(await profile.locator(".applicant-distribution").isHidden());
  await taskTypes.getByRole("radio", { name: /分发任务/ }).check();
  await screenshot("distributor-detail", profile);
  const profileViewport = page.viewportSize();
  await page.setViewportSize({ width: 390, height: 740 });
  assert.equal(await profile.getByText("账号管理", { exact: true }).count(), 0);
  assert.equal(
    await profile
      .getByRole("button", { name: "核验并绑定", includeHidden: true })
      .count(),
    0,
  );
  await profile.getByText("当前协议", { exact: true }).waitFor();
  assert.ok(
    await profile.evaluate((node) => node.scrollWidth <= node.clientWidth),
  );
  await page.setViewportSize(profileViewport);
  await page
    .getByRole("dialog", { name: "分发员详情" })
    .getByRole("button", { name: "拉黑", exact: true })
    .click();
  const block = page.getByRole("dialog", { name: "拉黑 — · 13800009001" });
  await block.getByRole("button", { name: "确认拉黑" }).click();
  await block.getByText("请填写拉黑原因").waitFor();
  await block.getByLabel("拉黑原因").fill("验收暂停领取资格");
  await block.getByRole("button", { name: "确认拉黑" }).click();
  await block.waitFor({ state: "hidden" });
  await member.getByText("已拉黑", { exact: true }).waitFor();
  await member
    .getByRole("button", { name: "— · 13800009001", exact: true })
    .click();
  await page
    .getByRole("dialog", { name: "分发员详情" })
    .getByRole("button", { name: "取消拉黑", exact: true })
    .click();
  const unblock = page.getByRole("dialog", {
    name: "取消拉黑 — · 13800009001",
  });
  await unblock.getByRole("button", { name: "确认取消拉黑" }).click();
  await unblock.waitFor({ state: "hidden" });
  await member.getByText("正常", { exact: true }).waitFor();

  await visit("分发协议");
  await page.getByRole("button", { name: "发布新协议", exact: true }).click();
  const agreement = page.getByRole("dialog", { name: "发布新协议" });
  await agreement.getByLabel("协议标题").fill("新版验收协议");
  const editor = agreement.locator(".ql-editor");
  await editor.focus();
  await editor.evaluate((element) => {
    const clipboardData = new DataTransfer();
    clipboardData.setData(
      "text/html",
      '<h2>新版协议测试正文</h2><ol><li><strong style="color:red">正文</strong><u>重点</u></li></ol><img src="image.png">',
    );
    element.dispatchEvent(
      new ClipboardEvent("paste", {
        clipboardData,
        bubbles: true,
        cancelable: true,
      }),
    );
  });
  await agreement.getByText("预览小程序排版", { exact: true }).click();
  const agreementPreview = agreement.locator(
    ".agreement-preview .agreement-content",
  );
  await agreementPreview
    .getByRole("heading", { name: "新版协议测试正文" })
    .waitFor();
  assert.equal(
    await agreementPreview.locator("ol > li > strong").textContent(),
    "正文",
  );
  assert.equal(
    await agreementPreview.locator("ol > li > u").textContent(),
    "重点",
  );
  assert.equal(await agreementPreview.locator("[style], img").count(), 0);
  await agreement.getByRole("button", { name: "确定" }).click();
  await page.getByText("新协议已发布").waitFor();
  await page.getByRole("cell", { name: "新版验收协议" }).waitFor();

  await visit("提现记录");
  const refresh = page.waitForResponse(
    (response) =>
      response.request().headers()["hx-target"] === "withdrawal-results",
  );
  await page.getByRole("link", { name: "刷新结果" }).click();
  assert.equal((await refresh).status(), 200);
  await page.getByRole("columnheader", { name: "处理状态" }).waitFor();

  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 780 });
    assert.equal(await page.locator(".sidebar").isVisible(), false);
    for (const [menu, title] of destinations) {
      await visit(menu, title, true);
      await expectNoOverflow();
    }
    await visit("分发任务", tasks, true);
    await screenshot(`tasks-${width}`);
    await page
      .getByRole("button", { name: "上传营销内容", exact: true })
      .click();
    const upload = page.getByRole("dialog");
    await upload.getByLabel("任务标题", { exact: true }).waitFor();
    const footer = upload.locator(".ant-modal-footer");
    assert.ok(
      await footer.evaluate(
        (element) => element.getBoundingClientRect().bottom <= innerHeight,
      ),
    );
    await screenshot(`upload-${width}`, upload);
    await upload.getByRole("button", { name: "取消", exact: true }).click();
    await upload.waitFor({ state: "hidden" });
    await visit("反馈与咨询", "反馈与咨询", true);
    await page.getByRole("link", { name: "查看 / 回复" }).click();
    await reply.waitFor();
    await expectNoOverflow();
    assert.ok(
      await reply
        .locator("footer")
        .evaluate(
          (element) => element.getBoundingClientRect().bottom <= innerHeight,
        ),
    );
    await screenshot(`feedback-${width}`);
    await page.keyboard.press("Escape");
    await reply.waitFor({ state: "hidden" });
  }

  await visit("营销设置", "营销分发 · 营销设置", true);
  await page.setViewportSize({ width: 1440, height: 1000 });
  const scheduleForm = page.locator("[data-distribution-settings]");
  const frequency = scheduleForm.getByLabel("结算方式");
  const monthDay = scheduleForm.locator('[name="settlement_month_day"]');
  const wait = scheduleForm.locator('[name="settlement_delay_minutes"]');
  const clock = scheduleForm.locator('[name="settlement_clock"]');
  const cutoff = scheduleForm.locator('[name="playback_cutoff_clock"]');
  const deferral = scheduleForm.locator('[name="playback_deferral_periods"]');
  assert.equal(await frequency.inputValue(), "weekly");
  await frequency.selectOption("daily");
  await clock.waitFor();
  assert.equal(await monthDay.isVisible(), false);
  await frequency.selectOption("after_delay");
  await wait.waitFor();
  assert.equal(await cutoff.isVisible(), false);
  await frequency.selectOption("monthly");
  await monthDay.fill("31");
  await clock.fill("16:30");
  assert.equal(await cutoff.count(), 0);
  assert.equal(await deferral.count(), 0);
  await scheduleForm.getByRole("button", { name: "保存分发设置" }).click();
  await page
    .getByRole("status")
    .filter({ hasText: "分发设置已保存" })
    .waitFor();
  await page.reload();
  assert.equal(await frequency.inputValue(), "monthly");
  assert.equal(await monthDay.inputValue(), "31");
  assert.equal(await clock.inputValue(), "16:30");
  assert.equal(await frequency.inputValue(), "monthly");
  await screenshot("distribution-settings");
  await page.setViewportSize({ width: 320, height: 780 });
  await expectNoOverflow();
  await screenshot("distribution-settings-mobile");

  await visit("反馈与咨询", "反馈与咨询", true);
  await page.getByRole("button", { name: "打开导航菜单" }).click();
  await page.getByRole("button", { name: "退出", exact: true }).click();
  await page.getByRole("heading", { name: "欢迎回来" }).waitFor();
  assert.equal(
    await page
      .context()
      .cookies()
      .then((cookies) => cookies.some(({ name }) => name === "btyx_admin_web")),
    false,
  );
  await screenshot("login-320");
  await page.goBack().catch(() => {});
  await page.getByRole("heading", { name: "欢迎回来" }).waitFor();

  await login(reviewer, password);
  assert.equal(
    (await page.request.get(base + "/creator-rewards")).status(),
    403,
  );
  await page.getByRole("heading", { name: "反馈与咨询" }).waitFor();
  await visit("分发任务", tasks, true);
  await page.getByRole("heading", { name: tasks, exact: true }).waitFor();
  await page.locator(".marketing-content-row").first().waitFor();
  assert.equal(
    await page.getByRole("button", { name: "上传营销内容" }).count(),
    0,
  );
  assert.equal(
    await page.getByRole("button", { name: "手动指派", exact: true }).count(),
    0,
  );
  assert.equal(
    await page.getByRole("button", { name: "保存失效规则" }).count(),
    0,
  );
  await visit("反馈与咨询", "反馈与咨询", true);
  await page.getByRole("heading", { name: "反馈与咨询" }).waitFor();
  assert.equal(
    await page.locator('.server-menu a[href="/operators"]').count(),
    0,
  );
  await page.getByRole("link", { name: "查看", exact: true }).click();
  await page.getByRole("dialog", { name: "反馈详情" }).waitFor();
  assert.equal(await page.getByLabel("回复内容").count(), 0);
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "打开导航菜单" }).click();
  assert.equal(await page.locator('.server-menu a[href="/audits"]').count(), 0);
  const unauthorized = await page.goto(`${base}/audits`);
  assert.equal(unauthorized.status(), 403);
  await page.getByRole("heading", { name: "无权读取此页面的数据" }).waitFor();
  for (const endpoint of ["weeks?month=2026-11", "export?through=2026-11-23"]) {
    const result = await page.request.get(
      `${base}/api/v1/settlements/${endpoint}`,
    );
    assert.equal(result.status(), 403);
  }

  assert.equal(
    (await page.goto(`${base}/distribution/settings`)).status(),
    403,
  );
  assert.equal(
    (await page.request.get(`${base}/api/v1/distribution/settings`)).status(),
    403,
  );

  await page.goto(base + "/feedback");
  const deniedProject = await page.request.post(
    base + "/api/v1/task-projects",
    {
      headers: {
        "X-CSRF-Token": await page
          .locator("#admin-workspace")
          .getAttribute("data-csrf"),
      },
      data: { name: "权限检查" },
    },
  );
  assert.equal(deniedProject.status(), 403);
  assert.equal(
    (
      await page.request.get(base + "/api/v1/reports/statistics/export")
    ).status(),
    403,
  );
  await page.getByRole("button", { name: "打开导航菜单" }).click();
  await page
    .getByRole("dialog", { name: "导航菜单" })
    .getByRole("link", { name: reviewer, exact: true })
    .click();
  await page.getByRole("heading", { name: "个人信息", exact: true }).waitFor();
  await expectNoOverflow();
  await page.goto(base + "/feedback");
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page
    .locator(".sidebar")
    .getByRole("link", { name: reviewer, exact: true })
    .click();
  await page.waitForURL("**/profile");
  await page.getByRole("heading", { name: "重置密码" }).waitFor();
  const newPassword = password + "-updated";
  async function changePassword(current, confirmation) {
    await page.getByLabel("当前密码").fill(current);
    await page.getByLabel("新密码", { exact: true }).fill(newPassword);
    await page.getByLabel("确认新密码").fill(confirmation);
    await page.getByRole("button", { name: "确认重置密码" }).click();
  }
  await changePassword(password, newPassword + "x");
  await page
    .getByRole("alert")
    .filter({ hasText: "两次输入的新密码不一致" })
    .waitFor();
  await changePassword(password, newPassword);
  await page.getByRole("status").filter({ hasText: "密码已更新" }).waitFor();
  await login(reviewer, newPassword);
  await page
    .locator(".sidebar")
    .getByRole("link", { name: reviewer, exact: true })
    .click();
  await page.getByRole("heading", { name: "个人信息", exact: true }).waitFor();
  await page.getByRole("heading", { name: "重置密码" }).waitFor();
  assert.deepEqual(browserErrors, []);
  console.log(
    "Edge QC passed: HTMX navigation and forms, business mutations, upload protocol, permissions, browser history, desktop and mobile layouts.",
  );
} catch (error) {
  await screenshot("failure").catch(() => {});
  console.error(
    `Browser verification failed at ${new URL(page.url()).pathname}`,
    browserErrors,
  );
  throw error;
} finally {
  await browser.close();
}
