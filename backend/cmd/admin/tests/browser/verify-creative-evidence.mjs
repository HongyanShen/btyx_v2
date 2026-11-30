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
    .filter({ hasText: "双平台创作 · 点赞截图验收" });
  const code = await task.locator(".creative-code").innerText();
  assert.match(code, /^RW-[A-Za-z0-9]{4,}$/);
  await page.goto(base + "/creative/works");
  await page.getByRole("link", { name: "已通过 2", exact: true }).click();
  const reviewed = page
    .getByRole("row")
    .filter({ hasText: "双平台创作 · 点赞截图验收" });
  await reviewed.getByRole("link", { name: "待核点赞" }).click();
  const row = page
    .locator("article")
    .filter({ hasText: "双平台创作 · 点赞截图验收" });
  const panels = row.locator(".creative-platform");
  assert.ok(
    (await row.getByRole("heading").innerText()).startsWith(code + " · "),
  );
  for (const [index, count] of ["6800", "1200"].entries()) {
    const panel = panels.nth(index);
    await panel.getByRole("button", { name: "查看点赞截图" }).click();
    const preview = page.getByRole("dialog");
    await preview.getByRole("button", { name: "放大截图" }).waitFor();
    assert.equal(
      await preview.locator("img").evaluate((img) => img.naturalWidth),
      640,
    );
    await preview.getByRole("button", { name: "关闭截图" }).click();
    await panel.getByLabel("点赞数").fill(count);
  }
  const evidence = path.resolve(
    import.meta.dirname,
    "../../../../../artifacts/screenshots",
  );
  const returnedWork = page
    .locator("article")
    .filter({ has: page.getByRole("heading", { name: /截图退回验收/ }) });
  const platform = returnedWork
    .locator(".creative-platform")
    .filter({ hasText: "抖音" });
  const sendBack = platform.getByRole("button", { name: "退回截图" });
  await sendBack.click();
  const prompt = page.getByRole("dialog", { name: "退回点赞截图" });
  await prompt.getByText("截图退回验收 · 抖音", { exact: true }).waitFor();
  const accept = prompt.getByRole("button", { name: "确认退回" });
  await accept.click();
  await prompt
    .getByRole("alert")
    .filter({ hasText: "请填写退回原因" })
    .waitFor();
  const reason = prompt.getByLabel("退回原因");
  assert.ok(await reason.evaluate((el) => el === document.activeElement));
  await reason.fill("请补交能看清点赞数的完整截图");
  const returnRoute = "**/api/v1/creative/works/*/return";
  await page.route(
    returnRoute,
    (r) => r.fulfill({ status: 503, json: { msg: "提交失败，请重试" } }),
    { times: 1 },
  );
  await accept.click();
  await prompt.getByRole("alert").filter({ hasText: "提交失败" }).waitFor();
  assert.equal(await reason.inputValue(), "请补交能看清点赞数的完整截图");
  await prompt.screenshot({
    path: path.join(evidence, "creative-return-retry.png"),
  });
  await accept.click();
  await platform
    .getByText(/待补交截图.*请补交能看清点赞数的完整截图/)
    .waitFor();
  await page.getByRole("status").filter({ hasText: "截图已退回" }).waitFor();
  for (const [index, count] of ["6800", "1200"].entries())
    await panels.nth(index).getByLabel("点赞数").fill(count);
  await page.screenshot({
    path: path.join(evidence, "1126-manual-review.png"),
  });
  await row.getByRole("button", { name: "核定点赞奖励" }).click();
  const award = page.getByRole("dialog", { name: "核定点赞奖励" });
  await award.getByText(/进入待结算/).waitFor();
  await award.getByRole("button", { name: "确认核定" }).click();
  await row.waitFor({ state: "hidden" });
  await page.getByRole("link", { name: "已核奖励" }).click();
  await row.getByText("已核定 6800 赞").waitFor();
  await row.getByText("已核定 1200 赞").waitFor();
  await row.getByText(/点赞奖励.*266.00.*待结算/).waitFor();
  await page.screenshot({
    path: path.join(evidence, "1126-manual-review-result.png"),
  });
  assert.deepEqual(nativeDialogs, []);
} finally {
  await browser.close();
}
