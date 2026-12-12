const test = require("node:test");
const assert = require("node:assert/strict");
const { loadIncentives } = require("../src/services/incentives");
test("每种激励详情读取后台配置的说明", async t => {
  const previous = global.wx;
  t.after(() => {global.wx=previous});
  const rules = {hot:true,quality:true,volume:true,hot_description:"爆款说明",quality_description:"优质说明",volume_description:"接单说明"};
  global.wx = {getStorageSync:()=>"session", request({success}) {success({statusCode:200,data:{code:0,data:{rules}}})}};
  for (const key of ["hot","quality","volume"]) {
    const [row] = await loadIncentives(key);
    assert.equal(row.description,rules[key+"_description"]);
  }
});
