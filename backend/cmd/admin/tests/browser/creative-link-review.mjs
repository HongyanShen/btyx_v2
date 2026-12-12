import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const page = await browser.newPage({
    viewport: { width: 600, height: 850 },
    locale: "zh-CN",
  });
  await page.goto(process.env.BTYX_BROWSER_URL + "/creative/works");
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL((url) => url.pathname !== "/login");
  await page.goto(process.env.BTYX_BROWSER_URL + "/creative/works");
  const row = page.getByRole("row").filter({ hasText: "小八好物" });
  const scroll = page.locator(".work-review-scroll");
  const old = await scroll.elementHandle();
  const offset = await scroll.evaluate((el) => {
    el.scrollLeft = el.scrollWidth;
    return el.scrollLeft;
  });
  assert.ok(offset > 0);
  await page.waitForTimeout(6500);
  assert.ok(await old.evaluate((el) => el.isConnected));
  assert.equal(await scroll.evaluate((el) => el.scrollLeft), offset);
  const open = row.getByRole("button", { name: "审核链接" });
  const modal = page.getByRole("dialog", { name: "审核发布链接" });
  await open.click();
  await modal.getByLabel("发布平台").selectOption("dy");
  await modal.getByRole("radio", { name: "通过", exact: true }).check();
  await modal.getByRole("button", { name: "提交审核结果" }).click();
  await row.getByText("链接已通过", { exact: true }).waitFor();
  await open.click();
  assert.equal(await modal.getByLabel("发布平台").inputValue(), "xhs");
  await modal.getByRole("radio", { name: "不通过", exact: true }).check();
  await modal.getByRole("button", { name: "提交审核结果" }).click();
  await modal.getByText("请填写不通过原因").waitFor();
  await modal.getByRole("textbox").fill("作品账号不一致");
  await modal.getByRole("button", { name: "提交审核结果" }).click();
  await page.getByRole("link", { name: "已驳回 2", exact: true }).click();
  await row.getByText("链接被驳回 · 作品账号不一致").waitFor();
  await row.getByText("链接已通过", { exact: true }).waitFor();
} finally {
  await browser.close();
}
