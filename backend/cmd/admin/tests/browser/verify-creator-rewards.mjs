import assert from "node:assert/strict";

export async function verifyCreatorRewards(page, base, screenshot) {
  await page.goto(base + "/distribution/settings");
  const rules = page.locator("#reward-settings");
  assert.equal(await rules.locator("[name=threshold]").count(), 0);
  const select = rules.locator("[name=hot0_type]");
  assert.equal(await rules.locator("[name=commission_mode]").count(), 0);
  assert.equal(
    await rules.locator("[name=hot0_quantity]").getAttribute("inputmode"),
    "decimal",
  );
  await rules.locator("[name=hot_name]").fill("本月爆款");
  await select.selectOption("physical");
  await rules
    .locator("[data-prize-tier]")
    .first()
    .getByText("数量", { exact: true })
    .waitFor();
  await rules.locator("[name=hot0_name]").fill("帆布袋");
  await rules.locator("[name=hot0_quantity]").fill("2");
  await rules.locator("[name=hot0_unit]").fill("件");
  await rules.locator("[name=quality0_quantity]").fill("1.23");
  await rules
    .getByRole("button", { name: "月度爆款创作者新增奖励档位" })
    .click();
  await rules.locator("[name=hot3_quantity]").fill("12.34");
  await rules.getByRole("button", { name: "持续接单激励新增奖励档位" }).click();
  await rules.locator("[name=volume2_threshold]").fill("50");
  await rules.locator("[name=volume2_quantity]").fill("120");
  await rules.getByRole("button", { name: "保存奖励规则" }).click();
  await page.waitForURL("**/distribution/settings#reward-settings");
  assert.equal(await select.inputValue(), "physical");
  assert.equal(await rules.locator("[name=hot_name]").inputValue(), "本月爆款");
  assert.equal(
    await rules.locator("[name=hot3_quantity]").inputValue(),
    "12.34",
  );
  assert.equal(
    await rules.locator("[name=volume2_threshold]").inputValue(),
    "50",
  );
  await page.goto(base + "/creator-rewards");
  const search = page.locator("[data-creator-search]");
  const display = await page
    .locator("tr[data-nominee]")
    .first()
    .getAttribute("data-nominee");
  assert.match(display, / · /);
  await search.fill(display);
  const row = page.locator("tr[data-nominee]:visible").first();
  await row.getByLabel("本月爆款名次").fill("1");
  await row.getByLabel("优质内容创作者名次").fill("1");
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByRole("button", { name: "发布月榜并生成奖励" }).click();
  await page.getByRole("heading", { name: /已发布榜单/ }).waitFor();
  const delivery = page.getByRole("row").filter({ hasText: "帆布袋 2 件" });
  await delivery.getByText("待发放", { exact: true }).waitFor();
  await screenshot("creator-rewards", page.locator("main"));
  page.once("dialog", (dialog) => dialog.accept());
  await delivery.getByRole("button", { name: "标记已发放" }).click();
  await delivery.getByText(/已发放 ·/).waitFor();
  await page.reload();
  assert.equal(
    await page.getByRole("button", { name: "标记已发放" }).count(),
    0,
  );
}
