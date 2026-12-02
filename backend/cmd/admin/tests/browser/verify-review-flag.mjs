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
  assert.equal(await dialog.getByLabel("分发语").inputValue(), "当前分发语");
  await dialog.getByText("1 张图（原图）").waitFor();
  await dialog.screenshot({
    path: "../../../../artifacts/screenshots/review-flag-desktop.png",
  });
  await page.setViewportSize({ width: 390, height: 568 });
  await dialog.screenshot({
    path: "../../../../artifacts/screenshots/review-flag-mobile.png",
  });
  await page.setViewportSize({ width: 1360, height: 900 });
  assert.ok(
    await dialog.getByRole("radio", { name: /重新派发一条/ }).isChecked(),
  );
  await dialog.getByText("照常结算", { exact: true }).click();
  assert.equal(await dialog.getByLabel("分发语").isVisible(), false);
  await dialog.getByRole("button", { name: "取消" }).click();
  await trigger.click();
  await dialog.getByText("限流", { exact: true }).click();
  await dialog.getByText("小红书", { exact: true }).click();
  const picker = dialog.locator("[data-flag-picker]");
  await page.route("**/api/v1/files/uploads", (route) =>
    route.fulfill({
      json: {
        code: 0,
        msg: "",
        data: { completed: true, id: process.env.BTYX_FLAG_IMAGE },
      },
    }),
  );
  await picker.setInputFiles("browser/fixtures/creative-xhs.png");
  await dialog.getByText("已更换", { exact: true }).waitFor();
  await dialog.getByRole("button", { name: "恢复原图片" }).click();
  await dialog.getByText("1 张图（原图）").waitFor();
  await picker.setInputFiles("browser/fixtures/creative-xhs.png");
  await dialog.getByText("已更换", { exact: true }).waitFor();
  await dialog.getByLabel("分发语").fill("");
  await dialog.getByRole("button", { name: "确认标记" }).click();
  await dialog.getByText("请填写分发语").waitFor();
  assert.ok(
    await dialog.getByRole("radio", { name: "限流", exact: true }).isChecked(),
  );
  assert.ok(
    await dialog
      .getByRole("radio", { name: "小红书", exact: true })
      .isChecked(),
  );
  await dialog.getByText("已更换", { exact: true }).waitFor();
  await dialog.getByLabel("分发语").fill("重派新文案");
  await dialog.getByLabel("TAG", { exact: true }).fill("#新话题");
  await dialog.getByLabel("@账号", { exact: true }).fill("@新账号");
  await page.setViewportSize({ width: 390, height: 568 });
  const footer = await dialog
    .getByRole("button", { name: "确认标记" })
    .boundingBox();
  assert.ok(
    footer && footer.y + footer.height <= 568 && footer.x + footer.width <= 390,
  );
  await dialog.getByRole("button", { name: "确认标记" }).click();
  await dialog.waitFor({ state: "hidden" });
  await trigger.click();
  await dialog.getByText("限流", { exact: true }).click();
  await dialog.getByText("照常结算", { exact: true }).click();
  await dialog.getByRole("button", { name: "确认标记" }).click();
  await dialog.waitFor({ state: "hidden" });
  await page.getByText("素材问题，照常结算", { exact: true }).waitFor();
} finally {
  await browser.close();
}
