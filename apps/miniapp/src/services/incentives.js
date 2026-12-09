const { request } = require("./request");
const { formatFen } = require("./money");

function amount(value) {
  return formatFen(value).replace(/\.00$/, "");
}

async function loadIncentives() {
  const data = await request("/creator-incentives");
  const r = data.rules;
  return ["hot", "volume", "quality"]
    .filter((key) => r[key])
    .map((key) => {
      const info = {
        hot: [
          "月度爆款创作者",
          "单条视频点赞、评论、收藏合计达到 " +
            r.hot_threshold +
            " 算一条爆款。跨平台取最高值，按爆款条数评定。",
        ],
        volume: [
          "持续接单激励",
          "分发和创作任务均计入当月有效完成数。跨平台只计一条，每人领取当月达到的最高档。",
        ],
        quality: ["优质内容创作者", "运营根据当月发布的视频质量评定最终名次。"],
      }[key];
      const tiers =
        key === "volume"
          ? [
              ["满 10 条", r.ten_fen],
              ["满 30 条", r.thirty_fen],
            ]
          : r[key + "_fen"].map((fen, i) => ["第 " + (i + 1) + " 名", fen]);
      const ranks = (data.board?.[key] || [])
        .slice(0, r.top_n)
        .map((row, i) => ({
          ...row,
          place: i + 1,
          award: amount(row.award_fen),
        }));
      return {
        key,
        title: info[0],
        description: info[1],
        tiers: tiers.map(([label, fen]) => ({ label, amount: amount(fen) })),
        month: data.month,
        ranks,
        top: ranks.slice(0, 3),
        published: data.published,
      };
    });
}
module.exports = { loadIncentives, amount };
