import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { mockDirectUpload, recordVideoFixture } from "./verify-upload.mjs";

async function chooseMaterial(page, dialog, file) {
  const chooser = page.waitForEvent("filechooser");
  await dialog.getByLabel("上传素材", { exact: true }).click();
  await (await chooser).setFiles(file);
}

export async function verifyCreativeTasks(page, screenshot, fileID) {
  const nativeDialogs = [];
  const dismissUnexpected = async (dialog) => {
    nativeDialogs.push(dialog.type());
    await dialog.dismiss();
  };
  page.on("dialog", dismissUnexpected);
  const open = page.getByRole("button", { name: "＋ 新建创作任务" });
  const dialog = page.getByRole("dialog", { name: "新建创作任务" });
  const submit = dialog.getByRole("button", { name: "新建并上架" });
  const rows = dialog.locator("[data-creative-tier]");
  await open.click();
  const rewardPlatform = dialog.getByRole("group", {
    name: "点赞奖励按哪个平台算",
  });
  assert.ok(
    await rewardPlatform.isVisible(),
    "新建时应能看到点赞奖励的核算平台",
  );
  await rewardPlatform.getByText("按抖音点赞数核算").waitFor();
  assert.equal(await rewardPlatform.getByRole("radio").count(), 0);
  assert.equal(await dialog.locator('input[name="material_note"]').count(), 0);
  const materials = dialog.getByRole("group", { name: "可用素材" });
  assert.equal(await materials.innerText(), "上传素材");
  assert.equal(await materials.locator('input[type="file"]').count(), 1);
  assert.equal(
    await dialog.getByRole("button", { name: /演示|示例/ }).count(),
    0,
  );
  assert.doesNotMatch(await dialog.innerText(), /例：/);
  assert.equal(await dialog.getByPlaceholder(/^例：/).count(), 0);
  assert.equal(
    await dialog.getByLabel("创作费", { exact: true }).inputValue(),
    "20",
  );
  assert.equal(await rows.count(), 5);
  assert.deepEqual(
    await rows
      .locator('[name="tier_reward"]')
      .evaluateAll((fields) => fields.map((x) => x.value)),
    ["100", "266", "466", "888", "1500"],
  );
  assert.equal(await dialog.getByText(/每个平台 ¥8.15/).count(), 0);
  assert.equal(await dialog.getByLabel("总领取名额").inputValue(), "1");
  await dialog.getByRole("button", { name: "选择项目" }).click();
  await dialog.getByPlaceholder("新项目名称").fill("后会有期");
  await dialog.getByRole("button", { name: "新增并选用" }).click();
  await dialog
    .locator('input[name="project"][value="后会有期"]')
    .waitFor({ state: "attached" });
  const viewport = page.viewportSize();
  await page.setViewportSize({ width: 1360, height: 1330 });
  await screenshot("creative-editor", dialog);
  await submit.click();
  await dialog
    .getByRole("status")
    .filter({ hasText: "请填写任务标题" })
    .waitFor();
  assert.ok(
    await dialog
      .getByLabel("任务标题")
      .evaluate((e) => e.validity.valueMissing && document.activeElement === e),
  );
  await dialog.getByLabel("任务标题").fill("未提交的草稿");
  const video = {
    name: "参考片段.mp4",
    mimeType: "video/mp4",
    buffer: await recordVideoFixture(page),
  };
  const videoUpload = await mockDirectUpload(page, {
    uploadID: "creative-video",
    file: video,
  });
  const interrupted = Promise.withResolvers();
  const started = Promise.withResolvers();
  const holdVideo = async (route) => {
    started.resolve();
    await interrupted.promise;
    await route.abort().catch(() => {});
  };
  await page.route("**/test-tos-upload", holdVideo);
  await chooseMaterial(page, dialog, video);
  await started.promise;
  try {
    await dialog
      .getByRole("button", { name: "取消上传 " + video.name })
      .click();
    await dialog.getByText(/已取消 1 个/).waitFor();
    assert.equal(await materials.locator('input[name="files"]').count(), 0);
    assert.equal(await submit.isDisabled(), false);
  } finally {
    interrupted.resolve();
    await page.unroute("**/test-tos-upload", holdVideo);
  }
  await chooseMaterial(page, dialog, video);
  const cover = materials.getByRole("button", { name: "预览 参考片段.mp4" });
  await cover.getByText("转码中").waitFor();
  await cover.click();
  const gallery = page.getByRole("dialog", { name: "附件预览" });
  await gallery.getByText("转码中").waitFor();
  videoUpload.markReady();
  const player = gallery.getByLabel(video.name);
  await player.waitFor();
  await player.evaluate(async (el) => {
    el.muted = true;
    await el.play();
  });
  await gallery.getByRole("button", { name: "全屏播放" }).click();
  await gallery.getByRole("button", { name: "退出全屏" }).click();
  await gallery.getByRole("button", { name: "关闭" }).click();
  await materials.getByRole("button", { name: "移除 参考片段.mp4" }).click();
  assert.equal(await materials.locator('input[name="files"]').count(), 0);
  await chooseMaterial(page, dialog, video);
  await cover.waitFor();
  await dialog.getByRole("button", { name: "取消", exact: true }).click();
  await open.click();
  assert.equal(await materials.innerText(), "上传素材");
  assert.equal(await materials.locator('input[name="files"]').count(), 0);
  await videoUpload.dispose();
  assert.equal(await dialog.getByLabel("任务标题").inputValue(), "");
  await dialog.getByRole("button", { name: "关闭", exact: true }).click();
  await open.click();
  await dialog.getByLabel("抖音", { exact: true }).uncheck();
  assert.ok(await dialog.getByLabel("小红书", { exact: true }).isChecked());
  await rewardPlatform.getByText("按小红书点赞数核算").waitFor();
  assert.equal(await rewardPlatform.getByRole("radio").count(), 0);
  await dialog.getByLabel("抖音", { exact: true }).check();
  assert.equal(await rewardPlatform.getByRole("radio").count(), 3);
  assert.ok(await rewardPlatform.getByLabel("双平台取最高").isChecked());
  await rewardPlatform.getByLabel("仅抖音核算奖励").check();
  await dialog.getByLabel("仅小红书核算奖励").check();
  await screenshot("creative-reward-platform", dialog);
  await dialog.getByLabel("小红书", { exact: true }).uncheck();
  await rewardPlatform.getByText("按抖音点赞数核算").waitFor();
  await dialog.getByLabel("小红书", { exact: true }).check();
  assert.ok(await rewardPlatform.getByLabel("仅小红书核算奖励").isChecked());
  await dialog.getByLabel("双平台取最高").check();
  await dialog.getByLabel("类型", { exact: true }).selectOption("image/jpeg");
  await dialog.getByLabel("难度", { exact: true }).selectOption("medium");
  await dialog.getByRole("button", { name: "＋ 加一档" }).click();
  assert.equal(await rows.count(), 6);
  assert.equal(await rows.last().getByLabel("奖励（元）").inputValue(), "1600");
  await rows.last().getByRole("button", { name: "删除" }).click();
  while ((await rows.count()) > 1)
    await rows.nth(1).getByRole("button", { name: "删除" }).click();
  await rows.first().getByRole("button", { name: "删除" }).click();
  assert.equal(await rows.count(), 0);
  assert.equal(
    await dialog.getByLabel("兑奖时间（北京时间）").isVisible(),
    false,
  );
  await dialog.getByRole("button", { name: "＋ 加一档" }).click();
  assert.equal(await rows.count(), 1);
  await dialog.getByRole("button", { name: "＋ 加一档" }).click();
  await rows.first().getByLabel("到", { exact: true }).fill("8000");
  await rows.first().getByLabel("到", { exact: true }).press("Tab");
  assert.equal(await rows.last().getByLabel("点赞从").inputValue(), "8000");

  await dialog.getByRole("button", { name: "选择项目" }).click();
  await dialog.getByRole("button", { name: "后会有期", exact: true }).click();
  await dialog.getByLabel("总领取名额").fill("3");
  await dialog
    .getByLabel("网盘链接")
    .fill("https://pan.example.test/share/demo");
  await dialog.getByLabel("任务标题").fill("浏览器创作验收");
  await dialog.getByLabel("参与方式").fill("使用提供的素材剪辑视频");
  await dialog.getByLabel("文案要求").fill("请在发布文案中带上指定话题");
  await dialog.getByLabel("必带话题").fill("#冬日新歌 #卡点");
  await dialog.getByLabel("内容建议").fill("卡点、歌词字幕、冬日氛围");
  await dialog.getByLabel("创作费", { exact: true }).fill("40.25");
  await rows.first().getByLabel("奖励（元）").fill("266.50");
  await dialog.getByLabel("发布满几天").fill("4");
  await chooseMaterial(page, dialog, {
    name: "不支持.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("text"),
  });
  await materials.getByText(/仅支持 JPG/).waitFor();
  await materials
    .locator("[data-upload-failed]")
    .getByRole("button", { name: "移除" })
    .click();
  assert.equal(await materials.locator('input[name="files"]').count(), 0);
  const photo = {
    name: "冬日参考.png",
    mimeType: "image/png",
    buffer: await readFile(
      new URL("./fixtures/creative-dy.png", import.meta.url),
    ),
  };
  const confirmation = Promise.withResolvers();
  const photoUpload = await mockDirectUpload(page, {
    uploadID: fileID,
    file: photo,
    beforeConfirm: () => confirmation.promise,
  });
  await chooseMaterial(page, dialog, photo);
  try {
    await materials.getByRole("progressbar", { name: photo.name }).waitFor();
    await materials.getByText("正在上传并确认…").waitFor();
    await screenshot("task-file-in-progress", dialog);
    assert.ok(await submit.isDisabled());
    assert.equal(await materials.locator('input[name="files"]').count(), 0);
    await dialog.getByRole("button", { name: "取消", exact: true }).click();
    assert.ok(await dialog.isVisible());
  } finally {
    confirmation.resolve();
  }
  const thumbnail = materials.getByRole("button", {
    name: "预览 冬日参考.png",
  });
  await thumbnail.scrollIntoViewIfNeeded();
  await thumbnail.locator("img").evaluate((el) => el.decode());
  await materials.getByText(photo.name, { exact: true }).waitFor();
  assert.ok(await submit.isEnabled());
  await screenshot("creative-material-uploaded", dialog);
  await thumbnail.click();
  await gallery
    .getByRole("img", { name: photo.name })
    .evaluate((el) => el.decode());
  await screenshot("creative-material-preview", gallery);
  await gallery.getByRole("button", { name: "关闭" }).click();

  const dates = {
    start: "2026-11-01T00:00",
    end: "2026-11-30T23:59",
    reward: "2026-12-04T12:00",
    reward_end: "2026-12-03T23:59",
  };
  for (const [name, value] of Object.entries(dates))
    await dialog.locator('[name="' + name + '"]').fill(value);
  await submit.click();
  await dialog
    .getByRole("status")
    .filter({ hasText: "请检查投稿和兑奖时间" })
    .waitFor();
  await dialog.locator('[name="reward_end"]').fill("2026-12-06T23:59");
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 });
    const scroller = dialog.locator(".creative-fields");
    await scroller.evaluate((e) => {
      e.scrollTop = e.scrollHeight;
    });
    assert.ok(await scroller.evaluate((e) => e.scrollWidth <= e.clientWidth));
    const box = await submit.boundingBox();
    assert.ok(
      box &&
        box.x >= 0 &&
        box.x + box.width <= width &&
        box.y + box.height <= 844,
    );
    if (width === 390) await screenshot("creative-editor-mobile", dialog);
  }
  await page.setViewportSize(viewport);
  const response = page.waitForResponse(
    (r) =>
      r.url().endsWith("/api/v1/creative/tasks") &&
      r.request().method() === "POST",
  );
  await submit.click();
  const saved = await response;
  assert.equal(saved.status(), 200);
  assert.equal(saved.request().postDataJSON().reward_mode, "highest");
  assert.deepEqual(saved.request().postDataJSON().files, [fileID]);
  assert.deepEqual(photoUpload.sequence, ["metadata", "tos", "confirmed"]);
  const row = page.getByRole("row").filter({ hasText: "浏览器创作验收" });
  await row.waitFor();
  assert.match(await row.innerText(), /图文 · 难度中等/);
  assert.match(await row.innerText(), /双平台取最高/);
  assert.match(await row.innerText(), /40.25/);
  assert.match(await row.innerText(), /0 份\s*上限 3 份/);
  const people = row.getByRole("link", { name: /领取人执行详情/ });
  const listURL = page.url();
  await page.getByText("创作任务已新建并上架", { exact: true }).waitFor();
  await page.waitForLoadState("load");
  await page.locator(".htmx-settling").waitFor({ state: "detached" });
  await people.click();
  const roster = page.getByRole("dialog", {
    name: "浏览器创作验收 · 已领 0 份 / 上限 3 份",
  });
  await roster.getByText("还没人领").waitFor();
  assert.equal(page.url(), listURL);
  assert.deepEqual(await roster.getByRole("columnheader").allTextContents(), [
    "分发员",
    "用的号",
    "领取时间",
    "走到哪一步",
    "状态",
    "操作",
  ]);
  await roster.getByRole("button", { name: "关闭" }).click();
  assert.equal(
    await people.evaluate((link) => document.activeElement === link),
    true,
  );
  const detailURL = await row
    .getByRole("link", { name: /领取人执行详情/ })
    .getAttribute("href");
  const detailsPage = await page.context().newPage();
  await detailsPage.goto(new URL(detailURL, page.url()).href);
  await detailsPage
    .getByRole("heading", { name: "创作任务执行详情" })
    .waitFor();
  await detailsPage.getByText("暂无创作作品").waitFor();
  await detailsPage.close();
  await row.getByRole("button", { name: "看用户端" }).click();
  const preview = page.getByRole("dialog", { name: "浏览器创作验收" });
  await preview
    .getByText("卡点、歌词字幕、冬日氛围", { exact: true })
    .waitFor();
  await preview.getByText(/禁止刷赞；禁止用 AI 工具生成/).waitFor();
  await preview.getByText(/2026-12-06 23:59/).waitFor();
  await preview.getByRole("button", { name: "预览附件 1" }).click();
  await gallery
    .getByRole("img", { name: photo.name })
    .evaluate((el) => el.decode());
  await gallery.getByRole("button", { name: "关闭" }).click();
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await preview.getByRole("button", { name: "复制话题" }).click();
  assert.equal(
    await page.evaluate(() => navigator.clipboard.readText()),
    "#冬日新歌 #卡点",
  );
  const downloadRoute = "**/api/v1/files/" + fileID + "/download";
  const downloadFailure = async (route) => {
    return route.fulfill({
      status: 503,
      json: { msg: "暂时无法获取素材，请稍后重试" },
    });
  };
  await page.route(downloadRoute, (route) =>
    route.fulfill({
      json: {
        code: 0,
        data: {
          storage: "tos",
          url: new URL("/fixture-creative.png", page.url()).href,
        },
      },
    }),
  );
  await page
    .context()
    .route("**/fixture-creative.png", (route) =>
      route.fulfill({ body: "fixture", contentType: "text/plain" }),
    );
  await page.route(downloadRoute, downloadFailure, { times: 2 });
  await preview.getByRole("button", { name: "下载素材 1" }).click();
  await preview
    .getByRole("alert")
    .filter({ hasText: "暂时无法获取素材" })
    .waitFor();
  await screenshot("creative-file-notice", preview);
  await preview.getByRole("button", { name: "关闭提示" }).click();
  await preview.getByRole("button", { name: "下载素材 1" }).click();
  const tab = page.waitForEvent("popup");
  await preview.getByRole("button", { name: "重试", exact: true }).click();
  const opened = await tab;
  await opened.waitForURL("**/fixture-creative.png");
  await opened.close();
  await page.unroute(downloadRoute);
  await screenshot("creative-preview", preview);
  await preview.getByRole("button", { name: "关闭预览" }).click();
  await row.getByRole("button", { name: "修改", exact: true }).click();
  const edit = page
    .locator("dialog[open]")
    .filter({ has: page.getByRole("heading", { name: "修改创作任务" }) });
  const title = edit.getByLabel("任务标题", { exact: true });
  const save = edit.getByRole("button", { name: "保存并通知" });
  assert.ok(
    await edit.evaluate((el) => !el.closest("table")),
    "编辑表单不应继承列表操作栏的布局",
  );
  const editViewport = page.viewportSize();
  const titleBox = await title.boundingBox();
  const labelBox = await edit
    .getByText("任务标题", { exact: true })
    .boundingBox();
  assert.ok(
    labelBox.x + labelBox.width <= titleBox.x &&
      Math.abs(labelBox.y - titleBox.y) < titleBox.height,
  );
  const material = edit.getByRole("group", { name: "可用素材" });
  await material
    .getByRole("button", { name: "预览附件 1" })
    .locator("img")
    .evaluate((el) => el.decode());
  await screenshot("creative-edit-task", edit);
  await page.setViewportSize({ width: 320, height: 568 });
  await title.fill("");
  await save.click();
  await edit.getByText("请填写任务标题", { exact: true }).waitFor();
  await title.fill("浏览器创作验收");
  await material.getByRole("button", { name: "移除附件 1" }).click();
  await edit.getByLabel("文案", { exact: true }).fill("修改后的发布文案");
  assert.ok(await edit.evaluate((el) => el.scrollWidth <= el.clientWidth));
  const footer = await save.boundingBox();
  assert.ok(footer.y >= 0 && footer.y + footer.height <= 568);
  await screenshot("creative-edit-task-mobile", edit);
  const editResponse = page.waitForResponse(
    (r) => r.request().method() === "POST" && r.url().endsWith("/edit"),
  );
  await save.click();
  const edited = await editResponse;
  assert.equal(edited.status(), 200);
  assert.deepEqual(edited.request().postDataJSON().files, []);
  await edit.waitFor({ state: "hidden" });
  await page.getByText("创作任务已更新", { exact: true }).waitFor();
  await page.setViewportSize(editViewport);
  await photoUpload.dispose();
  await row.getByRole("button", { name: "下架", exact: true }).click();
  const hideTask = page.getByRole("dialog", { name: "下架创作任务" });
  await hideTask.getByText("浏览器创作验收", { exact: true }).waitFor();
  await screenshot("creative-action-confirm", hideTask);
  await hideTask.getByRole("button", { name: "取消", exact: true }).click();
  assert.equal(await row.locator(".creative-state").innerText(), "上架");
  const viewportBeforeConfirm = page.viewportSize();
  await page.setViewportSize({ width: 320, height: 568 });
  await row.getByRole("button", { name: "下架", exact: true }).click();
  const bounds = await hideTask.boundingBox();
  assert.ok(bounds && bounds.x >= 0 && bounds.x + bounds.width <= 320);
  await page.keyboard.press("Escape");
  assert.equal(await hideTask.isVisible(), false);
  assert.ok(
    await row
      .getByRole("button", { name: "下架", exact: true })
      .evaluate((el) => el === document.activeElement),
  );
  await page.setViewportSize(viewportBeforeConfirm);
  for (const [action, state] of [
    ["下架", "下架"],
    ["上架", "上架"],
  ]) {
    await row.getByRole("button", { name: action, exact: true }).click();
    await page
      .getByRole("dialog", { name: action + "创作任务" })
      .getByRole("button", { name: "确认" + action })
      .click();
    await row
      .locator(".creative-state")
      .filter({ hasText: new RegExp("^" + state + "$") })
      .waitFor();
    await page
      .getByRole("status")
      .filter({ hasText: "创作任务已" + state })
      .waitFor();
  }
  await screenshot("1126-creative-tasks");
  await open.click();
  await dialog.getByRole("button", { name: "选择项目" }).click();
  await dialog.getByRole("button", { name: "后会有期", exact: true }).click();
  await dialog.getByLabel("任务标题").fill("奖励平台验收");
  await dialog
    .getByLabel("参与方式")
    .fill("抖音和小红书都发布，按小红书点赞核算。");
  await dialog.getByLabel("小红书", { exact: true }).check();
  await rewardPlatform.getByLabel("仅小红书核算奖励").check();
  await submit.click();
  const xhsRow = page.getByRole("row").filter({ hasText: "奖励平台验收" });
  await xhsRow.getByText("仅小红书核算奖励", { exact: true }).waitFor();
  await page.getByText("创作任务已新建并上架", { exact: true }).waitFor();
  page.off("dialog", dismissUnexpected);
  assert.deepEqual(nativeDialogs, []);
}
