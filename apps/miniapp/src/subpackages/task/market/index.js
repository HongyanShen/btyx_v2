const { distributionCards, memberClaimReason, buttonReason } = require("../../../pages/home/recommendations");
const { loadGroupPage, loadMarketingTasks } = require("../../../services/marketing-tasks");
const { marketingTaskStatus } = require("../../../services/marketing-task-status");
const { EnrollmentStatus } = require("../../../services/generated/enums");
const { formatFen } = require("../../../services/money");
const { marketingReferencePriceFen } = require("../../../services/config");
const { catalogCard, creativeWorkStatus, taskView } = require("../../../services/creative-catalog");
const { request, tokenKey } = require("../../../services/request");
const { isCurrentSession } = require("../../../services/session");

const offerURL = "/subpackages/task/today/index";

function creativeRows(catalog) {
  const mine = catalog.mine.map((work) => {
    const state = creativeWorkStatus(work);
    return { paid: state.paid, status: work.status, card: catalogCard(taskView(work.task), work, state) };
  });
  const claimed = new Map(mine.filter((row) => row.status !== "cancelled").map(({ card }) => [card.id, card]));
  return {
    tasks: catalog.tasks.map((task) => {
      const card = catalogCard(taskView(task), null, null, task.account_options || catalog.account_options);
      return !card.noAccount && (!card.claim_limit || card.claimed < card.claim_limit) ? card : claimed.get(task.id) || card;
    }),
    mine: mine.filter((row) => !row.paid).map((row) => row.card),
  };
}

function filterCreative(rows, keyword) {
  const query = keyword.trim().toLowerCase();
  const matches = (card) => [card.title, card.kind, card.requirements, card.platformNames]
    .some((value) => value?.toLowerCase().includes(query));
  const tasks = rows.tasks.filter(matches);
  const mine = rows.mine.filter(matches);
  return { tasks, mine, hasMine: mine.length > 0, showCreativeEmpty: tasks.length === 0 && (!query || mine.length === 0) };
}

function distributionCard({ user, today, hasContent, distributionBlocked, dailyLimit = 1, used = 0 }) {
  const mayClaim = user?.status === EnrollmentStatus.EnrollmentApproved && user.consented &&
    !user.blocked && !distributionBlocked && used < dailyLimit && hasContent;
  if (today) {
    const status = marketingTaskStatus(today);
    const section = status.section ? "&section=" + status.section : "";
    const currentURL = "/subpackages/task/detail/index?id=" + encodeURIComponent(today.id) + section;
    return mayClaim
      ? { message: `今天已领 ${used} / ${dailyLimit} 条`, button: "再领一条", url: offerURL, currentURL }
      : { ...status, url: currentURL, currentURL };
  }

  let message = `每天 ${dailyLimit} 条`;
  if (user?.blocked) message = "账号已暂停领取";
  else if (distributionBlocked) message = "今天已领创作任务，当天只能选一类";
  else if (used >= dailyLimit) message = "今日已无领取名额";
  else if (user && user.status !== EnrollmentStatus.EnrollmentApproved) message = "可预览任务和费用";
  else if (!user?.consented) message = "确认当前协议后可领取";
  else if (!hasContent) message = "暂无可领取任务";
  return { message, button: mayClaim ? "领取任务" : "查看详情", url: offerURL };
}

function enrollmentGate(user) {
  const url = "/subpackages/member/enrollment/index";
  if (!user) return { title: "报名审核通过后可领取任务", button: "去登录", url: "/subpackages/member/login/index" };
  if (user.status === EnrollmentStatus.EnrollmentPending)
    return { title: "报名审核中", button: "查看进度", url };
  if (user.status === EnrollmentStatus.EnrollmentRejected)
    return { title: "报名没通过", reason: user.reason, button: "修改资料，重新报名", url };
  return null;
}

const { openTaskCard, promptTaskEnrollment } = require("../../../services/task-preview");

