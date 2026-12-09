const {
  canUseLocalDemo,
  isCurrentSession,
  localLogin,
  openLogin,
  tokenKey,
} = require("../../services/session");
const {
  distributionPreviews,
  loadMarketingTasks,
  marketingBusinessDate,
  taskSnapshotMaxAgeMs,
} = require("../../services/marketing-tasks");
const { formatFen } = require("../../services/money");
const { homeGuide, marketingTaskStatus } = require("./guide");
const { homeTasks } = require("./tasks");
const { EnrollmentStatus } = require("../../services/generated/enums");
const config = require("../../services/config");

const { openTaskCard, promptTaskEnrollment } = require("../../services/task-preview");

Page({
  openTaskCard,
  promptTaskEnrollment,
  data: {
    loading: true,
    guidePending: false,
    error: "",
    hasContent: false,
    user: null,
    guide: homeGuide(null),
    distributionGuide: homeGuide(null),
    previewGroups: [],
    morePreviews: false,
    previewMode: false,
    showPreviewEmpty: false,
    groups: [],
    claimed: [],
    available: [],
    expanded: "",
    creativeError: "",
    today: null,
    referencePrice: formatFen(config.marketingReferencePriceFen),
    localDemo: false,
    entries: [
      { key: "ai", label: "AI选品带货", soon: true },
      { key: "video", label: "达人切片", soon: true },
      { key: "camera", label: "素人拍素材", soon: true },
      { key: "marketing", label: "营销分发", soon: false },
      { key: "ranking", label: "收益榜", soon: true },
    ],
  },

  onShow() {
    if (this.data.incentiveTab) this.loadIncentives();
    require("../../services/notification-badge").refreshBadge();
    if (this.wasHidden && this.overview && !this.overview.completedAt) this.overview = null;
    this.wasHidden = false;
    this.setData({ confirmingGuide: true });
    return this.load();
  },

  onHide() {
    this.wasHidden = true;
    if (this.data.guidePending) this.setData({ guidePending: false });
  },

  onUnload() {
    this.onHide();
    this.overview = null;
  },

  matchesOverview() {
    const overview = this.overview;
    if (!overview || overview.date !== marketingBusinessDate()) return false;

    const token = wx.getStorageSync(tokenKey) || "";
    return overview.token === token || isCurrentSession(overview.token);
  },

  recentOverview() {
    if (!this.matchesOverview()) return;
    const { pending, completedAt } = this.overview;
    if (!completedAt || Date.now() - completedAt < taskSnapshotMaxAgeMs) return pending;
  },

  async load() {
    const sameContext = this.matchesOverview();
    if (sameContext && !this.overview.completedAt) {
      await this.overview.pending.catch(() => {});
      return;
    }

    if (!sameContext) {
      this.setData({
        loading: true,
        user: null,
        today: null,
        guide: homeGuide(null),
        distributionGuide: homeGuide(null),
        previewGroups: [], morePreviews: false, previewMode: false, showPreviewEmpty: false,
        groups: [], claimed: [], available: [], expanded: "", creativeError: "",
      });
    }
    this.setData({ error: "" });
    const overview = {
      token: wx.getStorageSync(tokenKey) || "",
      date: marketingBusinessDate(),
      pending: loadMarketingTasks({ includeCreative: true }),
    };
    this.overview = overview;

    try {
      const { user, hasContent, today, priceFen, dailyLimit = 1, used = today ? 1 : 0,
        groups: distributionGroups, nextCursor, creativeOnline, distributionBlocked = false, assignments, creativeCatalog, creativeError } = await overview.pending;
      if (this.overview !== overview) return;

      overview.token = wx.getStorageSync(tokenKey) || "";
      overview.completedAt = Date.now();
      const { groups, claimed, available } = homeTasks(assignments, creativeCatalog);
      const previewMode = !!user && user.status !== EnrollmentStatus.EnrollmentApproved;
      const previewGroups = previewMode ? distributionPreviews(distributionGroups) : [];
      this.setData({
        loading: false,
        confirmingGuide: false,
        user,
        previewGroups,
        previewMode,
        morePreviews: previewMode && !!nextCursor,
        showPreviewEmpty: previewMode && !previewGroups.length && !available.length && !claimed.length && !creativeError,
        dailyLimit, used, creativeOnline,
        distributionBlocked,
        distributionGuide: homeGuide(user, today, distributionBlocked),
        guide: homeGuide(user, today, distributionBlocked, groups),
        groups, claimed, available,
        expanded: groups.some((group) => group.kind === this.data.expanded && group.rows.length > 1) ? this.data.expanded : "",
        creativeError: creativeError || "",
        creativeUsed: creativeCatalog?.used || 0,
        creativeLimit: creativeCatalog?.limit ?? 1,
        creativeBlocked: creativeCatalog?.allow_mixed_claims === false && !!creativeCatalog.claimed_distribution_today,
        today: today
          ? { ...today, cardStatus: marketingTaskStatus(today) }
          : null,
        localDemo: !user && canUseLocalDemo(),
        hasContent,
        referencePrice: formatFen(priceFen || config.marketingReferencePriceFen),
      });
      if (this.data.guidePending) {
        this.setData({ guidePending: false });
        this.followGuide();
      }
    } catch (error) {
      if (this.overview !== overview) return;
      this.overview = null;
      this.setData({
        loading: false,
        confirmingGuide: false,
        guidePending: false,
        error: error.message,
        user: null,
        guide: homeGuide(null),
        distributionGuide: homeGuide(null),
        previewGroups: [], morePreviews: false, previewMode: false, showPreviewEmpty: false,
        groups: [], claimed: [], available: [], expanded: "", creativeError: "",
        today: null,
        hasContent: false,
        localDemo: canUseLocalDemo(),
      });
    }
  },

  async demoLogin() {
    try {
      await localLogin();
      await this.load();
    } catch (error) {
      this.setData({ error: error.message });
    }
  },

  goEnrollment() {
    wx.navigateTo({ url: "/subpackages/member/enrollment/index" });
  },

  goAgreement() {
    wx.navigateTo({ url: "/subpackages/member/agreement/index" });
  },

  onPullDownRefresh() {
    this.load().finally(() => wx.stopPullDownRefresh());
  },

  marketing() {
    wx.navigateTo({url:"/subpackages/task/market/index"});
  },

  async loadIncentives() {
    this.setData({ incentiveLoading: true, incentiveError: "" });
    try {
      this.setData({
        incentives: await require("../../services/incentives").loadIncentives(),
      });
    } catch (e) {
      this.setData({ incentiveError: e.message });
    } finally {
      this.setData({ incentiveLoading: false });
    }
  },
  chooseFeed(e) {
    const incentiveTab = e.currentTarget.dataset.tab === "incentives";
    this.setData({ incentiveTab });
    if (incentiveTab) this.loadIncentives();
  },
  openTodayTask() {
    wx.navigateTo({
      url: "/subpackages/task/today/index",
      fail: () => wx.showToast({ title: "任务详情打开失败，请重试", icon: "none" }),
    });
  },

  openAssignment() {
    const { today } = this.data;
    if (!today) {
      return;
    }

    const section = today.cardStatus.section
      ? `&section=${today.cardStatus.section}`
      : "";
    wx.navigateTo({
      url: `/subpackages/task/detail/index?id=${today.id}${section}`,
    });
  },

  followGuide() {
    if (this.data.loading || this.data.confirmingGuide) {
      this.setData({ guidePending: true });
      return;
    }

    if (this.data.error) {
      this.load();
      return;
    }

    if (this.data.guide.action === "resume") {
      const [first] = this.data.groups;
      if (this.data.groups.length === 1 && !this.data.creativeError) {
        if (first.rows.length === 1) {
          wx.navigateTo({ url: first.rows[0].url });
          return;
        }
        this.setData({ expanded: first.kind });
      }
      wx.nextTick(() => wx.pageScrollTo({ selector: "#home-resume", duration: 180 }));
      return;
    }
    this.followDistribution();
  },

  toggleGroup(event) {
    const { kind } = event.currentTarget.dataset;
    this.setData({ expanded: this.data.expanded === kind ? "" : kind });
  },

  selectStep(event) {
    if (event.currentTarget.dataset.step === 2 && this.data.previewMode) return this.openTodayTask();
    if (event.currentTarget.dataset.step === 3 && this.data.guide.action === "resume") this.followGuide();
  },

  followDistribution() {
    switch (this.data.distributionGuide.action) {
      case "enrollment":
        this.goEnrollment();
        break;
      case "agreement":
        this.goAgreement();
        break;
      case "assignment":
        this.openAssignment();
        break;
      case "tasks":
        this.openTodayTask();
        break;
      case "creative":
        wx.navigateTo({ url: "/subpackages/task/creative/index?mine=1" });
        break;
      case "blocked":
        this.marketing();
        break;
      case "login":
        openLogin();
        break;
    }
  },

  soon() {
    wx.showToast({ title: "即将上线，敬请期待", icon: "none" });
  },
});
