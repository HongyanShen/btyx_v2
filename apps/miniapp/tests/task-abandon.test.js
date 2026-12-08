const assert = require("node:assert/strict");
const test = require("node:test");

test("分发和创作的放弃弹窗使用同一条确认文案，点取消留在任务页", async (t) => {
  const { Page, wx } = global;
  t.after(() => Object.assign(global, { Page, wx }));

  let page;
  global.Page = (definition) => { page = definition; };
  const prompts = [];
  global.wx = {
    async showModal(options) {
      prompts.push(options.content);
      return { confirm: false, cancel: true };
    },
  };

  for (const kind of ["detail", "creative"]) {
    require("../src/subpackages/task/" + kind + "/index");
    await page.cancelTask();
  }
  assert.deepEqual(prompts, Array(2).fill("放弃后会释放领取名额，本次任务不予结算"));
});
