const { platformLabels } = require("../../services/labels");

function accountGroups(platforms, options = []) {
  return platforms.map(platform => {
    const rows = options.filter(option => option.platform === platform);
    return { platform, label: platformLabels[platform], options: rows, empty: rows.length === 0 };
  });
}

function openAccounts() {
  const selected = {};
  for (const group of this.data.accountGroups) {
    const available = group.options.filter(option => option.remaining > 0);
    if (available.length === 1) selected[group.platform] = available[0].id;
  }
  this.setData({ selected, choosing: true, accountsReady: selectionsReady(this.data.accountGroups, selected) });
}

function selectionsReady(groups, selected) {
  return !!groups.length && groups.every(group =>
    group.options.some(option => option.id === selected[group.platform] && option.remaining > 0));
}

function selectAccount(event) {
  if (this.data.claiming || this.data.busy) return;
  const { platform, id } = event.currentTarget.dataset;
  const selected = { ...this.data.selected, [platform]: id };
  this.setData({ selected, accountsReady: selectionsReady(this.data.accountGroups, selected) });
}

function closeAccounts() {
  if (!this.data.claiming && !this.data.busy) this.setData({ choosing: false });
}

module.exports = { accountGroups, openAccounts, selectAccount, closeAccounts };
