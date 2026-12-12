import assert from "node:assert/strict";
import { chromium } from "playwright-core";

const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const page = await browser.newPage();
  const base = process.env.BTYX_BROWSER_URL;
  await page.goto(base + "/login");
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL((url) => url.pathname !== "/login");
  await page.goto(base + "/distribution/settings");
  const cap = page.getByLabel("单次提现限额（元）");
  assert.equal(await cap.inputValue(), "1000.00");
  await cap.fill("321.45");
  await page.getByRole("button", { name: "保存创作与通用设置" }).click();
  await page.waitForLoadState("load");
  assert.equal(await cap.inputValue(), "321.45");
  await page.reload();
  assert.equal(await cap.inputValue(), "321.45");
  const rewardForm = page.locator("#reward-settings");
  for (const key of ["hot", "quality", "volume"]) {
    await rewardForm
      .locator(`[name="${key}_description"]`)
      .fill("后台配置说明-" + key);
  }
  await rewardForm.getByRole("button", { name: "保存奖励规则" }).click();
  await page.waitForURL(
    (url) =>
      url.pathname === "/distribution/settings" &&
      url.hash === "#reward-settings",
  );
  await page.reload();
  for (const key of ["hot", "quality", "volume"]) {
    assert.equal(
      await rewardForm.locator(`[name="${key}_description"]`).inputValue(),
      "后台配置说明-" + key,
    );
  }
  await page.goto(base + "/settlements");
  const weekTables = page.locator(".settlement-week-table");
  const widths = await weekTables.evaluateAll((tables) =>
    tables.map((table) =>
      [...table.tHead.rows[0].cells].map(
        (cell) => cell.getBoundingClientRect().width,
      ),
    ),
  );
  assert.ok(widths.length > 1);
  for (const row of widths) assert.deepEqual(row, widths[0]);
  await page.getByRole("link", { name: "新增人工补发" }).click();
  const manual = page.getByRole("dialog", { name: "新增人工补发" });
  await manual.getByLabel("分发员").selectOption({ index: 1 });
  await manual.getByLabel("补发金额（元）").fill("2.50");
  await manual.getByLabel("补发理由").fill("补发三");
  await manual.getByRole("button", { name: "加入待入账" }).click();
  await manual.waitFor({ state: "hidden" });
  await page.getByRole("button", { name: /核对无误/ }).click();
  const form = page.getByRole("dialog", { name: "确认入账" });
  const rows = form.locator("[data-review-row]");
  await rows.nth(2).waitFor();
  assert.equal(await rows.locator("input:checked").count(), 3);
  const first = rows.filter({ hasText: "补发一" });
  await first.getByLabel("入账金额").fill("8.50");
  assert.equal(
    await first.getByLabel("调整或拒绝理由").evaluate((el) => el.required),
    true,
  );
  await first.getByLabel("调整或拒绝理由").fill("已核实实际金额");
  const second = rows.filter({ hasText: "补发二" });
  await second.getByLabel("明细操作").selectOption("reject");
  await second.getByLabel("调整或拒绝理由").fill("重复报送");
  await rows.filter({ hasText: "补发三" }).getByRole("checkbox").uncheck();
  assert.match(
    await form.locator("[data-review-summary]").innerText(),
    /入账 1 条，共 ¥8.50；拒绝 1 条；顺延 1 条/,
  );
  await form.getByRole("button", { name: "确认入账" }).click();
  await form.waitFor({ state: "hidden" });
  await page.getByRole("link", { name: "人工补发", exact: true }).click();
  await page
    .locator(".settlement-week")
    .filter({ hasText: "已入账" })
    .getByRole("button", { name: "看明细" })
    .first()
    .click();
  await page.getByText("拒绝入账 · 重复报送").first().waitFor();
} finally {
  await browser.close();
}
