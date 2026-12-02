import assert from "node:assert/strict";
import fs from "node:fs/promises";

export async function verifyStatistics(page, base, screenshot) {
  await page.goto(base + "/reports/statistics");
  const weeks = page.getByRole("navigation", { name: "统计周" });
  assert.equal(await weeks.getByRole("link").count(), 4);
  for (const index of [3, 2, 0, 1]) {
    await weeks.getByRole("link").nth(index).click();
    assert.equal(
      await weeks.getByRole("link").nth(index).getAttribute("aria-current"),
      "date",
    );
  }
  const query = page.getByRole("searchbox");
  await query.fill("空项目无此名称");
  await page.getByRole("button", { name: "查询" }).click();
  await page.getByText("这周还没有符合条件的发布").waitFor();
  await query.fill("结算验收任务");
  await page.getByRole("button", { name: "查询" }).click();
  const scroll = page.getByRole("region", { name: "发布明细，可左右滚动" });
  const table = scroll.getByRole("table");
  assert.equal(await table.locator("thead th").count(), 13);
  assert.equal(await table.locator("tbody tr").count(), 2);
  assert.equal(await page.locator(".statistics-metrics > div").count(), 6);
  await table.getByText("等截图", { exact: true }).waitFor();
  const desktop = page.viewportSize();
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await scroll.evaluate((el) => {
      el.scrollLeft = el.scrollWidth;
    });
    assert.ok(
      await scroll.evaluate(
        (el) =>
          el.scrollLeft > 0 &&
          document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    await screenshot("statistics-" + width + "-right");
    await scroll.evaluate((el) => {
      el.scrollLeft = 0;
    });
    await screenshot("statistics-" + width + "-left");
  }
  await page.setViewportSize(desktop);
  const row = table.locator("tbody tr").filter({ hasText: "抖音" });
  const link = row.getByRole("link");
  const url = await link.getAttribute("href");
  await page
    .context()
    .route(url, (route) => route.fulfill({ body: "作品页测试目标" }));
  try {
    const opened = page.waitForEvent("popup");
    await link.click();
    const popup = await opened;
    await popup.waitForURL(url);
    await popup.close();
  } finally {
    await page.context().unroute(url);
  }
  await row.getByRole("button", { name: "预览截图" }).click();
  const dialog = page.getByRole("dialog", { name: "附件预览" });
  await dialog.getByRole("img", { name: "settlement-playback.png" }).waitFor();
  await screenshot("statistics-playback", dialog);
  const mediaWindow = page.waitForEvent("popup");
  await dialog.getByRole("button", { name: "下载当前附件" }).click();
  const imageTab = await mediaWindow;
  await imageTab.locator("img").waitFor();
  await imageTab.close();
  await dialog.getByRole("button", { name: "关闭" }).click();
  const plays = row.getByRole("spinbutton", { name: "播放量" });
  await plays.fill("-1");
  await row.getByRole("button", { name: "保存" }).click();
  assert.ok(await plays.evaluate((el) => el.validity.rangeUnderflow));
  await plays.fill("12345");
  await row.getByRole("button", { name: "保存" }).click();
  await row.getByRole("cell", { name: "12345", exact: true }).waitFor();
  assert.equal(await query.inputValue(), "结算验收任务");
  assert.match(await table.locator("tfoot").innerText(), /抖音 12345/);
  const waiting = page.waitForEvent("download");
  await page.getByRole("link", { name: "导出给艺人（Excel）" }).click();
  const download = await waiting;
  assert.match(download.suggestedFilename(), /数据统计.*xlsx$/);
  assert.equal(
    (await fs.readFile(await download.path())).subarray(0, 2).toString(),
    "PK",
  );
}
