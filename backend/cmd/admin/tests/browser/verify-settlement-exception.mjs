import assert from "node:assert/strict";
import path from "node:path";
import { mkdir } from "node:fs/promises";
import { chromium } from "playwright-core";

const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const page = await browser.newPage({
    viewport: { width: 1360, height: 900 },
  });
  const base = process.env.BTYX_BROWSER_URL;
  await page.goto(base + "/login");
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL((url) => url.pathname !== "/login");
  await page.goto(base + "/distribution/settings");
  const tip = page.getByRole("textbox", { name: /结算异常提示/ });
  const originalTip = await tip.inputValue();
  assert.match(originalTip, /工作人员核实后照常结算/);
  const directory = path.resolve(
    import.meta.dirname,
    "../../../../../artifacts/screenshots",
  );
  await mkdir(directory, { recursive: true });
  await page
    .locator(".settings-group")
    .filter({ has: tip })
    .screenshot({
      path: path.join(directory, "system-1202b-settings.png"),
    });
  await page.setViewportSize({ width: 390, height: 844 });
  const mobileTip = await tip.boundingBox();
  assert.ok(
    mobileTip && mobileTip.x >= 0 && mobileTip.x + mobileTip.width <= 390,
  );
  await page.setViewportSize({ width: 1360, height: 900 });
  const customTip = "请上传版权下架通知。";
  for (const value of [customTip, ""]) {
    await tip.fill(value);
    await Promise.all([
      page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname ===
            "/distribution/settings/marketing" &&
          response.request().method() === "POST",
      ),
      page.getByRole("button", { name: "保存营销设置" }).click(),
    ]);
    await page.reload();
    assert.equal(await tip.inputValue(), value);
    const saved = await page.request.get(base + "/api/v1/marketing-settings");
    assert.equal(saved.status(), 200);
    assert.equal((await saved.json()).data.settlement_exception_tip, value);
    await page.getByRole("button", { name: "修改记录" }).click();
    const history = page.getByRole("dialog", { name: "修改记录" });
    const latest = await history
      .locator("#settings-history-list article p")
      .first()
      .innerText();
    assert.ok(latest.includes("结算异常提示") && latest.includes(customTip));
    if (value) assert.ok(latest.includes(originalTip));
    await history.getByRole("button", { name: "关闭" }).click();
  }
  await page.goto(base + "/settlements");
  await page.getByRole("link", { name: "结算异常 1" }).click();
  const rows = page.getByRole("row").filter({ hasText: "版权下架申诉验收" });
  assert.equal(await rows.count(), 2);
  await page.getByText("分发员尚未申诉").waitFor();
  await page.locator(".settlement-page").screenshot({
    path: path.join(directory, "settlement-exception-list-1202.png"),
  });
  await page.getByRole("button", { name: "处理申诉", exact: true }).click();
  await page.getByText("平台通知因版权原因下架").waitFor();
  await page.getByRole("button", { name: "预览附件 1" }).click();
  const preview = page.getByRole("dialog", { name: "附件预览" });
  await page.waitForFunction(
    () => document.querySelector("[data-gallery-image]")?.naturalWidth > 0,
  );
  await preview.getByRole("button", { name: "关闭", exact: true }).click();
  await page.getByRole("dialog", { name: "处理申诉" }).screenshot({
    path: path.join(directory, "settlement-exception-1202.png"),
  });
  await page.getByLabel("备注（分发员可见）").fill("已核实平台通知");
  await page.getByRole("button", { name: "平台原因 · 恢复结算资格" }).click();
  await page.getByText(/平台原因 · 照常结算/).waitFor();
  assert.equal(await page.getByRole("link", { name: "结算异常 1" }).count(), 0);
} finally {
  await browser.close();
}
