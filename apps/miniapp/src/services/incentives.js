const { request } = require("./request");
const { formatFen } = require("./money");

function rewardParts(prize, legacyFen) {
  if (prize?.type === "physical") return [prize.name, prize.quantity + " " + prize.unit];
  const fen = prize?.amount_fen ?? legacyFen;
  if (!fen || fen === "0") return ["", "—"];
  return [prize?.name || "金额", formatFen(fen) + " 元"];
}

function simulatorRanks(month, mode, publishedRows) {
  if (typeof wx === "undefined" ||
      wx.getAccountInfoSync?.().miniProgram?.envVersion !== "develop" ||
      wx.getDeviceInfo?.().platform !== "devtools") return null;

  const preview = wx.getStorageSync("creator-board-preview");
  const board = preview?.boards?.[mode];
  if (!publishedRows.length || preview?.month !== month ||
      board?.source !== publishedRows.map(row => row.user_id).join(",") ||
      !Array.isArray(board.extra) || !board.extra.length) return null;

  return publishedRows.concat(board.extra);
}

async function loadIncentives(detailKey) {
  const data = await request("/creator-incentives");
  const r = data.rules;
  return ["hot", "volume", "quality"]
    .filter((key) => r[key] && (!detailKey || key === detailKey))
    .map((key) => {
      const info = {
        hot: [
          "月度爆款创作者",
          "运营根据当月作品表现指定入选创作者和名次。",
        ],
        volume: [
          "持续接单激励",
          "分发和创作任务均计入当月有效完成数。跨平台只计一条，每人领取当月达到的最高档。",
        ],
        quality: ["优质内容创作者", "运营根据当月内容质量指定入选创作者和名次。"],
      }[key];
      const legacy = r[key + "_fen"] || [];
      const prizes = r[key + "_prizes"];
      const tiers = key === "volume"
        ? Array.isArray(r.volume_tiers)
          ? r.volume_tiers.map(({ threshold, prize }) => ["满 " + threshold + " 条", prize])
          : [["满 10 条", r.ten_prize, r.ten_fen], ["满 30 条", r.thirty_prize, r.thirty_fen]]
        : (Array.isArray(prizes) ? prizes : legacy).map((_, i) => [
            "第 " + (i + 1) + " 名",
            prizes?.[i],
            legacy[i],
          ]);
      const displayedTiers = detailKey ? tiers : tiers.slice(0, 3);
      const publishedRows = data.board?.[key] || [];
      const preview = detailKey && simulatorRanks(data.month, key, publishedRows);
      const boardLimit = data.board_rules?.top_n || r.top_n;
      const ranks = (preview || publishedRows)
        .slice(0, detailKey ? boardLimit : Math.min(3, boardLimit))
        .map((row, i) => detailKey
          ? { ...row, maskedName: row.masked_name || "—", maskedPhone: row.masked_phone || "—", place: i + 1, award: rewardParts(row.prize, row.award_fen).join(" ").trim() }
          : { user_id: row.user_id, maskedName: row.masked_name || "—", maskedPhone: row.masked_phone || "—", place: i + 1 });
      return {
        key,
        title: r[key + "_name"] || info[0],
        boardTitle: data.board_rules?.[key + "_name"] || info[0],
        description: r[key + "_description"] ?? info[1],
        remainingTiers: tiers.length - displayedTiers.length,
        tiers: displayedTiers.map(([label, prize, fen]) => {
          const [name, quantity] = rewardParts(prize, fen);
          return { label, name, quantity, reward: [name, quantity].join(" ").trim() };
        }),
        month: data.month,
        ...(detailKey ? { ranks, preview: ranks.length > publishedRows.length } : {
          top: [ranks[1], ranks[0], ranks[2]].filter(Boolean),
        }),
        published: data.published,
      };
    });
}
module.exports = { loadIncentives };
