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
  const claimed = dialog.getByRole("row").filter({ hasText: "已领取" });
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 800 });
    await claimed
      .getByRole("button", { name: "催办" })
      .scrollIntoViewIfNeeded();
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
  const approved = dialog.getByRole("row").filter({ hasText: "可以发布" });
  let sends = 0;
  page.on("request", (request) => {
    if (request.url().endsWith("/remind") && request.method() === "POST")
      sends++;
  });
  for (const participant of [claimed, approved]) {
    await participant.getByRole("button", { name: "催办" }).click();
    const reminder = page.getByRole("dialog", { name: "创作任务催办" });
    assert.equal(await reminder.locator("input:checked").count(), 1);
    await reminder.getByRole("button", { name: "预览文案" }).click();
    await reminder.getByRole("button", { name: "取消" }).click();
    await participant.getByRole("button", { name: "催办" }).click();
    await reminder.getByRole("radio", { name: "自定义提醒" }).check();
    await reminder.getByRole("button", { name: "预览文案" }).click();
    await reminder.getByText("请填写自定义提醒内容", { exact: true }).waitFor();
    await reminder.getByLabel("补充说明").fill("请留意本次任务进度");
    await reminder.getByRole("button", { name: "预览文案" }).click();
    await reminder
      .getByText("催办验收：请留意本次任务进度", { exact: true })
      .waitFor();
    await reminder.getByRole("button", { name: "返回修改" }).click();
    if (participant === approved) {
      await reminder.getByRole("radio", { name: "提交或补齐发布链接" }).check();
    }
    await reminder.getByRole("button", { name: "预览文案" }).click();
    if (participant === approved) {
      assert.equal(
        await reminder.locator("[data-reminder-body]").textContent(),
        "催办验收：请提交抖音的作品链接。\n补充说明：请留意本次任务进度",
      );
    }
    assert.equal(sends, participant === approved ? 1 : 0);
    await reminder.getByRole("button", { name: "确认发送" }).click();
    await participant.getByText("已催办", { exact: true }).waitFor();
  }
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
