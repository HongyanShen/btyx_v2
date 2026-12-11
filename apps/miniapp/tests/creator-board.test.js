const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function moduleAt(file, globals) {
  const source = fs.readFileSync(path.join(__dirname, "../src", file), "utf8");
  vm.runInNewContext(source, globals);
}

const rows = Array.from({length: 30}, (_, i) => ({
  user_id: "u" + i, nickname: "旧昵称" + i, masked_name: "张*", masked_phone: "138****1234", count: 30 - i, award_fen: "100",
}));

test("激励说明与邀请好友共用顶部卡片，奖励标准和月榜使用普通卡片", () => {
  const detail = fs.readFileSync(path.join(__dirname, "../src/subpackages/member/incentives/index.wxml"), "utf8");
  const invitation = fs.readFileSync(path.join(__dirname, "../src/subpackages/member/invite/index.wxml"), "utf8");
  for (const template of [detail, invitation]) {
    assert.match(template, /class="invite-hero">\s*<text class="invite-title">[^<]+<\/text>\s*<text class="invite-copy">/);
  }
  const cards = [...detail.matchAll(/<view class="([^"]+)"/g)]
    .filter(([, classes]) => classes.split(/\s+/).includes("card"));
  assert.equal(cards.length, 2);
});

test("首页领奖台展示脱敏姓名、手机号和名次", () => {
  const home = fs.readFileSync(path.join(__dirname, "../src/pages/home/index.wxml"), "utf8");
  const podium = home.slice(home.indexOf('class="incentive-top"'), home.indexOf("</navigator>", home.indexOf('class="incentive-top"')));
  const fields = [...podium.matchAll(/{{winner\.(\w+)}}/g)].map(match => match[1]);
  assert.deepEqual([...new Set(fields)].sort(), ["maskedName", "maskedPhone", "place"]);
  assert.doesNotMatch(podium, /<image\b/);
});

test("首页领奖台按二一三排列，保留名次并兼容不足三人的月榜", async () => {
  const data = { month:"2026-11", published:true, rules:{hot:true, top_n:30, hot_fen:["100","50","20"]}, board:{hot:rows} };
  const scope = { module:{exports:{}}, require: () => ({request:async()=>data, formatFen:()=>"1.00"}) };
  moduleAt("services/incentives.js",scope);
  for (const [count, expected] of [[30,[2,1,3]],[2,[2,1]],[1,[1]],[0,[]]]) {
    data.board.hot=rows.slice(0,count);
    const [mode]=await scope.module.exports.loadIncentives();
    assert.deepEqual(Array.from(mode.top, x=>x.place),expected);
    assert.ok(mode.top.every(row => row.maskedName === "张*" && row.maskedPhone === "138****1234"));
    const [detail] = await scope.module.exports.loadIncentives("hot");
    assert.ok(detail.ranks.every(row => row.maskedName === "张*" && row.maskedPhone === "138****1234"));
  }
});

test("详情按后台 Top N 截断，开发者工具示例也遵守当前配置", async () => {
  const original = rows.slice(0, 3);
  const data = { month:"2026-11", published:true, rules:{hot:true, top_n:10, hot_fen:["100","50","20"]}, board:{hot:original} };
  const scope = {
    module:{exports:{}}, require: () => ({request:async()=>data, formatFen:()=>"1.00"}),
    wx: {
      getAccountInfoSync:()=>({miniProgram:{envVersion:"develop"}}),
      getDeviceInfo:()=>({platform:"devtools"}),
      getStorageSync:()=>({month:data.month, boards:{hot:{source:"u0,u1,u2", extra:rows.slice(3)}}}),
    },
  };
  moduleAt("services/incentives.js", scope);
  for (const limit of [10, 4, 3, 20]) {
    data.rules.top_n=limit;
    const [mode]=await scope.module.exports.loadIncentives("hot");
    assert.equal(mode.ranks.length,limit);
  }
  scope.wx.getDeviceInfo=()=>({platform:"ios"});
  const [mode]=await scope.module.exports.loadIncentives("hot");
  assert.equal(mode.ranks.length,3);
});

