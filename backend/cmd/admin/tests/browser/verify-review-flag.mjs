import assert from "node:assert/strict";
import { chromium } from "playwright-core";

const browser = await chromium.launch({ channel: "msedge" });
try {
  const page = await browser.newPage({
    viewport: { width: 1360, height: 900 },
  });
  page.setDefaultTimeout(5000);
  await page.goto(process.env.BTYX_BROWSER_URL + "/login");
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL((url) => url.pathname !== "/login");
  await page.goto(process.env.BTYX_BROWSER_URL + "/#/admin/mkt-works");
  const trigger = page.getByRole("button", { name: "违规 / 限流" });
  const dialog = page.getByRole("dialog", { name: "标记违规 / 限流" });
  await trigger.click();
  assert.ok(
    await dialog.getByRole("radio", { name: "违规", exact: true }).isChecked(),
  );
  assert.equal((await dialog.boundingBox()).width, 600);
  assert.equal(await dialog.getByText("重新派发一条").count(), 0);
  await dialog.getByText("限流", { exact: true }).click();
  await dialog.getByRole("radio", { name: /小红书/ }).check();
  await dialog.getByRole("radio", { name: "不予结算" }).check();
  await dialog.locator('button[type="submit"]').click();
  await dialog.getByText("请填写不予结算的理由", { exact: true }).waitFor();
  await dialog.locator('[name="reason"]').fill("发布内容被平台限流");
  await dialog.locator('button[type="submit"]').click();
  await dialog.waitFor({ state: "hidden" });
} finally {
  await browser.close();
}
