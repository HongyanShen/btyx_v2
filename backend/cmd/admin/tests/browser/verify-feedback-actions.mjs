import assert from "node:assert/strict";
import path from "node:path";
import { chromium } from "playwright-core";

const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 900 },
  });
  const base = process.env.BTYX_BROWSER_URL;
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.goto(base);
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.getByRole("link", { name: "创作任务", exact: true }).click();
  const row = page.getByRole("row").filter({ hasText: "催办验收" });
  await row.locator('[hx-target="#creative-roster-slot"]').click();
  const dialog = page.getByRole("dialog", { name: /催办验收/ });
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 800 });
    await dialog.getByRole("button", { name: "催办" }).scrollIntoViewIfNeeded();
    assert.ok(
      await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
    );
    await dialog.screenshot({
      path: path.resolve(
        import.meta.dirname,
        "../../../../../artifacts/screenshots",
        "htmx-feedback-roster-" + width + ".png",
      ),
    });
  }
  await dialog.getByRole("button", { name: "催办" }).click();
  await dialog.getByText("已催办", { exact: true }).waitFor();
  await dialog.getByRole("button", { name: "关闭", exact: true }).click();
  await page.goto(base + "/tasks");
  page.on("dialog", (confirmation) => confirmation.accept());
  await page.getByRole("button", { name: /下架未领取（2）/ }).click();
  await page.getByText("已下架 2 条未领取内容", { exact: true }).waitFor();
  await page.getByRole("button", { name: /批量视频折叠验收.*共 2 条/ }).click();
  assert.equal(
    await page
      .locator(".marketing-content-row")
      .getByText("已下架", { exact: true })
      .count(),
    2,
  );
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
