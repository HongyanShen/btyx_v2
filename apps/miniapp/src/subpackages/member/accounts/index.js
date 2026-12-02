const { request, post, tokenKey } = require("../../../services/request");
const { accountGroups } = require("../../../services/distribution-accounts");
const {
  isCurrentSession,
  pendingSession,
} = require("../../../services/session");

Page({
  data: {
    groups: [],
    platformIndex: 0,
    group: null,
    value: "",
    adding: false,
    busy: false,
    loading: true,
    error: "",
    actionError: "",
    removing: null,
  },

  onShow() {
    return this.load();
  },

  async load() {
    const loadID = (this.loadID || 0) + 1;
    this.loadID = loadID;
    this.setData({ loading: true, error: "" });
    await pendingSession();
    if (loadID !== this.loadID) return;
    const token = wx.getStorageSync(tokenKey);
    if (this.owner && !isCurrentSession(this.owner)) {
      this.setData({
        groups: [],
        group: null,
        adding: false,
        value: "",
        removing: null,
        actionError: "",
      });
    }
    this.owner = token;
    try {
      const result = await request("/me/accounts");
      if (loadID !== this.loadID || !isCurrentSession(token)) return;
      const summary = accountGroups(result);
      const group = summary.groups[this.data.platformIndex];
      this.setData({
        ...summary,
        group,
        adding: this.data.adding && !!group.slots.length,
      });
    } catch (error) {
      if (loadID === this.loadID)
        this.setData({ error: error.message, group: null, groups: [] });
    } finally {
      if (loadID === this.loadID) this.setData({ loading: false });
    }
  },

  select(event) {
    if (this.data.busy) return;
    const index = Number(event.currentTarget.dataset.index);
    this.setData({
      platformIndex: index,
      group: this.data.groups[index],
      adding: false,
      value: "",
      actionError: "",
      removing: null,
    });
  },

  showForm() {
    if (!this.data.busy && this.data.group?.slots.length)
      this.setData({ adding: true, actionError: "" });
  },

  cancelForm() {
    if (!this.data.busy)
      this.setData({ adding: false, value: "", actionError: "" });
  },

  input(event) {
    this.setData({ value: event.detail.value, actionError: "" });
  },

  async bind() {
    const value = this.data.value.trim();
    if (this.data.busy || !value || !this.data.adding) return;
    this.setData({ busy: true, actionError: "" });
    try {
      await post("/me/accounts", { platform: this.data.group.key, value });
      this.setData({ value: "", adding: false });
      await this.load();
    } catch (error) {
      this.setData({ actionError: error.message });
    } finally {
      this.setData({ busy: false });
    }
  },

  remove(event) {
    if (this.data.busy) return;
    const row = this.data.group.rows.find(
      (item) => item.id === event.currentTarget.dataset.id,
    );
    if (!row || row.status === "pending") return;
    this.setData({ removing: row, actionError: "" });
    if (row.status === "rejected" && !row.remove_reason)
      return this.confirmRemove();
  },

  dismiss() {
    if (!this.data.busy) this.setData({ removing: null, actionError: "" });
  },

  async confirmRemove() {
    const row = this.data.removing;
    if (this.data.busy || !row || row.remove_reason) return;
    this.setData({ busy: true, actionError: "" });
    try {
      await post("/me/accounts/" + encodeURIComponent(row.id) + "/remove", {});
      this.setData({ removing: null });
      await this.load();
    } catch (error) {
      this.setData({ actionError: error.message });
    } finally {
      this.setData({ busy: false });
    }
  },
});
