import assert from "node:assert/strict";

// Intercept TOS requests and save content only when the isolated suite passes a title.
export async function mockDirectUpload(
  page,
  {
    uploadID = "browser-upload",
    transferStatus = 204,
    beforeConfirm,
    file = {
      name: "browser-upload.png",
      mimeType: "image/png",
      buffer: Buffer.from(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jQa0AAAAASUVORK5CYII=",
        "base64",
      ),
    },
  } = {},
) {
  const sequence = [];
  const origin = new URL(page.url()).origin;
  await page.route("**/api/v1/files/uploads", async (route) => {
    const input = route.request().postDataJSON();
    assert.equal(input.name, file.name);
    assert.equal(input.media_type, file.mimeType);
    assert.equal(input.size, file.buffer.length);
    sequence.push("metadata");
    await route.fulfill({
      json: {
        code: 0,
        msg: "",
        data: {
          id: uploadID,
          url: `${origin}/test-tos-upload`,
          fields: { key: "test/uploads/source.png", policy: "mock-policy" },
          completed: false,
          expires_at: new Date(Date.now() + 600_000).toISOString(),
        },
      },
    });
  });

  await page.route("**/test-tos-upload", async (route) => {
    const headers = route.request().headers();
    assert.ok(!headers.authorization, "Business authorization leaked to TOS");
    assert.ok(!headers.cookie, "Business cookies leaked to TOS");
    const form = route.request().postDataBuffer().toString("latin1");
    assert.ok(form.includes('name="policy"'));
    assert.ok(form.indexOf('name="file"') > form.indexOf('name="policy"'));
    sequence.push("tos");
    await route.fulfill({ status: transferStatus });
  });

  await page.route(`**/api/v1/files/${uploadID}/complete`, async (route) => {
    await beforeConfirm?.();
    sequence.push("confirmed");
    await route.fulfill({
      json: {
        code: 0,
        msg: "",
        data: {
          id: uploadID,
          name: file.name,
          media_type: file.mimeType,
          size: file.buffer.length,
        },
      },
    });
  });

  const ticketRoute = `**/api/v1/files/${uploadID}/download*`;
  const video = file.mimeType === "video/mp4";
  let ready = false;
  const poster =
    "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jQa0AAAAASUVORK5CYII=";
  await page.route(ticketRoute, (route) =>
    route.fulfill({
      json: {
        code: 0,
        data: {
          name: file.name,
          media_type: file.mimeType,
          storage: "tos",
          url: `${origin}/test-tos-media/${uploadID}`,
          ...(video &&
          new URL(route.request().url()).searchParams.get("view") === "preview"
            ? {
                preview_state: ready ? "ready" : "running",
                url: ready ? `${origin}/test-tos-media/${uploadID}` : "",
                poster_url: ready ? poster : "",
              }
            : {}),
        },
      },
    }),
  );
  const mediaRoute = `**/test-tos-media/${uploadID}`;
  await page.route(mediaRoute, (route) =>
    route.fulfill({ body: file.buffer, contentType: file.mimeType }),
  );

  return {
    sequence,
    video,
    poster,
    file,
    markReady() {
      ready = true;
    },
    async dispose(keepMedia = false) {
      await page.unroute("**/api/v1/files/uploads");
      await page.unroute("**/test-tos-upload");
      await page.unroute(`**/api/v1/files/${uploadID}/complete`);
      if (!keepMedia) {
        await page.unroute(ticketRoute);
        await page.unroute(mediaRoute);
      }
    },
  };
}

