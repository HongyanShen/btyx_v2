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
  page.setDefaultNavigationTimeout(45000);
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
    const taskHeaders = ["任务编号", "项目名", "任务", "平台"];
    async function checkTaskHeaders(table) {
      const columns = await table.locator("thead tr th").allTextContents();
      assert.deepEqual(
        columns.slice(0, 4).map((text) => text.trim()),
        taskHeaders,
      );
    }
    await checkTaskHeaders(page.locator(".creative-tasks-table"));
    await verifyCreativeTasks(page, screenshot, process.env.BTYX_BROWSER_FILE);
    await verifyCreativeDateTime(page, screenshot);
    const taskTitle = "浏览器创作验收";
    const taskNumber = await page
      .getByRole("row")
      .filter({ hasText: taskTitle })
      .locator(".creative-code")
      .innerText();
    await page.goto(process.env.BTYX_BROWSER_URL + "/reports/statistics");
    await page
      .getByRole("combobox", { name: "项目", exact: true })
      .selectOption("后会有期");
    const filter = page.getByRole("combobox", { name: "任务", exact: true });
    await filter.selectOption({ label: taskTitle + " · " + taskNumber });
    await page.getByRole("button", { name: "查询" }).click();
    assert.equal(await filter.inputValue(), taskNumber);
    await page.goto(process.env.BTYX_BROWSER_URL + "/tasks");
    await checkTaskHeaders(page.locator(".marketing-pool-table"));
    const group = page.getByRole("button", {
      name: /批量视频折叠验收.*共 2 条/,
    });
    const first = page.getByText("第一条视频文案", { exact: true });
    const second = page.getByText("第二条视频文案", { exact: true });
    assert.equal(await group.getAttribute("aria-expanded"), "false");
    assert.equal(await first.isVisible(), false);
    await group.click();
    await second.waitFor();
    const batchCells = page
      .locator(".marketing-content-row:visible")
      .filter({ hasText: "第二条视频文案" })
      .locator("td");
    assert.match(await batchCells.nth(0).innerText(), /\S+-\S+/);
    assert.equal(
      (await batchCells.nth(1).innerText()).trim(),
      "批量视频验收项目",
    );
    assert.match(await batchCells.nth(2).innerText(), /批量视频折叠验收/);
    assert.match(await batchCells.nth(3).innerText(), /抖音|小红书/);
    const actions = page.locator(".marketing-row-actions").first();
    for (const width of [1440, 1024, 375, 320]) {
      await page.setViewportSize({ width, height: 850 });
      await actions.scrollIntoViewIfNeeded();
      const buttons = await actions.getByRole("button").evaluateAll((items) =>
        items.map((item) => {
          const bounds = item.getBoundingClientRect();
          const label = document.createRange();
          label.selectNodeContents(item.querySelector("span") || item);
          const cell = item.closest("td").getBoundingClientRect();
          return {
            text: item.textContent.trim(),
            lines: label.getClientRects().length,
            top: bounds.top,
            height: bounds.height,
            inside: bounds.left >= cell.left && bounds.right <= cell.right + 1,
          };
        }),
      );
      assert.deepEqual(
        buttons.map((button) => button.text),
        ["手动指派", "下架", "修改", "详情"],
      );
      await screenshot("distribution-actions-" + width, actions);
      assert.ok(
        buttons.every(
          (button) =>
            button.lines === 1 &&
            button.inside &&
            button.top === buttons[0].top &&
            button.height === buttons[0].height,
        ),
        width +
          "px 操作按钮应在单元格内等高单行显示：" +
          JSON.stringify(buttons),
      );
      assert.ok(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth + 1,
        ),
      );
    }
    await page.setViewportSize({ width: 1440, height: 1000 });
    assert.ok((await first.boundingBox()).y < (await second.boundingBox()).y);
    await page.locator("h2").click();
    const table = await page.locator(".marketing-pool-table").elementHandle();
    await page.waitForResponse(
      (res) =>
        new URL(res.url()).pathname.endsWith("/navigation/pending") &&
        res.status() === 200,
      { timeout: 20000 },
    );
    assert.ok(await table.evaluate((el) => el.isConnected));
    await second.waitFor();
    assert.equal(await group.getAttribute("aria-expanded"), "true");
    await group.click();
    await second.waitFor({ state: "hidden" });
    for (const width of [1440, 375]) {
      await page.setViewportSize({ width, height: 850 });
      assert.ok(
        (await page.locator(".marketing-pool-table thead").boundingBox())
          .height <= 64,
      );
      await screenshot("feedback-pool-" + width);
      await page
        .getByRole("button", { name: "上传营销内容", exact: true })
        .click();
      const editor = page.getByRole("dialog", { name: "新建任务 · 营销分发" });
      await editor.getByRole("radio", { name: "图文", exact: true }).check();
      await editor.getByRole("button", { name: "＋ 添加图文" }).click();
      await editor.locator("[name=caption_mode]").selectOption("each");
      const captions = editor.getByRole("textbox", { name: "图文发布文案" });
      assert.equal(await captions.count(), 2);
      await captions.nth(1).fill("第二条独立文案");
      await screenshot("feedback-image-editor-" + width, editor);
      const dimensions = await editor.evaluate((el) => ({
        width: el.clientWidth,
        scroll: el.scrollWidth,
        overflow: [...el.querySelectorAll("*")]
          .filter(
            (node) =>
              node.getBoundingClientRect().right >
              el.getBoundingClientRect().right + 1,
          )
          .map((node) => node.tagName + "." + node.className)
          .slice(0, 8),
      }));
      assert.ok(
        dimensions.scroll <= dimensions.width + 1,
        JSON.stringify(dimensions),
      );
      assert.ok(
        await editor.getByRole("button", { name: "上传到内容池" }).isVisible(),
      );
      await editor.getByRole("button", { name: "移除此条图文" }).click();
      assert.equal(await captions.count(), 1);
      await page.goto(process.env.BTYX_BROWSER_URL + "/settlements");
      const stats = page.locator(".settlement-kpis > div");
      assert.equal(await stats.count(), 3);
      assert.ok(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth + 1,
        ),
      );
      const refreshed = page.waitForResponse(
        (res) =>
          res.request().headers()["hx-target"] === "workspace-content" &&
          res.status() === 200,
      );
      await refreshed;
      await page.waitForFunction(
        () => !document.querySelector(".htmx-request, .htmx-settling"),
      );
      assert.equal(
        await page.locator("#admin-workspace #workspace-content").count(),
        1,
      );
      assert.equal(await stats.count(), 3);
      await screenshot("feedback-settlement-" + width);
      await page.goto(process.env.BTYX_BROWSER_URL + "/tasks");
    }
    assert.deepEqual(errors, []);
  } catch (error) {
    await screenshot("creative-failure");
    throw error;
  }
} finally {
  await browser.close();
}
