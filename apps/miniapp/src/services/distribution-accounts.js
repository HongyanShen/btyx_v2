const platforms = [
  { key: "dy", name: "抖音" },
  { key: "xhs", name: "小红书" },
];

function accountGroups(result) {
  const groups = platforms.map((platform) => {
    const rows = result.accounts.filter((row) => row.platform === platform.key);
    const approved = rows.filter((row) => row.status === "approved");
    return {
      ...platform,
      rows,
      count: rows.length,
      approved: approved.length,
      remaining: approved.reduce((sum, row) => sum + row.remaining, 0),
      slots: Array.from(
        { length: Math.max(0, result.limit - rows.length) },
        (_, i) => i,
      ),
    };
  });
  return {
    groups,
    limit: result.limit,
    dailyLimit: result.daily_limit,
    remaining: Math.max(...groups.map((group) => group.remaining)),
  };
}

module.exports = { accountGroups };