test("排行榜首屏五名，触底依次追加，最后一页不重复，返回页面保留进度", async () => {
  let page;
  moduleAt("subpackages/member/incentives/index.js",{
    Page: p=>{page=p;},
    require:()=>({loadIncentives:async()=>[{key:"hot",ranks:rows.slice(0,13)}]}),
  });
  page.setData=(patch,callback)=>{
    for (const [key,value] of Object.entries(patch)) {
      const index=key.match(/^visibleRanks\[(\d+)\]$/);
      if (index) page.data.visibleRanks[Number(index[1])]=value;
      else page.data[key]=value;
    }
    callback?.();
  };
  page.onLoad({mode:"hot"});
  await page.onShow();
  assert.equal(page.data.visibleRanks.length,5);
  page.onReachBottom();
  assert.equal(page.data.visibleRanks.length,10);
  await page.onShow();
  assert.equal(page.data.visibleRanks.length,10);
  page.onReachBottom();
  page.onReachBottom();
  assert.deepEqual(Array.from(page.data.visibleRanks,x=>x.user_id),rows.slice(0,13).map(x=>x.user_id));
  assert.equal(page.data.hasMore,false);
});

test("奖励档位与已发布名次分别显示实物、现金和历史金额", async () => {
  const gift = {type:"physical", name:"保温杯", quantity:"2", unit:"个"};
  const cash = {type:"cash", name:"奖金", amount_fen:"123", unit:"元"};
  const data = {rules:{hot:true,top_n:3,hot_prizes:[gift,cash,{}],hot_fen:["0","123","100"]},
    board:{hot:[{prize:cash,award_fen:"123"},{prize:gift,award_fen:"0"},{award_fen:"100"}]}};
  const scope={module:{exports:{}},require:()=>({request:async()=>data,formatFen:require("../src/services/money").formatFen})};
  moduleAt("services/incentives.js",scope);
  const [detail]=await scope.module.exports.loadIncentives("hot");
  assert.deepEqual(Array.from(detail.tiers,x=>x.reward),["保温杯 2 个","奖金 1.23 元","金额 1.00 元"]);
  assert.deepEqual(Array.from(detail.ranks,x=>x.award),["奖金 1.23 元","保温杯 2 个","金额 1.00 元"]);
});

test("奖励梯度可超过旧固定档数，首页只预览三档", async () => {
  const cash = {type:"cash",name:"金额",amount_fen:"100",unit:"元"};
  const gift = {type:"physical",name:"纪念杯",quantity:"1",unit:"个"};
  const data = { rules: {hot:true,volume:true,top_n:10,
    hot_prizes:[cash,cash,cash,gift],hot_fen:["100","100","100"],
    volume_tiers:[10,30,50,80].map(threshold=>({threshold,prize:cash})),
    ten_fen:"2000",thirty_fen:"8000",
  }};
  const scope = {module:{exports:{}},require:()=>({request:async()=>data,formatFen:()=>"1.00"})};
  moduleAt("services/incentives.js",scope);
  const modes = await scope.module.exports.loadIncentives();
  for (const mode of modes) {
    assert.equal(mode.tiers.length,3);
    assert.equal(mode.remainingTiers,1);
  }

  const [volume] = await scope.module.exports.loadIncentives("volume");
  const [hot] = await scope.module.exports.loadIncentives("hot");
  assert.deepEqual(Array.from(volume.tiers,x=>x.label),["满 10 条","满 30 条","满 50 条","满 80 条"]);
  assert.equal(hot.tiers[3].reward,"纪念杯 1 个");
});

test("激励详情能展开额外档位，创作者和邀请详情都显示说明", async () => {
  let page;
  const tiers = Array.from({length:6},(_,i)=>({label:"档位"+i}));
  moduleAt("subpackages/member/incentives/index.js",{
    Page:p=>{page=p;},
    require:()=>({loadIncentives:async()=>[{key:"volume",tiers,ranks:[]}]}),
  });
  page.setData=patch=>Object.assign(page.data,patch);
  page.onLoad({mode:"volume"});
  await page.onShow();
  assert.equal(page.data.visibleTiers.length,4);
  page.toggleTiers();
  assert.equal(page.data.visibleTiers.length,6);
  page.toggleTiers();
  assert.equal(page.data.visibleTiers.length,4);

  for (const name of ["incentives","invite"]) {
    const template = fs.readFileSync(path.join(__dirname,"../src/subpackages/member",name,"index.wxml"),"utf8");
    assert.match(template,/最终解释权归平台所有/);
  }
});
