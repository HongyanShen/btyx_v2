import assert from "node:assert/strict";

export async function verifyDateTimePicker(page, screenshot) {
  const start = page.getByRole("textbox", {
    name: "开始时间（北京时间）",
    exact: true,
  });
  const end = page.getByLabel("结束时间（北京时间）", { exact: true });
  const panel = page.getByRole("dialog", { name: "开始时间（北京时间）" });
  await start.fill("2028-01-31T08:15");
  await start.click();
  await panel.getByRole("button", { name: "下个月" }).click();
  await panel.getByRole("button", { name: "2028-02-29" }).click();
  await panel.getByLabel("小时").selectOption("23");
  await panel.getByLabel("分钟").selectOption("59");
  await screenshot("date-time-picker", panel);
  assert.equal(await start.inputValue(), "2028-01-31T08:15");
  await panel.getByRole("button", { name: "确定" }).click();
  assert.equal(await start.inputValue(), "2028-02-29T23:59");
  assert.equal(await end.inputValue(), "");

  const original = page.viewportSize();
  await page.setViewportSize({ width: 320, height: 568 });
  try {
    await start.press("Enter");
    const box = await panel.boundingBox();
    assert.ok(box && box.x >= 0 && box.x + box.width <= 320);
    await panel.getByRole("button", { name: "上个月" }).click();
    await page.keyboard.press("Escape");
    assert.equal(await start.inputValue(), "2028-02-29T23:59");
    await start.click();
    await panel.getByRole("button", { name: "清空" }).click();
    assert.ok(await panel.isVisible());
    assert.equal(await start.inputValue(), "2028-02-29T23:59");
    assert.equal(
      await panel.locator("[data-day][aria-pressed=true]").count(),
      0,
    );
    await page.keyboard.press("Escape");
    assert.equal(await start.inputValue(), "2028-02-29T23:59");
    await start.click();
    await panel.getByRole("button", { name: "清空" }).click();
    await panel.getByRole("button", { name: "2028-02-28" }).click();
    await panel.getByLabel("小时").selectOption("08");
    await panel.getByLabel("分钟").selectOption("15");
    await panel.getByRole("button", { name: "确定" }).click();
    assert.equal(await start.inputValue(), "2028-02-28T08:15");
    await start.click();
    await panel.getByRole("button", { name: "清空" }).click();
    await panel.getByRole("button", { name: "确定" }).click();
    assert.equal(await start.inputValue(), "");
  } finally {
    await page.setViewportSize(original);
  }
}

export async function verifyCreativeDateTime(page, screenshot) {
  await page.getByRole("button", { name: "新建创作任务" }).click();
  const editor = page.getByRole("dialog", { name: "新建创作任务" });
  const end = editor.getByRole("textbox", { name: "投稿截止（北京时间）" });
  const picker = page.getByRole("dialog", { name: "投稿截止（北京时间）" });
  await end.fill("2026-12-14T23:59");
  const original = page.viewportSize();
  try {
    for (const width of [original.width, 320]) {
      await page.setViewportSize({ width, height: original.height });
      await end.click();
      for (const [day, column] of [
        ["2026-12-01", 1],
        ["2026-12-12", 5],
      ]) {
        const button = picker.getByRole("button", { name: day, exact: true });
        const { cell, box } = await button.evaluate((el, column) => {
          const week = el
            .closest('[role="dialog"]')
            .querySelector(".datetime-week");
          return {
            cell: week.children[column].getBoundingClientRect().toJSON(),
            box: el.getBoundingClientRect().toJSON(),
          };
        }, column);
        assert.ok(
          Math.abs(box.x - cell.x) < 1 && Math.abs(box.width - cell.width) < 1,
          `${day} 应填满星期列，视口 ${width}，日期 ${box.x}/${box.width}，星期 ${cell.x}/${cell.width}`,
        );
        await button.click({
          position: { x: box.width - 2, y: box.height / 2 },
        });
        assert.equal(await button.getAttribute("aria-pressed"), "true");
      }
      for (const label of ["小时", "分钟"]) {
        const room = await picker.getByLabel(label).evaluate((el) => {
          const style = getComputedStyle(el);
          return (
            el.clientHeight -
            parseFloat(style.paddingTop) -
            parseFloat(style.paddingBottom) -
            parseFloat(style.fontSize)
          );
        });
        assert.ok(room >= 4, label + " 数字需要完整的行高");
      }
      if (width === original.width)
        await screenshot?.("creative-date-time-picker", picker);
      await picker.getByRole("button", { name: "确定" }).click();
      assert.equal(await end.inputValue(), "2026-12-12T23:59");
      assert.equal(
        await end.evaluate((el) => el.nextElementSibling.dataset.text),
        "2026-12-12 23:59",
      );
    }
  } finally {
    await page.setViewportSize(original);
  }
  for (const label of ["投稿开始", "投稿截止", "兑奖时间", "兑奖截止"]) {
    const name = label + "（北京时间）";
    const field = editor.getByRole("textbox", { name, exact: true });
    assert.ok(await field.inputValue());
    assert.equal(
      await field.evaluate((el) => el.nextElementSibling.dataset.text),
      (await field.inputValue()).replace("T", " "),
    );
    await field.fill("");
    assert.equal(
      await field.evaluate((input) => input.validity.valueMissing),
      true,
    );
    await field.click();
    const panel = page.getByRole("dialog", { name, exact: true });
    assert.equal(await panel.getByRole("button", { name: "清空" }).count(), 0);
    await panel.getByRole("button", { name: "此刻" }).click();
    assert.equal(await field.inputValue(), "");
    await panel.getByRole("button", { name: "确定" }).click();
    assert.equal(await field.inputValue(), "2026-12-01T00:05");
    assert.equal(await field.evaluate((input) => input.validity.valid), true);
  }
  await page.getByRole("button", { name: "关闭", exact: true }).click();
}
