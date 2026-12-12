import assert from "node:assert/strict";
import fs from "node:fs/promises";

export async function verifyStatistics(page, base, screenshot) {
  await page.goto(base + "/reports/statistics");
  const start = page.getByLabel("开始日期");
  const end = page.getByLabel("结束日期");
  assert.equal(await page.getByRole("searchbox").count(), 0);
  const select = page.getByRole("combobox", { name: "项目", exact: true });
  const tasks = page.getByRole("combobox", { name: "任务", exact: true });
  await start.fill("2026-11-01");
  await end.fill("2026-11-02");
  await page.getByRole("button", { name: "查询" }).click();
  await page.getByText("所选日期段没有符合条件的发布").waitFor();
  await start.fill("2026-11-15");
  await end.fill("2026-11-19");
  await select.selectOption("后会有期");
  await page.getByRole("button", { name: "查询" }).click();
  const scroll = page.getByRole("region", { name: "发布明细，可左右滚动" });
  const table = scroll.getByRole("table");
  assert.deepEqual(await table.locator("thead th").allTextContents(), [
    "发布日期",
    "项目",
    "发布人",
    "发布形式",
    "内容",
    "发布平台",
    "发布账号",
    "发布链接",
    "播放 / 浏览",
    "点赞",
    "评论",
    "收藏",
    "播放量怎么来的",
  ]);
  const first = table.locator("tbody tr").first();
  assert.deepEqual(
    await first
      .locator("td[rowspan]")
      .evaluateAll((cells) => cells.map((c) => [c.cellIndex, c.rowSpan])),
    [
      [0, 2],
      [1, 2],
      [2, 2],
      [3, 2],
      [4, 2],
    ],
  );
  assert.deepEqual(
    await first.locator("td").first().locator("time").allTextContents(),
    ["2026-11-16", "2026-11-17"],
  );
  assert.deepEqual((await first.locator("td").allTextContents()).slice(5, 7), [
    "抖音",
    "qc-stat-dy",
  ]);
  assert.deepEqual(
    (
      await table.locator("tbody tr").nth(1).locator("td").allTextContents()
    ).slice(0, 2),
    ["小红书", "qc-stat-xhs"],
  );
  await table.locator("tbody tr").nth(1).getByText("互动数据待核对").waitFor();
  assert.equal(await table.locator("tbody tr").count(), 2);
  assert.equal(await page.locator(".statistics-metrics > div").count(), 6);
  await table.getByRole("cell", { name: "12345", exact: true }).waitFor();
  assert.equal(
    await table.getByRole("columnheader", { name: "发布渠道" }).count(),
    0,
  );
  assert.equal(
    await table.locator(".statistics-content[rowspan='2']").count(),
    1,
  );
  await table
    .getByRole("cell", { name: /^结算验收分发员 · (—|\d{11})$/ })
    .waitFor();
  const longRow = table.locator("tbody tr").nth(1);
  const longLink = longRow.getByRole("link");
  const copy = longRow.getByRole("button", { name: "复制发布链接" });
  const fullURL = await longLink.getAttribute("href");
  assert.equal(await copy.count(), 1);
  await longLink.hover();
  assert.equal(await longLink.getAttribute("title"), fullURL);
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await copy.click();
  await page.getByText("已复制链接", { exact: true }).waitFor();
  assert.equal(
    await page.evaluate(() => navigator.clipboard.readText()),
    fullURL,
  );
  await page.evaluate(() => {
    Object.defineProperty(navigator.clipboard, "writeText", {
      configurable: true,
      value: () =>
        Promise.reject(new DOMException("denied", "NotAllowedError")),
    });
  });
  try {
    await copy.click();
    await page
      .getByRole("status")
      .filter({ hasText: "复制失败，请右键点击链接并复制链接地址" })
      .waitFor();
    assert.equal(await longLink.getAttribute("href"), fullURL);
  } finally {
    await page.evaluate(() => {
      delete navigator.clipboard.writeText;
    });
  }
  const desktop = page.viewportSize();
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 900 });
    assert.ok(
      await longLink.evaluate(
        (el) =>
          el.scrollWidth > el.clientWidth &&
          getComputedStyle(el).textOverflow === "ellipsis",
      ),
    );
    const linkBox = await longLink.boundingBox();
    const copyBox = await copy.boundingBox();
    assert.ok(copyBox.x >= linkBox.x + linkBox.width - 1);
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
    await link.scrollIntoViewIfNeeded();
    await scroll.evaluate((el) => {
      el.scrollLeft = Math.max(el.scrollLeft, 10);
    });
    const offset = await scroll.evaluate((el) => el.scrollLeft);
    await page.waitForTimeout(5500);
    assert.equal(
      await scroll.evaluate((el) => el.scrollLeft),
      offset,
      "后台轮询不得重置横向滚动位置",
    );
    const opened = page.waitForEvent("popup");
    await link.click();
    const popup = await opened;
    await popup.waitForURL(url);
    await popup.close();
  } finally {
    await page.context().unroute(url);
  }
  assert.equal(await select.inputValue(), "后会有期");
  const content = row.locator(".statistics-content");
  const code = (await content.locator("small").innerText()).split(" · ")[0];
  const title = await content.evaluate((cell) =>
    cell.firstChild.textContent.trim(),
  );
  assert.equal(
    await tasks
      .locator("option")
      .evaluateAll(
        (options, value) =>
          options.find((option) => option.value === value)?.text,
        code,
      ),
    title + " · " + code,
  );
  assert.match(await table.locator("tfoot").innerText(), /抖音 12345/);
  const exportLink = page.getByRole("link", { name: /Excel/ });
  const parameters = new URL(await exportLink.getAttribute("href"), page.url())
    .searchParams;
  assert.equal(parameters.get("project"), "后会有期");
  assert.equal(parameters.get("date"), "2026-11-15");
  assert.equal(parameters.get("end"), "2026-11-19");
  const waiting = page.waitForEvent("download");
  await exportLink.click();
  const download = await waiting;
  assert.match(download.suggestedFilename(), /数据统计.*xlsx$/);
  assert.equal(
    (await fs.readFile(await download.path())).subarray(0, 2).toString(),
    "PK",
  );
  await tasks.selectOption(code);
  await page.getByRole("button", { name: "查询" }).click();
  assert.equal(await tasks.inputValue(), code);
  assert.equal(
    new URL(await exportLink.getAttribute("href"), page.url()).searchParams.get(
      "task",
    ),
    code,
  );
  await table.locator(".statistics-content").first().waitFor();
  for (const item of await table
    .locator(".statistics-content small")
    .allTextContents()) {
    assert.equal(item.split(" · ")[0], code);
  }
}
