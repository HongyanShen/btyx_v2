import assert from "node:assert/strict";

export async function verifySettlementCategories(page) {
  const filters = page.getByRole("navigation", { name: "按类目看" });
  const month = await page
    .locator("[data-month-picker]")
    .getAttribute("data-month");
  assert.equal(await filters.count(), 1, "月份上方应有按类目看筛选栏");
  assert.equal(
    await filters.getByText("按类目看", { exact: true }).isVisible(),
    true,
  );
  const active = filters.locator('[aria-current="page"]');
  assert.equal(await active.innerText(), "全部");
  await filters.getByRole("link", { name: /结算异常/ }).click();
  await page.getByRole("columnheader", { name: "检测时间" }).waitFor();
  await filters.getByRole("link", { name: "全部", exact: true }).click();
  await page.locator("[data-month-picker]").waitFor();
  for (const label of [
    "分发任务",
    "创作任务",
    "邀请奖励",
    "创作者激励",
    "全部",
  ]) {
    await filters.getByRole("link", { name: label, exact: true }).click();
    await active.filter({ hasText: label }).waitFor();
    assert.equal(new URL(page.url()).searchParams.get("month"), month);
    await page.waitForFunction(
      () =>
        getComputedStyle(
          document.querySelector(
            '.settlement-category-options [aria-current="page"]',
          ),
        ).backgroundColor === "rgb(255, 255, 255)",
    );
    assert.equal(
      await active.evaluate((link) => getComputedStyle(link).backgroundColor),
      "rgb(255, 255, 255)",
    );
    assert.equal(
      await active.evaluate(
        (link) => getComputedStyle(link).textDecorationLine,
      ),
      "none",
    );
    if (label !== "全部") {
      await page.getByText(`这里只看${label}的钱`, { exact: false }).waitFor();
    }
  }
  const bounds = await filters.boundingBox();
  const months = await page.locator("[data-month-picker]").boundingBox();
  assert.ok(bounds.y + bounds.height < months.y);
}
