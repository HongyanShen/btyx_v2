const { request } = require("../../services/request");
const {
  hasSession,
  isCurrentSession,
  openLogin,
  pendingSession,
  tokenKey,
} = require("../../services/session");
const { EnrollmentStatus } = require("../../services/generated/enums");
const {
  activePlaybackRows,
  workbenchCards,
  workTabs,
  playbackWeeks,
} = require("../../services/work-view");
const { taskDeadline } = require("../../services/task-progress");
const { scenes, subscribeTasks } = require("../../services/subscriptions");
const subscriptionTemplates = scenes.tasks;

Page({
  data: {
    loading: true,
    error: "",
    signedIn: false,
    showPlayback: false,
    showSubscription: false,
    pendingTasks: 0,
    playbackMessage: "",
    tasks: [],
    selected: "",
    tabs: workTabs([]),
  },

  onShow() {
    this.visible = true;
    this.checkSubscription();
    return this.load();
  },

  onHide() {
    this.visible = false;
    this.refreshing = null;
    this.loadVersion = (this.loadVersion || 0) + 1;
    clearInterval(this.deadlineTimer);
    clearTimeout(this.creativeTimer);
  },

  onUnload() {
    this.onHide();
  },

  onPullDownRefresh() {
    return this.load().finally(() => wx.stopPullDownRefresh());
  },

  async load() {
    if (this.refreshing) return this.refreshing;
    const version = this.loadVersion = (this.loadVersion || 0) + 1;
    this.refreshing = this.loadRecords(version).finally(() => {
      if (version === this.loadVersion) this.refreshing = null;
    });
    return this.refreshing;
  },

  async loadRecords(version) {
    clearInterval(this.deadlineTimer);
    clearTimeout(this.creativeTimer);
    this.setData({ loading: true, error: "" });
    try {
      await pendingSession();
      if (version !== this.loadVersion) return;
      this.setData({ signedIn: hasSession() });
      if (!hasSession()) return;

      const token = wx.getStorageSync(tokenKey);
      const [distribution, creative, member] = await Promise.allSettled([
        request("/assignments"),
        request("/creative/catalog"),
        request("/me"),
      ]);
      if (version !== this.loadVersion) return;
      if (!isCurrentSession(token)) throw new Error("登录状态已变化，请重试");
      this.records = distribution.value || [];
      this.works = creative.value?.mine || [];
      const failed = [];
      if (distribution.status === "rejected") failed.push("分发任务");
      if (creative.status === "rejected") failed.push("创作任务");
      if (member.status === "rejected") failed.push("账号信息");
      const weeks = playbackWeeks(this.records);
      const next = activePlaybackRows(weeks)
        .filter(({ pending, deadline, late }) => pending && deadline && !late)
        .sort((a, b) => Date.parse(a.deadline) - Date.parse(b.deadline))[0];
      const playbackMessage = next
        ? "最近截止 " + next.deadlineLabel
        : weeks.pendingTasks
          ? "还有 " + weeks.pendingTasks + " 条待交播放数据"
          : "查看各任务的截图截止时间";

      this.setData({
        error: failed.length ? failed.join("、") + "加载失败，请重试" : "",
        showPlayback:
          member.value?.status === EnrollmentStatus.EnrollmentApproved &&
          (weeks.last.rows.length > 0 ||
            weeks.current.rows.length > 0 ||
            weeks.older.length > 0),
        pendingTasks: weeks.pendingTasks,
        playbackMessage,
      });
      this.updateCards();
      if (this.visible) {
        this.startCountdowns();
        this.scheduleCreativeUpdate();
      }
    } catch (error) {
      if (version !== this.loadVersion) return;
      this.cards = [];
      this.works = [];
      this.records = [];
      this.setData({ tasks: [], tabs: workTabs([]), showPlayback: false });
      if (hasSession()) this.setData({ error: error.message });
      else this.setData({ signedIn: false });
    } finally {
      if (version === this.loadVersion && !hasSession()) {
        this.records = [];
        this.works = [];
        this.cards = [];
        this.setData({
          tasks: [],
          selected: "",
          tabs: workTabs([]),
          showPlayback: false,
        });
      }
      if (version === this.loadVersion) this.setData({ loading: false });
    }
  },

  checkSubscription() {
    if (!wx.getSetting) return;
    wx.getSetting({
      withSubscriptions: true,
      success: ({ subscriptionsSetting }) => {
        const { mainSwitch, itemSettings = {} } = subscriptionsSetting || {};
        this.setData({
          showSubscription:
            mainSwitch === false ||
            subscriptionTemplates.some((id) => itemSettings[id] === "reject"),
        });
      },
    });
  },

  async subscribe() {
    if (this.subscribing) return;
    this.subscribing = true;
    try {
      await subscribeTasks();
      this.checkSubscription();
    } finally {
      this.subscribing = false;
    }
  },

  openLogin,

  select(event) {
    this.setData({ selected: event.currentTarget.dataset.value });
    this.filter();
  },

  updateCards() {
    this.cards = workbenchCards(this.records, this.works);
    this.setData({ tabs: workTabs(this.cards) });
    this.filter();
  },

  startCountdowns() {
    const now = Date.now();
    const active = this.records.filter(record => Date.parse(record.expires_at) > now && taskDeadline(record, now));
    if (!active.length) return;
    const nextExpiry = Math.min(...active.map(record => Date.parse(record.expires_at)));
    this.deadlineTimer = setInterval(() => {
      if (Date.now() >= nextExpiry) {
        this.load();
        return;
      }
      const patch = {};
      this.data.tasks.forEach((card, index) => {
        if (!card.deadline) return;
        const current = taskDeadline({ expires_at: card.sortDeadline });
        if (current) patch[`tasks[${index}].deadline.remaining`] = current.remaining;
      });
      if (Object.keys(patch).length) this.setData(patch);
    }, 1000);
  },

  scheduleCreativeUpdate() {
    const now = Date.now();
    let next = Infinity;
    for (const { task, status } of this.works) {
      const times = status === "linked"
        ? [Date.parse(task.reward_at), Date.parse(task.reward_until) + 1]
        : [Date.parse(task.ends_at)];
      for (const time of times) if (time > now && time < next) next = time;
    }
    if (Number.isFinite(next)) {
      this.creativeTimer = setTimeout(() => {
        this.updateCards();
        this.scheduleCreativeUpdate();
      }, Math.min(next - now, 2147483647));
    }
  },

  filter() {
    const { selected } = this.data;
    const tasks = (this.cards || []).filter(task => !selected || task.status === selected);
    this.setData({ tasks });
  },

  openPlayback() {
    this.navigate("/subpackages/task/playback/index");
  },

  open(event) {
    const { url } = event.currentTarget.dataset;
    if (url && !this.data.loading && hasSession()) this.navigate(url);
  },

  navigate(url) {
    if (this.navigating) return;
    this.navigating = true;
    wx.navigateTo({
      url,
      fail: () => wx.showToast({ title: "页面打开失败，请重试", icon: "none" }),
      complete: () => {
        this.navigating = false;
      },
    });
  },

  goHome() {
    wx.switchTab({ url: "/pages/home/index" });
  },
});
