import assert from "node:assert/strict";
import path from "node:path";
import { chromium } from "playwright-core";

const browser = await chromium.launch({ channel: "msedge", headless: true });

async function assertOperatorFits(panel) {
  const sizes = await panel
    .getByRole("combobox", { name: "操作符" })
    .evaluate((select) => {
      const style = getComputedStyle(select);
      const canvas = document.createElement("canvas").getContext("2d");
      canvas.font = style.fontSize + " " + style.fontFamily;
      const widest = Math.max(
        ...Array.from(
          select.options,
          (option) => canvas.measureText(option.text).width,
        ),
      );
      const arrow = getComputedStyle(select.parentElement, "::after");
      const reserved = Math.max(
        parseFloat(style.paddingRight),
        parseFloat(arrow.right) + parseFloat(arrow.width) + 4,
      );
      return {
        height:
          select.clientHeight -
          parseFloat(style.paddingTop) -
          parseFloat(style.paddingBottom),
        line: parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.2,
        width: select.clientWidth - parseFloat(style.paddingLeft) - reserved,
        widest,
      };
    });
  assert.ok(
    sizes.height >= sizes.line && sizes.width >= sizes.widest,
    "操作符必须完整显示并避开箭头 " + JSON.stringify(sizes),
  );
}
try {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  page.setDefaultTimeout(8000);
  const base = process.env.BTYX_BROWSER_URL;
  await page.goto(base);
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL("**/tasks");
  await page.goto(base + "/creative/works?state=all");
  await page.getByRole("button", { name: "筛选状态", exact: true }).click();
  const statePanel = page.getByRole("dialog", { name: "筛选状态" });
  assert.equal(
    await statePanel.getByRole("combobox", { name: "字段" }).count(),
    0,
  );
  await statePanel.getByRole("button", { name: "选择筛选值" }).click();
  await statePanel.getByLabel("操作符", { exact: true }).selectOption("in");
  await statePanel
    .getByRole("checkbox", { name: "已通过", exact: true })
    .check();
  await statePanel
    .getByRole("checkbox", { name: "已取消", exact: true })
    .check();
  await statePanel.getByRole("button", { name: "应用" }).click();
  await page.waitForURL((url) => url.searchParams.getAll("state").length === 2);
  assert.equal(await page.locator(".work-review-table tbody tr").count(), 4);
  await page.getByRole("button", { name: "筛选状态", exact: true }).click();
  await statePanel.getByLabel("操作符", { exact: true }).selectOption("not_in");
  await statePanel.getByRole("button", { name: "选择筛选值" }).click();
  await statePanel
    .getByRole("checkbox", { name: "已通过", exact: true })
    .uncheck();
  await statePanel.getByRole("button", { name: "应用" }).click();
  await page.waitForURL(
    (url) => url.searchParams.get("not_state") === "cancelled",
  );
  assert.equal(await page.locator(".work-review-table tbody tr").count(), 2);
  await page.getByRole("button", { name: "筛选状态", exact: true }).click();
  await statePanel.getByRole("button", { name: "取消", exact: true }).click();
  await page.getByRole("button", { name: "筛选项目名", exact: true }).click();
  const projects = page.getByRole("dialog", { name: "筛选项目名" });
  await projects.getByRole("button", { name: "选择筛选值" }).click();
  await projects.getByRole("checkbox", { name: "筛选项目甲" }).check();
  await projects.getByRole("checkbox", { name: "筛选项目乙" }).check();
  await projects.getByRole("button", { name: "应用" }).click();
  await page.waitForURL(
    (url) =>
      url.searchParams.getAll("project").length === 2 &&
      url.searchParams.has("not_state"),
  );
  await page.getByRole("button", { name: "筛选任务", exact: true }).click();
  const tasks = page.getByRole("dialog", { name: "筛选任务" });
  await tasks.getByRole("button", { name: "选择筛选值" }).click();
  await tasks.getByRole("checkbox", { name: /筛选项目甲/ }).check();
  await tasks.getByRole("checkbox", { name: /筛选项目乙/ }).check();
  const taskNames = await tasks
    .locator(".tf-option:has(:checked)")
    .allTextContents();
  await tasks.getByRole("button", { name: "选择筛选值" }).click();
  const draft = tasks.getByRole("group", { name: "已选筛选值" });
  assert.deepEqual(
    await draft.locator(".tf-tag-name").allTextContents(),
    taskNames,
  );
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await tasks.screenshot({
      path: path.resolve(
        import.meta.dirname,
        "../../../../../artifacts/screenshots",
        `filter-selected-draft-${width}.png`,
      ),
    });
    assert.ok(
      await draft
        .locator(".tf-tag-name")
        .evaluateAll((names) =>
          names.every((el) => el.scrollWidth <= el.clientWidth + 1),
        ),
    );
  }
  await draft.getByRole("button", { name: "移除" + taskNames[0] }).click();
  assert.deepEqual(
    await draft.locator(".tf-tag-name").allTextContents(),
    taskNames.slice(1),
  );
  await tasks.getByRole("button", { name: "选择筛选值" }).click();
  assert.equal(
    await tasks.getByRole("checkbox", { name: taskNames[0] }).isChecked(),
    false,
  );
  assert.equal(new URL(page.url()).searchParams.has("task_id"), false);
  await tasks.getByRole("button", { name: "取消", exact: true }).click();
  await page.getByRole("button", { name: "筛选任务", exact: true }).click();
  assert.equal(await draft.isVisible(), false);
  await tasks.getByRole("button", { name: "选择筛选值" }).click();
  for (const name of taskNames)
    await tasks.getByRole("checkbox", { name }).check();
  await tasks.getByRole("button", { name: "应用" }).click();
  await page.waitForURL(
    (url) =>
      url.searchParams.getAll("task_id").length === 2 &&
      url.searchParams.getAll("project").length === 2 &&
      url.searchParams.has("not_state"),
  );
  assert.equal(await page.locator(".work-review-table tbody tr").count(), 2);
  const appliedBar = page.getByRole("region", { name: "当前筛选" });
  const appliedTasks = appliedBar.locator(
    '[data-edit-filter="task_id"] .tf-tag-name',
  );
  assert.deepEqual(
    (await appliedTasks.allTextContents()).sort(),
    [...taskNames].sort(),
  );
  await appliedBar.getByText("不属于", { exact: true }).waitFor();
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await appliedBar.screenshot({
      path: path.resolve(
        import.meta.dirname,
        "../../../../../artifacts/screenshots",
        `filter-selected-applied-${width}.png`,
      ),
    });
    assert.ok(
      await appliedTasks.evaluateAll((names) =>
        names.every((el) => el.scrollWidth <= el.clientWidth + 1),
      ),
    );
    assert.ok(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
  }
  await page.goto(base + "/creative/works?state=all");
  async function applyFilter(label, value) {
    await page
      .getByRole("button", { name: "筛选" + label, exact: true })
      .click();
    const panel = page.getByRole("dialog", { name: "筛选" + label });
    await panel.waitFor();
    await assertOperatorFits(panel);
    await panel.getByRole("button", { name: "选择筛选值" }).click();
    for (const selected of await panel.locator("input:checked").all())
      await selected.uncheck();
    await panel
      .locator('input[type="checkbox"][value="' + value + '"]')
      .check();
    await panel.getByRole("button", { name: "应用" }).click();
    const name = {
      任务: "task_id",
      项目名: "project",
      发布平台: "platform",
      状态: "status",
    }[label];
    await page.waitForURL((url) => url.searchParams.get(name) === value);
    await panel.waitFor({ state: "hidden" });
  }
  await applyFilter("项目名", "筛选项目甲");
  await applyFilter("任务", process.env.BTYX_FILTER_TASK);
  await page.getByRole("link", { name: "已取消 1", exact: true }).click();
  const row = page.getByRole("row").filter({ hasText: "同名任务" });
  await row.getByText("已取消", { exact: true }).waitFor();
  assert.equal(await row.locator("button, .approved").count(), 0);
  const shared = page.url();
  const summary = page.getByRole("region", { name: "当前筛选" });
  await summary.getByRole("button", { name: /项目名：筛选项目甲/ }).waitFor();
  await summary.getByRole("button", { name: /任务：.*同名任务/ }).waitFor();
  await page.waitForFunction(() => {
    const model = document.querySelector("[data-table-filters]");
    const key =
      "admin.table-filters.v1:" +
      model.dataset.account +
      ":" +
      model.dataset.path;
    return localStorage.getItem(key) === model.dataset.applied;
  });
  await page.goto(base + "/creative/works");
  await page.waitForURL(shared);
  await page.goto(base + "/creative/works?state=pending");
  await summary
    .getByRole("button", { name: "状态：待审核", exact: true })
    .waitFor();
  await page.goto(shared);
  await summary
    .getByRole("button", { name: "状态：已取消", exact: true })
    .waitFor();
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    true,
  );
  await page.getByRole("button", { name: "清除全部" }).click();
  await page.getByRole("link", { name: "已取消 2", exact: true }).waitFor();
  await summary.getByText("当前显示全部记录").waitFor();
  await page.goto(base + "/creative/works");
  await page.waitForURL("**/creative/works?state=all");
  await page.getByRole("button", { name: "筛选提交时间" }).click();
  const dates = page.getByRole("dialog", { name: "筛选提交时间" });
  await assertOperatorFits(dates);
  await dates.getByRole("button", { name: "选择筛选值" }).click();
  await dates.getByLabel("开始日期").fill("2026-12-02");
  await dates.getByLabel("结束日期").fill("2026-12-02");
  await dates.getByRole("button", { name: "应用" }).click();
  await summary
    .getByRole("button", { name: /提交时间：2026-12-02 至 2026-12-02/ })
    .waitFor();
  assert.equal(await page.locator(".work-review-table tbody tr").count(), 1);
  const dated = page.url();
  await page.goto(base + "/reviews");
  await page.goto(
    base +
      "/reviews?status=result:pending&status=task:in_progress&platform=xhs&platform=dy",
  );
  await page
    .getByRole("table", { name: "发布链接审核" })
    .getByRole("button", { name: "审核链接", exact: true })
    .waitFor();
  await page.goto(base + "/reviews?not_status=result:pending&platform=xhs");
  await page.getByText("没有符合筛选的审核记录").waitFor();
  await page.goto(base + "/reviews?status=all");
  await applyFilter("任务", process.env.BTYX_PUBLISH_TASK);
  await page.getByRole("link", { name: "下一页", exact: true }).click();
  await page.waitForURL(
    (url) =>
      url.searchParams.get("page") === "2" &&
      url.searchParams.get("task_id") === process.env.BTYX_PUBLISH_TASK,
  );
  assert.equal(await page.locator(".publish-review-table tbody tr").count(), 1);
  await applyFilter("状态", "result:pending");
  await applyFilter("发布平台", "dy");
  await page.getByText("没有符合筛选的审核记录").waitFor();
  await summary
    .getByRole("button", { name: "平台审核结果：待审核", exact: true })
    .waitFor();
  await summary.getByRole("button", { name: "移除发布平台筛选" }).click();
  await page.waitForFunction(
    () => !document.querySelector('button[aria-label="筛选任务"]').disabled,
  );
  const published = page.url();
  await page
    .getByRole("button", { name: "发布链接审核验收", exact: true })
    .click();
  await page
    .getByRole("dialog")
    .filter({ hasText: "发布链接审核验收" })
    .waitFor();
  await page
    .getByRole("dialog", { name: "发布链接审核验收" })
    .getByRole("button", { name: "关闭", exact: true })
    .click();
  const refresh = new URL(
    await page
      .getByRole("link", { name: "刷新", exact: true })
      .getAttribute("href"),
    base,
  );
  assert.equal(refresh.searchParams.get("status"), "result:pending");
  assert.equal(
    refresh.searchParams.get("task_id"),
    process.env.BTYX_PUBLISH_TASK,
  );
  await page.waitForFunction(
    () => !new URL(location.href).searchParams.has("drawer"),
  );
  await page.goto(base + "/reviews?status=all");
  await summary.getByText("当前显示全部记录").waitFor();
  await page.goBack();
  await summary
    .getByRole("button", { name: "平台审核结果：待审核", exact: true })
    .waitFor();
  await page.goto(base + "/creative/works");
  await page.waitForURL(
    (url) =>
      url.pathname === "/creative/works" &&
      url.searchParams.get("from") === "2026-12-02",
  );
  await page.goto(published);
  await summary
    .getByRole("button", { name: "平台审核结果：待审核", exact: true })
    .waitFor();
  const reviewButton = page
    .getByRole("table", { name: "发布链接审核" })
    .getByRole("button", { name: "审核链接", exact: true });
  await reviewButton.waitFor();
  for (
    let reviewed = 0;
    reviewed < 2 && (await reviewButton.count());
    reviewed++
  ) {
    await reviewButton.click();
    const modal = page.getByRole("dialog", { name: "审核发布链接" });
    const platform = modal.getByLabel("发布平台");
    await platform.selectOption(
      await platform
        .locator('option:not([value=""])')
        .first()
        .getAttribute("value"),
    );
    await modal.getByRole("radio", { name: "通过", exact: true }).check();
    await modal.getByRole("button", { name: "提交审核结果" }).click();
    await modal.waitFor({ state: "hidden" });
  }
  await page.getByText("没有符合筛选的审核记录").waitFor();
  await summary
    .getByRole("button", { name: "平台审核结果：待审核", exact: true })
    .waitFor();
  assert.equal(
    new URL(page.url()).searchParams.get("task_id"),
    process.env.BTYX_PUBLISH_TASK,
  );
  await page.goto(dated);
  await page.goto(base + "/creative/tasks");
  const taskTable = page.locator(".creative-tasks-table");
  assert.equal(
    await taskTable.getByRole("columnheader", { name: /项目名/ }).count(),
    1,
  );
  await applyFilter("项目名", "筛选项目甲");
  assert.equal(await taskTable.locator("tbody tr").count(), 1);
  await taskTable
    .getByRole("cell", { name: "筛选项目甲", exact: true })
    .waitFor();
  await applyFilter("任务", process.env.BTYX_FILTER_TASK);
  const tasksURL = page.url();
  await summary.getByRole("button", { name: /项目名：筛选项目甲/ }).waitFor();
  await summary.getByRole("button", { name: /任务：.*同名任务/ }).waitFor();
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 844 });
    const trigger = taskTable.getByRole("button", {
      name: "筛选任务",
      exact: true,
    });
    const th = taskTable.getByRole("columnheader", { name: /任务.*筛选任务/ });
    assert.equal(
      await th.getByRole("button", { name: "筛选任务", exact: true }).count(),
      1,
    );
    await trigger.click();
    const panel = page.getByRole("dialog", { name: "筛选任务" });
    const box = await panel.boundingBox();
    assert.ok(
      box &&
        box.x >= 0 &&
        box.x + box.width <= width &&
        box.y >= 0 &&
        box.y + box.height <= 844,
    );
    const controls = await panel.locator(".tf-controls").evaluate((row) =>
      Array.from(row.children, (el) => {
        const box = el.getBoundingClientRect();
        return Math.round(box.y + box.height / 2);
      }),
    );
    assert.ok(
      Math.max(...controls) - Math.min(...controls) <= 2,
      "所有控件应在同一行居中",
    );
    const overlap = await panel.locator(".tf-controls").evaluate((row) => {
      const controls = Array.from(row.children, (el) =>
        el.getBoundingClientRect(),
      );
      return controls.some(
        (box, i) => i > 0 && box.left < controls[i - 1].right - 1,
      );
    });
    assert.equal(overlap, false, "筛选值与应用按钮不可重叠");
    const operator = panel.getByRole("combobox", { name: "操作符" });
    await assertOperatorFits(panel);
    const picker = panel.getByRole("button", { name: "选择筛选值" });
    const apply = panel.getByRole("button", { name: "应用" });
    const dismiss = panel.getByRole("button", { name: "取消", exact: true });
    const sizes = await Promise.all(
      [operator, picker, apply, dismiss].map((control) =>
        control.boundingBox(),
      ),
    );
    assert.deepEqual(
      sizes.map((size) => size.height),
      [32, 32, 32, 32],
    );
    assert.ok(sizes[3].width >= 32, "关闭图标应保留足够的点击区域");
    await operator.focus();
    await page.keyboard.press("Tab");
    assert.ok(await picker.evaluate((el) => el.matches(":focus-visible")));
    assert.equal(
      await picker.evaluate((el) => getComputedStyle(el).outlineStyle),
      "solid",
    );
    assert.equal(await panel.getByRole("checkbox").count(), 0);
    await panel.getByRole("button", { name: "选择筛选值" }).click();
    assert.equal(await panel.getByRole("checkbox").count(), 1);
    await panel.getByRole("button", { name: "选择筛选值" }).click();
    await panel.screenshot({
      path: path.resolve(
        import.meta.dirname,
        "../../../../../artifacts/screenshots",
        `creative-filter-panel-${width}.png`,
      ),
    });
    await panel.getByRole("button", { name: "取消", exact: true }).click();
    assert.ok(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    const bar = await summary.boundingBox();
    const heading = await page
      .getByRole("heading", { name: "营销分发 · 创作任务" })
      .boundingBox();
    const firstRow = await taskTable.locator("tbody tr").first().boundingBox();
    await page.screenshot({
      path: path.resolve(
        import.meta.dirname,
        "../../../../../artifacts/screenshots",
        `creative-task-filters-${width}.png`,
      ),
      clip: {
        x: bar.x,
        y: heading.y,
        width: bar.width,
        height: firstRow.y + firstRow.height - heading.y,
      },
    });
  }
  await page.goto(base + "/creative/tasks");
  await summary.getByRole("button", { name: /任务：.*同名任务/ }).waitFor();
  await summary.getByRole("button", { name: "移除任务筛选" }).click();
  await page.waitForURL(
    (url) =>
      url.searchParams.get("project") === "筛选项目甲" &&
      !url.searchParams.has("task_id"),
  );
  await summary.getByRole("button", { name: "清除全部" }).click();
  await summary.getByText("当前显示全部记录").waitFor();
  assert.equal(await taskTable.locator("tbody tr").count(), 2);
  const tasksAllURL = page.url();
  await page.goto(tasksURL);
  await summary.getByRole("button", { name: /任务：.*同名任务/ }).waitFor();
  await page.goto(tasksAllURL);
  await summary.getByText("当前显示全部记录").waitFor();
  assert.equal(await taskTable.locator("tbody tr").count(), 2);
  await page.context().clearCookies();
  await page.goto(base + "/creative/works");
  await page.getByLabel("用户名").fill("other-reviewer");
  await page.getByLabel("密码", { exact: true }).fill("other-local-password");
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL("**/creative/works?state=pending");
  await summary
    .getByRole("button", { name: "状态：待审核", exact: true })
    .waitFor();
  await page.goto(dated);
  await summary.getByRole("button", { name: /提交时间：2026-12-02/ }).waitFor();
  await page.setViewportSize({ width: 1280, height: 800 });
  await page
    .getByRole("link", { name: "创作任务", exact: true })
    .first()
    .click();
  await page
    .getByRole("link", { name: "创作作品审核", exact: true })
    .first()
    .click();
  await page.waitForURL(
    (url) =>
      url.pathname === "/creative/works" &&
      url.searchParams.get("from") === "2026-12-02",
  );
} finally {
  await browser.close();
}
