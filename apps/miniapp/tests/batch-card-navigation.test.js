const test = require("node:test");
const assert = require("node:assert/strict");
const { distributionCard } = require("../src/services/marketing-tasks");
test("批次卡片直达预览素材详情并保留领取批次", () => {
  const card = distributionCard({id:"preview",batch_id:"batch",price_fen:"100",platforms:["dy"]});
  const page = new URL(card.url, "https://app.local");
  assert.equal(page.searchParams.get("task"), "preview");
  assert.equal(page.searchParams.get("batch"), "batch");
});
