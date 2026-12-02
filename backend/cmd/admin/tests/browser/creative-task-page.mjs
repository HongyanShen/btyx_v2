import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import path from "node:path";
import fs from "node:fs/promises";
import { verifyCreativeTasks } from "./verify-creative-tasks.mjs";
import { verifyCreativeDateTime } from "./verify-date-time-picker.mjs";

const directory = path.resolve(
  import.meta.dirname,
  "../../../../../artifacts/screenshots",
);
await fs.mkdir(directory, { recursive: true });
const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const context = await browser.newContext({
    locale: "zh-CN",
    timezoneId: "America/Los_Angeles",
    viewport: { width: 1440, height: 1000 },
  });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(process.env.BTYX_BROWSER_URL);
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.getByRole("link", { name: "创作任务", exact: true }).click();
  await page.getByText("暂无创作任务", { exact: true }).waitFor();
  await page.clock.setFixedTime(new Date("2026-11-30T16:05:00Z"));
  const screenshot = (name, locator = page) =>
    locator.screenshot({ path: path.join(directory, "htmx-" + name + ".png") });
  try {
    await verifyCreativeTasks(page, screenshot, process.env.BTYX_BROWSER_FILE);
    await verifyCreativeDateTime(page, screenshot);
    assert.deepEqual(errors, []);
  } catch (error) {
    await screenshot("creative-failure");
    throw error;
  }
} finally {
  await browser.close();
}
