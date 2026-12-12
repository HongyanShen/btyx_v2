import assert from "node:assert/strict";
import path from "node:path";
import { chromium } from "playwright-core";
import { verifyCreativeDateTime } from "./verify-date-time-picker.mjs";
const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const page = await browser.newPage({
    viewport: { width: 1280, height: 900 },
    locale: "zh-CN",
    timezoneId: "America/Los_Angeles",
  });
  page.setDefaultTimeout(10000);
  const nativeDialogs = [];
  page.on("dialog", async (dialog) => {
    nativeDialogs.push(dialog.type());
    await dialog.dismiss();
  });
  const base = process.env.BTYX_ADMIN_URL;
  await page.goto(base);
  await page.getByLabel("用户名").fill(process.env.BOOTSTRAP_ADMIN_USERNAME);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BOOTSTRAP_ADMIN_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL("**/tasks");
  await page.goto(base + "/creative/tasks");
  await page.clock.setFixedTime(new Date("2026-11-30T16:05:00Z"));
  await verifyCreativeDateTime(page);
  const task = page
    .getByRole("row")
    .filter({ hasText: "双平台创作 · 点赞核实验收" });
  const code = await task.locator(".creative-code").innerText();
  const people = task.getByRole("link", { name: /领取人执行详情/ });
  await people.click();
  const roster = page.getByRole("dialog", {
    name: /双平台创作 · 点赞核实验收 · 已领 1 份/,
  });
  await roster.getByText("名单测试 · 13800009001", { exact: true }).waitFor();
  await roster.getByText("抖音：qc-douyin-1").waitFor();
  await roster.getByText("小红书：qc-xhs-1").waitFor();
  await roster.getByRole("cell", { name: "待兑奖", exact: true }).waitFor();
  await roster.screenshot({
    path: path.resolve(
      import.meta.dirname,
      "../../../../../artifacts/screenshots/creative-participants.png",
    ),
  });
  await page.keyboard.press("Escape");
  await page.setViewportSize({ width: 390, height: 844 });
  await people.click();
  const scroll = roster.locator(".creative-roster-scroll");
  assert.ok(
    await scroll.evaluate((el) => {
      el.scrollLeft = el.scrollWidth;
      return (
        el.scrollLeft > 0 && document.documentElement.scrollWidth <= innerWidth
      );
    }),
  );
  await page.mouse.click(2, 2);
  await roster.waitFor({ state: "hidden" });
  await page.setViewportSize({ width: 1280, height: 900 });
  assert.match(code, /^[A-Z0-9]+-C-[0-9]{3,}$/);
  await page.goto(base + "/creative/works");
  await page.getByRole("link", { name: "已通过 2", exact: true }).click();
  const reviewed = page
    .getByRole("row")
    .filter({ hasText: "双平台创作 · 点赞核实验收" });
  const published = reviewed
    .getByRole("cell")
    .filter({ hasText: "qc-douyin-1" });
  await published
    .getByRole("link", { name: "https://v.douyin.com/creativeQC/" })
    .waitFor();
  assert.equal(
    await published.getByRole("button", { name: "重新检测" }).count(),
    2,
  );
  const dyCheck = published
    .locator("div")
    .filter({ hasText: "qc-douyin-1" })
    .getByRole("button", { name: "重新检测" });
  const [checked] = await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().endsWith("/check") &&
        response.request().method() === "POST",
    ),
    dyCheck.click(),
  ]);
  assert.equal(checked.status(), 200, "重新检测返回 " + checked.status());
  await published
    .getByText(/作品可见/)
    .first()
    .waitFor()
    .catch(async (error) => {
      throw new Error("重新检测后显示：" + (await published.innerText()), {
        cause: error,
      });
    });
  await reviewed.getByRole("link", { name: "待核点赞" }).click();
  const feeOnly = page
    .locator("article")
    .filter({ hasText: "双平台创作 · 仅创作费" });
  await feeOnly.waitFor();
  assert.equal(
    await feeOnly.locator(".creative-platform").getByRole("link").count(),
    2,
  );
  for (const [platform, url] of [
    ["抖音", "https://v.douyin.com/creativeQC/"],
    ["小红书", "https://xhslink.cn/a/creativeQC"],
  ]) {
    const panel = feeOnly
      .locator(".creative-platform")
      .filter({ hasText: platform });
    assert.equal(await panel.getByRole("link").getAttribute("href"), url);
  }
  const unavailable = feeOnly.getByRole("button", { name: "核定点赞奖励" });
  assert.equal(await unavailable.isDisabled(), true);
  await unavailable.locator("..").hover();
  await feeOnly
    .getByRole("tooltip")
    .filter({ hasText: "此任务未设置点赞奖励档位" })
    .waitFor();
  const dy = feeOnly.locator(".creative-platform").filter({ hasText: "抖音" });
  const xhs = feeOnly
    .locator(".creative-platform")
    .filter({ hasText: "小红书" });
  await dy.getByLabel("点赞数").fill("0");
  await dy.getByRole("button", { name: "保存点赞数" }).click();
  await feeOnly
    .getByRole("status")
    .filter({ hasText: "抖音点赞数已保存" })
    .waitFor();
  await page.reload();
  assert.equal(await dy.getByLabel("点赞数").inputValue(), "0");
  assert.equal(await xhs.getByLabel("点赞数").inputValue(), "");
  await xhs.getByLabel("点赞数").fill("156");
  await xhs.getByRole("button", { name: "保存点赞数" }).click();
  await feeOnly
    .getByRole("status")
    .filter({ hasText: "小红书点赞数已保存" })
    .waitFor();
  await page.reload();
  assert.equal(await dy.getByLabel("点赞数").inputValue(), "0");
  assert.equal(await xhs.getByLabel("点赞数").inputValue(), "156");
  assert.equal(await unavailable.isDisabled(), true);
  const row = page
    .locator("article")
    .filter({ hasText: "双平台创作 · 点赞核实验收" });
  const panels = row.locator(".creative-platform");
  assert.ok(
    (await row.getByRole("heading").innerText()).startsWith(code + " · "),
  );
  for (const [index, count] of ["6800", "1200"].entries()) {
    const panel = panels.nth(index);
    const link = panel.getByRole("link", { name: /^https:/ });
    assert.equal(await link.getAttribute("target"), "_blank");
    assert.equal(
      await link.getAttribute("href"),
      ["https://v.douyin.com/creativeQC/", "https://xhslink.cn/a/creativeQC"][
        index
      ],
    );
    await panel.getByLabel("点赞数").fill(count);
  }
  const evidence = path.resolve(
    import.meta.dirname,
    "../../../../../artifacts/screenshots",
  );
  await page.screenshot({
    path: path.join(evidence, "1126-manual-review.png"),
  });
  await row.getByRole("button", { name: "核定点赞奖励" }).click();
  const award = page.getByRole("dialog", { name: "核定点赞奖励" });
  await award.getByText(/进入待结算/).waitFor();
  await page.route(
    "**/api/v1/creative/works/*/award",
    (route) =>
      route.fulfill({ status: 503, json: { msg: "提交失败，请重试" } }),
    { times: 1 },
  );
  await award.getByRole("button", { name: "确认核定" }).click();
  await award.getByRole("alert").filter({ hasText: "提交失败" }).waitFor();
  assert.equal(await panels.first().getByLabel("点赞数").inputValue(), "6800");
  await award.getByRole("button", { name: "确认核定" }).click();
  await row.waitFor({ state: "hidden" });
  await page.getByRole("link", { name: "已核奖励" }).click();
  await row.getByText("已核定 6800 赞").waitFor();
  await row.getByText("已核定 1200 赞").waitFor();
  await row.getByText(/点赞奖励.*266.00.*待结算/).waitFor();
  await page.screenshot({
    path: path.join(evidence, "1126-manual-review-result.png"),
  });
  await page.goto(base + "/settlements?month=2026-11&category=creative");
  await page
    .locator('.settlement-detail-trigger[href*="through=2026-11-23"]')
    .click();
  const earning = page.locator(".settlement-detail-table tbody tr").filter({
    hasText: "双平台创作 · 点赞核实验收",
  });
  await earning.first().waitFor();
  assert.equal(await earning.count(), 1);
  assert.match(await earning.innerText(), /266\.00/);
  assert.ok((await earning.innerText()).includes(code));
  for (const [platform, url] of [
    ["抖音", "https://v.douyin.com/creativeQC/"],
    ["小红书", "https://xhslink.cn/a/creativeQC"],
  ]) {
    const lines = page.locator(".settlement-detail-table tbody tr");
    const platformRow = lines.filter({
      has: page.getByRole("link", { name: url, exact: true }),
    });
    assert.match(await platformRow.first().innerText(), new RegExp(platform));
    const link = platformRow
      .first()
      .getByRole("link", { name: url, exact: true });
    assert.equal(await link.getAttribute("href"), url);
    assert.equal(await link.getAttribute("target"), "_blank");
    const copy = platformRow.first().getByRole("button", {
      name: "复制" + platform + "链接",
    });
    assert.equal(await copy.getAttribute("data-copy-text"), url);
  }
  assert.deepEqual(nativeDialogs, []);
} finally {
  await browser.close();
}
