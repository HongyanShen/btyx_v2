import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { chromium } from "playwright-core";

const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  const base = process.env.BTYX_BROWSER_URL;
  const page = await browser.newPage({
    viewport: { width: 1280, height: 900 },
  });
  await page.goto(base + "/login");
  await page.getByLabel("用户名").fill(process.env.BTYX_BROWSER_USER);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.BTYX_BROWSER_PASSWORD);
  await page.getByRole("button", { name: "进入运营后台" }).click();
  await page.waitForURL((url) => url.pathname !== "/login");
  await page.goto(base + "/#/admin/mktapps");
  const multi = page.getByRole("row").filter({ hasText: "— · 13800009003" });
  const multiTags = [
    ["dy-fixture", ["#舞蹈"]],
    ["dy-second", ["#音乐"]],
    ["xhs-fixture", ["未打标签"]],
    ["xhs-second", ["#穿搭"]],
  ];
  async function checkAccountTags(container, accounts = multiTags) {
    for (const [handle, tags] of accounts) {
      const link = container.getByRole("link", { name: handle, exact: true });
      const group = container.getByRole("group", { name: handle, exact: true });
      assert.equal(await group.count(), 1, handle + " 应有自己的标签分组");
      assert.equal(await link.getAttribute("target"), "_blank");
      const accountBox = await link.boundingBox();
      const badges = group.locator(".enrollment-row-tags > span");
      assert.deepEqual(await badges.allTextContents(), tags);
      for (const badge of await badges.all()) {
        const tagBox = await badge.boundingBox();
        assert.ok(
          tagBox.x >= accountBox.x + accountBox.width - 1 &&
            tagBox.y < accountBox.y + accountBox.height &&
            accountBox.y < tagBox.y + tagBox.height,
          handle + " 和所有标签应在同一行",
        );
      }
    }
  }
  await multi.waitFor();
  await checkAccountTags(multi);
  await multi.getByRole("button", { name: "— · 13800009003" }).click();
  const multiProfile = page.getByRole("dialog", { name: "— · 13800009003" });
  await multiProfile.waitFor();
  await checkAccountTags(multiProfile);
  await multiProfile.getByRole("button", { name: "关闭" }).click();
  const directory = path.resolve(
    import.meta.dirname,
    "../../../../../artifacts/screenshots",
  );
  await mkdir(directory, { recursive: true });
  const applicant = page.getByRole("row").filter({ hasText: "周丽 · —" });
  await applicant.getByRole("button", { name: "周丽 · —" }).click();
  const profile = page.getByRole("dialog", { name: "周丽 · —" });
  await profile.getByRole("radio", { name: /创作任务/ }).check();
  await profile.getByText("还没领过创作任务").waitFor();
  await profile.getByRole("radio", { name: /分发任务/ }).check();
  await profile.getByRole("button", { name: "关闭" }).click();
  await applicant.getByRole("button", { name: "去复核" }).click();
  const review = page.getByRole("dialog", { name: /重新复核 周丽 · —/ });
  await review.getByText(/上次拒绝的原因：小红书号近 30 天没有更新/).waitFor();
  assert.ok(await review.getByRole("radio", { name: "25–30 岁" }).isChecked());
  assert.equal(
    await review.getByRole("radio", { name: "无法判断" }).count(),
    0,
  );
  await review.screenshot({
    path: path.join(directory, "enrollment-reapplication.png"),
  });
  await page.setViewportSize({ width: 320, height: 480 });
  const footer = await review.locator("footer").boundingBox();
  assert.ok(footer.y + footer.height <= 480);
  assert.ok(await review.evaluate((el) => el.scrollWidth <= el.clientWidth));
  await review.getByRole("button", { name: "取消" }).click();
  await page.setViewportSize({ width: 1280, height: 900 });
  await applicant.getByRole("button", { name: "去复核" }).click();
  await review.getByRole("radio", { name: "女", exact: true }).check();
  await review.getByRole("button", { name: "复核通过并保存标签" }).click();
  await review.waitFor({ state: "hidden" });
  await applicant.getByText("已通过", { exact: true }).waitFor();
  await multi.getByRole("button", { name: "去复核" }).click();
  const form = page.getByRole("dialog", { name: /复核 .*9003/ });
  assert.equal(
    await form
      .locator(
        "[name^='decision_'], [name='account_id'], [name='review_platform']",
      )
      .count(),
    0,
  );
  assert.equal(await form.getByText("报名的号", { exact: true }).count(), 0);
  await form.screenshot({
    path: path.join(directory, "enrollment-whole-review.png"),
  });
  await form.getByRole("radio", { name: "男", exact: true }).check();
  await form.getByRole("button", { name: "拒绝", exact: true }).click();
  await form.getByText(/请填写驳回原因/).waitFor();
  assert.ok(
    await form.getByRole("radio", { name: "男", exact: true }).isChecked(),
  );
  await form.getByLabel("驳回原因").fill("请补充近期发布记录");
  await form.getByRole("button", { name: "拒绝", exact: true }).click();
  await form.waitFor({ state: "hidden" });
  await multi.getByText("请补充近期发布记录").waitFor();
  await checkAccountTags(multi);
  await page.goto(base + "/users/manage");
  const active = page.getByRole("row").filter({ hasText: "portrait-multi" });
  const activeTags = [["portrait-multi", ["#音乐", "#舞蹈"]]];
  for (const width of [1280, 320]) {
    await page.setViewportSize({ width, height: 800 });
    await checkAccountTags(active, activeTags);
    await active.getByRole("button", { name: "详情", exact: true }).click();
    const details = page.getByRole("dialog", { name: "分发员详情" });
    await details.waitFor();
    await checkAccountTags(details, activeTags);
    await details.getByRole("button", { name: "关闭", exact: true }).click();
  }
} finally {
  await browser.close();
}
