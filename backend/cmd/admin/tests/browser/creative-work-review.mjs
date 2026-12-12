import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import path from "node:path";

const dir = path.resolve(
  import.meta.dirname,
  "../../../../../artifacts/screenshots",
);
const base = process.env.BTYX_BROWSER_URL;
const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const page = await browser.newPage({
    viewport: { width: 1440, height: 900 },
    locale: "zh-CN",
  });
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.setDefaultTimeout(6000);
  const login = async (target, name) => {
    await target.goto(base + "/creative/works");
    await target.getByLabel("用户名").fill(name);
    await target
      .getByLabel("密码", { exact: true })
      .fill(process.env.BTYX_BROWSER_PASSWORD);
    await target.getByRole("button", { name: "进入运营后台" }).click();
    await target.waitForURL((url) => url.pathname !== "/login");
    await target.goto(base + "/creative/works");
  };
  await login(page, process.env.BTYX_BROWSER_USER);
  await page.goto(base + "/#/admin/mkt-cworks");
  await page.waitForURL((url) => url.pathname === "/creative/works");
  const table = page.getByRole("table");
  assert.deepEqual(
    (await table.getByRole("columnheader").allTextContents()).map((label) =>
      label.trim(),
    ),
    [
      "提交时间",
      "分发员",
      "项目名",
      "任务",
      "作品",
      "发布链接及检测",
      "发布文案",
      "第几次",
      "状态",
      "操作",
    ],
  );
  const tab = (name) => page.getByRole("link", { name, exact: true });
  const first = table.getByRole("row").filter({ hasText: "小八好物" });
  const second = table.getByRole("row").filter({ hasText: "林林的日常" });
  await tab("待审核 2").waitFor();
  await first.getByRole("cell", { name: "待发布", exact: true }).waitFor();
  const reader = await browser.newPage();
  await login(reader, process.env.BTYX_BROWSER_READER);
  await reader.getByRole("cell", { name: "林林的日常" }).waitFor();
  assert.equal(
    await reader
      .getByRole("table")
      .locator("tbody")
      .getByRole("button")
      .count(),
    0,
  );
  await reader.close();
  await second.getByText("第 2 次").waitFor();
  assert.match(
    await first.getByRole("cell").first().innerText(),
    /^\d{2}-\d{2} \d{2}:\d{2}$/,
  );
  const videoCover = first.getByRole("button", { name: /冬日vlog\.mp4/ });
  const imageCover = second.getByRole("button", { name: /图文 2 张/ });
  await videoCover.locator("video").waitFor();
  await page.waitForFunction(
    () =>
      document.querySelector("table [data-gallery-cover] video")?.readyState >=
      2,
  );
  await page.waitForFunction(
    () =>
      document.querySelector("table [data-gallery-cover] img")?.naturalWidth >
      0,
  );
  const previousCover = await imageCover.locator("img").elementHandle();
  const previousTable = await table.elementHandle();
  await page.waitForFunction(
    (old) => document.querySelector(".work-review-table") !== old,
    previousTable,
    { timeout: 12000 },
  );
  assert.ok(
    await imageCover
      .locator("img")
      .evaluate(
        (img, old) => img === old && img.naturalWidth > 0,
        previousCover,
      ),
  );
  await previousCover.evaluate((image) =>
    image.dispatchEvent(new Event("error")),
  );
  await page.waitForFunction(
    () =>
      document.querySelector("table [data-gallery-cover] img")?.naturalWidth >
      0,
    undefined,
    { timeout: 12000 },
  );
  assert.ok(await previousCover.evaluate((image) => !image.isConnected));
  assert.equal(
    await imageCover.locator(".attachment-preview-count").innerText(),
    "2",
  );
  await page.screenshot({
    path: path.join(dir, "creative-work-review-list.png"),
  });
  await tab("已通过 0").click();
  await page.getByText("暂无创作作品", { exact: true }).waitFor();
  await tab("已驳回 0").click();
  await tab("全部 2").click();
  assert.equal(await table.locator("tbody tr").count(), 2);
  await videoCover.locator("video").click();
  const preview = page.getByRole("dialog", { name: "附件预览" });
  const video = preview.locator("video");
  await video.waitFor();
  await video.evaluate((node) => node.play());
  await page.waitForFunction(
    () => document.querySelector("[data-gallery-video]")?.currentTime > 0,
  );
  await preview.getByRole("button", { name: "全屏播放" }).click();
  await preview.getByRole("button", { name: "退出全屏" }).click();
  await preview.getByRole("button", { name: "关闭", exact: true }).click();
  await imageCover.locator("img").click();
  const visibleImage = preview.locator("[data-gallery-image]");
  await page.waitForFunction(
    () => document.querySelector("[data-gallery-image]")?.naturalWidth > 0,
  );
  await preview.getByRole("button", { name: "预览附件 2" }).click();
  await preview.getByText("creative-xhs.png", { exact: true }).waitFor();
  await page.waitForFunction(
    () => document.querySelector("[data-gallery-image]")?.naturalWidth > 0,
  );
  assert.ok(await visibleImage.isVisible());
  const popup = page.waitForEvent("popup");
  await preview.getByRole("button", { name: "下载当前附件" }).click();
  await (await popup).close();
  await preview.getByRole("button", { name: "关闭", exact: true }).click();
  await tab("待审核 2").click();
  const reject = second.getByRole("button", { name: "驳回", exact: true });
  await reject.click();
  const dialog = page.getByRole("dialog", { name: "驳回创作作品" });
  await dialog.getByText(/林林的日常.*冬日氛围感.*第 2 次提交/).waitFor();
  const reason = dialog.getByRole("textbox", { name: "驳回原因" });
  const confirm = dialog.getByRole("button", { name: "确认驳回" });
  await reason.fill("   ");
  await confirm.click();
  await dialog.getByRole("alert").filter({ hasText: "驳回要写原因" }).waitFor();
  await dialog.getByRole("button", { name: /填一个示例/ }).click();
  assert.match(await reason.inputValue(), /logo/);
  await dialog.getByRole("button", { name: "取消" }).click();
  await reject.click();
  assert.equal(await reason.inputValue(), "");
  await page.keyboard.press("Escape");
  await reject.click();
  await reason.fill("请补一张清晰全景图");
  await dialog.screenshot({
    path: path.join(dir, "creative-work-review-reject.png"),
  });
  await page.route(
    "**/api/v1/creative/works/*/review",
    (route) =>
      route.fulfill({ status: 409, json: { msg: "作品状态已变化，请刷新" } }),
    { times: 1 },
  );
  await confirm.click();
  await dialog
    .getByRole("alert")
    .filter({ hasText: "作品状态已变化" })
    .waitFor();
  assert.equal(await reason.inputValue(), "请补一张清晰全景图");
  await confirm.click();
  await tab("待审核 1").waitFor();
  await tab("已驳回 1").click();
  await second.getByText("请补一张清晰全景图").waitFor();
  assert.equal(
    await second.getByRole("button", { name: "驳回", exact: true }).count(),
    0,
  );
  await tab("待审核 1").click();
  await page
    .locator('.work-review-tabs [aria-current="page"]')
    .filter({ hasText: "待审核 1" })
    .waitFor();
  await page.setViewportSize({ width: 390, height: 700 });
  await first.getByRole("button", { name: "驳回", exact: true }).click();
  await confirm.waitFor();
  await page.screenshot({
    path: path.join(dir, "creative-work-review-mobile.png"),
  });
  assert.ok(await confirm.isVisible());
  assert.ok(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await dialog.getByRole("button", { name: "取消" }).click();
  await first.getByRole("button", { name: "通过", exact: true }).click();
  await tab("待审核 0").waitFor();
  await tab("已通过 1").click();
  await first.getByText("已通过", { exact: true }).waitFor();
  await first.getByRole("cell", { name: "待交链接", exact: true }).waitFor();
  assert.equal(
    await first.getByRole("button", { name: "通过", exact: true }).count(),
    0,
  );
  await tab("全部 2").click();
  assert.equal(await table.locator("tbody tr").count(), 2);
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
