const { platformLabels } = require("../../services/labels");

function accountGroups(platforms, options = []) {
  return [
    ...new Set([...platforms, ...options.map((row) => row.platform)]),
  ].map((platform) => {
    const required = platforms.includes(platform);
    const rows = options
      .filter((option) => option.platform === platform)
      .map((option) => ({
        ...option,
        reason:
          option.disabled_reason ||
          (!required
            ? "本任务不需要该平台"
            : !option.remaining
              ? "今日名额已用完"
              : ""),
      }))
      .sort((a, b) => Number(!!a.reason) - Number(!!b.reason));
    return {
      platform,
      required,
      label: platformLabels[platform],
      options: rows,
      empty: rows.length === 0,
    };
  });
}

function openAccounts() {
  const selected = {};
  for (const group of this.data.accountGroups) {
    const available = group.options.filter((option) => option.remaining > 0);
    if (group.required && available.length === 1)
      selected[group.platform] = available[0].id;
  }
  this.setData({
    selected,
    choosing: true,
    accountsReady: selectionsReady(this.data.accountGroups, selected),
  });
}

function selectionsReady(groups, selected) {
  return (
    groups.some((group) => group.required) &&
    groups
      .filter((group) => group.required)
      .every((group) =>
        group.options.some(
          (option) =>
            option.id === selected[group.platform] && option.remaining > 0,
        ),
      )
  );
}

function selectAccount(event) {
  if (this.data.claiming || this.data.busy) return;
  const { platform, id } = event.currentTarget.dataset;
  const row = this.data.accountGroups
    .find((group) => group.platform === platform)
    ?.options.find((option) => option.id === id);
  if (!row || row.reason) return;
  const selected = { ...this.data.selected, [platform]: id };
  this.setData({
    selected,
    accountsReady: selectionsReady(this.data.accountGroups, selected),
  });
}

function closeAccounts() {
  if (!this.data.claiming && !this.data.busy) this.setData({ choosing: false });
}

module.exports = { accountGroups, openAccounts, selectAccount, closeAccounts };