export async function verifyDirectUpload(page, options = {}) {
  const { saveTitle } = options;
  const { sequence, video, poster, file, markReady, dispose } =
    await mockDirectUpload(page, options);
  const marketingSection = page
    .locator(".sidebar details")
    .filter({ has: page.locator('a[href="/tasks"]') });
  if (!(await marketingSection.evaluate((el) => el.open)))
    await marketingSection.locator("summary").click();
  const previousWorkspace = await page
    .locator("#admin-workspace")
    .elementHandle();
  await page.getByRole("link", { name: "分发任务", exact: true }).click();
  await page.waitForFunction((node) => !node.isConnected, previousWorkspace);
  await previousWorkspace.dispose();
  await page.getByRole("button", { name: "上传营销内容", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "新建任务 · 营销分发" });
  await dialog
    .getByRole("radio", { name: video ? "视频" : "图文", exact: true })
    .check();
  await dialog.locator('input[type="file"]').setInputFiles(file);
  const preview = dialog.getByRole("button", {
    name: "预览附件 1",
    exact: true,
  });
  if (video) {
    assert.equal(
      await dialog.locator('input[type="file"]').getAttribute("multiple"),
      "",
    );
    const mode = dialog.getByLabel("发布文案", { exact: true });
    await mode.selectOption("each");
    const caption = dialog.getByRole("textbox", {
      name: "第 1 条视频的发布文案",
    });
    await caption.fill("首条视频独立文案");
    assert.equal(await dialog.getByLabel("分发语").isVisible(), false);
    await mode.selectOption("same");
    assert.equal(await caption.count(), 0);
    assert.equal(await dialog.getByLabel("分发语").isVisible(), true);
    await preview.getByText("转码中", { exact: true }).waitFor();
    assert.equal(
      await preview.locator("video, img, .attachment-play").count(),
      0,
    );
  } else {
    await preview.locator("img").evaluate((image) => image.decode());
  }
  await preview.click();
  const gallery = page.getByRole("dialog", { name: "附件预览" });
  await gallery.getByText(file.name, { exact: true }).waitFor();
  if (video) {
    await gallery.getByText("转码中", { exact: true }).waitFor();
    assert.equal(await gallery.locator("video").getAttribute("src"), null);
    assert.equal(await gallery.locator("video").isVisible(), false);
    markReady();
    await gallery.locator("video").waitFor({ state: "visible" });
    assert.equal(await gallery.locator("video").getAttribute("poster"), poster);
  }
  await gallery.getByRole("button", { name: "关闭", exact: true }).click();
  if (video) {
    await preview.locator("img").evaluate((image) => image.decode());
    await preview.locator(".attachment-play").waitFor();
  }
  assert.deepEqual(sequence, ["metadata", "tos", "confirmed"]);
  if (saveTitle) {
    await dialog.getByLabel("任务标题", { exact: true }).fill(saveTitle);
    await dialog.getByLabel("分发语").fill("浏览器验收分发语");
    await dialog.getByRole("button", { name: "上传到内容池" }).click();
    await page.getByText("已加入营销内容池", { exact: true }).waitFor();
  } else {
    await dialog
      .getByRole("button", {
        name: video ? "移除 " + file.name : "移除",
        exact: true,
      })
      .click();
    assert.equal(await preview.count(), 0);
    await dialog.getByRole("button", { name: /^取\s*消$/ }).click();
  }
  await dispose(!!saveTitle);
}

export async function recordVideoFixture(page) {
  const fixture = await page.evaluate(async () => {
    const canvas = document.createElement("canvas");
    canvas.width = 320;
    canvas.height = 180;
    const drawing = canvas.getContext("2d");
    const stream = canvas.captureStream(15);
    const recorder = new MediaRecorder(stream, { mimeType: "video/mp4" });
    const chunks = [];
    const recorded = new Promise((resolve) => {
      recorder.addEventListener("dataavailable", (event) =>
        chunks.push(event.data),
      );
      recorder.addEventListener("stop", () => resolve(new Blob(chunks)));
    });
    recorder.start();
    const draw = () => {
      drawing.fillStyle = "#27446a";
      drawing.fillRect(0, 0, 320, 180);
      drawing.fillStyle = "#dedcee";
      drawing.font = "24px sans-serif";
      drawing.fillText("Playback preview", 54, 96);
    };
    draw();
    const frames = setInterval(draw, 65);
    await new Promise((resolve) => setTimeout(resolve, 1300));
    recorder.stop();
    clearInterval(frames);
    stream.getTracks().forEach((track) => track.stop());
    return Array.from(new Uint8Array(await (await recorded).arrayBuffer()));
  });

  return Buffer.from(fixture);
}