Page({
  ignoreUnavailable() {},
  openTaskCard,
  promptTaskEnrollment,
  data: {
    loading: true,
    error: "",
    creativeOnline: false,
    creativeTab: false,
    keyword: "",
    matches: true,
    sort: "收益高",
    sorts: ["收益高", "最新", "名额多"],
  },
  onLoad(options) {
    this.setData({ creativeTab: options.tab === "creative" });
  },
  switchTab(event) {
    const creativeTab = event.currentTarget.dataset.tab === "creative";
    if (this.data.creativeOnline && creativeTab !== this.data.creativeTab) {
      this.setData({ creativeTab });
      if (creativeTab) return this.loadCreative();
    }
  },
  onShow() {
    return this.load();
  },
  onPullDownRefresh() {
    return this.load().finally(() => wx.stopPullDownRefresh());
  },
  async load() {
    const revision = this.loadRevision = (this.loadRevision || 0) + 1;
    try {
      const overview = await loadMarketingTasks({home:true});
      if (revision !== this.loadRevision) return;
      const { today, user, priceFen, creativeOnline, dailyLimit = 1 } = overview;
      const card = distributionCard(overview);
      this.distributionFeed = { options: overview.accountOptions || [], memberReason: memberClaimReason(user), cursor: overview.homeCursor, cards: [] };
      this.appendDistribution(overview.homeGroups || []);
      const previewGroups = this.matchingCards(this.data.keyword);
      this.searchText = ["今日营销分发", "分发任务", "图文 视频 素材 抖音 小红书 发布链接", today?.title,
        today?.task_code, today?.body, card.message, card.button].join(" ").toLowerCase();
      this.setData({
        creativeTab: !!creativeOnline && this.data.creativeTab,
        card,
        gate: today ? null : enrollmentGate(user),
        previewMode: !today && !!user && user.status !== EnrollmentStatus.EnrollmentApproved,
        previewGroups,
        hasPreviews: previewGroups.length > 0,
        morePreviews: !!overview.homeCursor,
        dailyLimit,
        creativeOnline: !!creativeOnline,
        price: today && card.url === card.currentURL
          ? today.price : formatFen(priceFen || marketingReferencePriceFen),
        matches: this.match(this.data.keyword),
        error: "",
        loading: false,
      });
      if (this.data.creativeTab) await this.loadCreative();
    } catch (error) {
      if (revision === this.loadRevision) this.setData({ error: error.message, loading: false });
    }
  },
  async loadCreative() {
    const revision = this.loadRevision;
    if (this.creativeRevision === revision) return;
    this.creativeRevision = revision;
    const token = wx.getStorageSync(tokenKey);
    this.setData({ creativeLoading: true, creativeError: "" });
    try {
      const catalog = await request("/creative/catalog");
      if (revision !== this.loadRevision) return;
      if (!isCurrentSession(token)) throw new Error("登录状态已变化，请重新加载");
      this.creativeRows = creativeRows(catalog);
      this.setData({
        ...filterCreative(this.creativeRows, this.data.keyword),
        online: catalog.online,
        limit: catalog.limit,
        used: catalog.used,
        allowMixedClaims: catalog.allow_mixed_claims !== false,
      });
    } catch (error) {
      if (revision === this.loadRevision) this.setData({ creativeError: error.message });
    } finally {
      if (revision === this.loadRevision) this.setData({ creativeLoading: false });
    }
  },
  appendDistribution(groups) {
    const feed = this.distributionFeed;
    const cards = distributionCards(groups, feed.options, feed.memberReason);
    const known = new Map(feed.cards.map(card => [card.id, card]));
    for (const card of cards) known.set(card.id, {...card, reasonLabel:buttonReason(card.reason)});
    feed.cards = Array.from(known.values());
  },
  matchingCards(keyword) {
    const term = keyword.trim().toLowerCase();
    return (this.distributionFeed?.cards || []).filter(card =>
      [card.title, card.taskCode, card.platformNames, card.kind].join(" ").toLowerCase().includes(term));
  },
  async moreDistribution() {
    const feed = this.distributionFeed;
    if (!feed?.cursor || feed.loading) return;
    feed.loading = true;
    try {
      const page = await loadGroupPage({home:true, homeAfter:feed.cursor});
      if (feed !== this.distributionFeed) return;
      this.appendDistribution(page.home_groups || []);
      feed.cursor = page.home_cursor;
      this.setData({previewGroups:this.matchingCards(this.data.keyword), morePreviews:!!feed.cursor});
    } catch (error) {
      wx.showToast({title:error.message,icon:"none"});
    } finally {
      feed.loading = false;
    }
  },
  match(keyword) {
    return (this.searchText || "").includes(keyword.trim().toLowerCase());
  },
  search(event) {
    this.filter(event.detail.value);
  },
  clearSearch() {
    this.filter("");
  },
  filter(keyword) {
    const rows = this.creativeRows ? filterCreative(this.creativeRows, keyword) : {};
    this.setData({ keyword, previewGroups:this.matchingCards(keyword), matches: this.match(keyword), ...rows });
  },
  chooseSort(event) {
    this.setData({ sort: event.currentTarget.dataset.sort });
  },
  openOffer() {
    wx.navigateTo({ url: offerURL });
  },
  followCard() {
    wx.navigateTo({ url: this.data.card.url });
  },
  openCurrent() {
    wx.navigateTo({ url: this.data.card.currentURL });
  },
});
