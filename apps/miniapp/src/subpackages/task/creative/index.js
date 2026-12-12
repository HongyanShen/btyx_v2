const { accountGroups, openAccounts, closeAccounts, selectAccount } = require("../account-picker");
const { marketingBusinessDate } = require("../../../services/marketing-tasks");
const day = (value) => marketingBusinessDate(Date.parse(value));
const { request, post, newKey } = require("../../../services/request");
const { copyText } = require("../../../services/clipboard");
const { addUnsignedFen, formatFen } = require("../../../services/money");
const { platformLabels } = require("../../../services/labels");
const { taskView, taskBrief, rewardRows, missingTopics } = require("./presentation");
const { upload } = require("../../../services/files");
const { publicationLink } = require("../detail/presentation");
const { creativeWorkStatus } = require("../../../services/creative-catalog");
const platformName = (p) => platformLabels[p];
function workView(w) {
  const { paid = false, label } = creativeWorkStatus(w);
  const earnings = (w.earnings || []).map((entry) => ({
    ...entry,
    amount: formatFen(entry.amount_fen),
    date: day(entry.eligible_at),
  }));
  const base = earnings.find((entry) => !entry.likes_reward);
  const bonus = earnings.find((entry) => entry.likes_reward);
  return {
    ...w,
    task: taskView(w.task),
    label,
    paid,
    base,
    bonus,
    rewardRows: w.status === "rewarded" ? rewardRows(w) : [],
    heldAmount: formatFen(earnings.filter((entry) => !entry.batch_id && !entry.settlement_rejection).reduce((total, entry) => addUnsignedFen(total, entry.amount_fen), "0")),
    totalAmount: formatFen(addUnsignedFen(base?.amount_fen || "0", bonus?.amount_fen || "0")),
  };
}
const { subscribe } = require("../../../services/subscriptions");

const { promptTaskEnrollment } = require("../../../services/task-preview");

Page({
  promptTaskEnrollment,
  data: {
    loading: true,
    error: "",
    busy: "",
    work: null,
    task: null,
    mine: [],
    files: [],
    localMedia: {},
    copy: "",
    urls: {},
    platformRows: [],
    mineOnly: false,
    briefPage: false,
    briefSteps: ["领取任务", "交作品给运营审", "审核通过后发布", "交发布链接", "各平台链接审核通过", "结算"],
    copiedTopics: "",
    manualCopy: false,
    steps: [],
  },
  onLoad(query) {
    this.query = query;
    this.focusAction = !!query.work && query.focus === "action";
    const mineOnly = query.mine === "1";
    if (!mineOnly && !query.task && !query.work) {
      wx.redirectTo({ url: "/subpackages/task/market/index?tab=creative" });
      return;
    }
    this.setData({ mineOnly, briefPage: query.brief === "1" || (!!query.task && !query.work) });
  },
  onShow() {
    if (!this.data.mineOnly && !this.query.task && !this.query.work) return;
    const title = this.data.briefPage ? "创作任务" : "我的创作任务";
    wx.setNavigationBarTitle({ title });
    return this.load();
  },
  onPullDownRefresh() {
    return this.load().finally(() => wx.stopPullDownRefresh());
  },
  async load() {
    try {
      const catalog = await request("/creative/catalog");
      const mine = catalog.mine.map(workView),
        tasks = catalog.tasks.map(taskView);
      const w =
        mine.find(
          (w) => w.id === this.query.work,
        ) || null;
      const settlementException = w?.links?.some((link) => link.visibility === "unavailable");
      const t = w?.task || tasks.find((t) => t.id === this.query.task) || null;
      if ((this.query.work || this.query.task) && !t)
        throw new Error("任务已下架或无法访问");
      const platformRows = (t?.platforms || []).map(platform => {
        const link = w?.links?.find(item => item.platform === platform);
        return { id: platform, label: platformName(platform), link, editable: !link || link.review_status === "rejected" };
      });
      const groups = accountGroups(t?.platforms || [], t?.account_options || catalog.account_options || []);
      this.setData({
        accountGroups: groups,
        choosing: false,
        claimReason: groups.find(group => group.required && group.options.length && group.options.every(option => option.remaining === 0))?.options.find(option => option.disabled_reason)?.disabled_reason || "",
        noAccount: groups.some(group => group.required && !group.options.some(option => option.remaining > 0)),
        mine: this.data.mineOnly ? mine : [],
        work: w,
        task: t,
        brief: this.data.briefPage && t ? taskBrief(t) : null,
        online: catalog.online,
        limit: catalog.limit,
        used: catalog.used,
        allowMixedClaims: catalog.allow_mixed_claims !== false,
        error: "",
        platformRows,
        hasEditableLinks: platformRows.some(row => row.editable),
        steps: ["领取", "交作品审核", "作品审核通过", "发布交链接", "链接审核通过", settlementException ? "结算异常" : "结算"],
        settlementException,
        settlementExceptionTip: catalog.settlement_exception_tip || "",
        appealDays: catalog.appeal_days,
        stage: w?.paid ? 6 : w
          ? {
              draft: 1,
              pending: 2,
              rejected: 1,
              approved: 3,
              links_review: 4,
              links_rejected: 4,
              linked: 5,
              rewarded: 5,
            }[w.status]
          : 0,
      });
      if (w && this.loadedRevision !== w.id + ":" + w.revision) {
        this.setData({ files: w.files || [], copy: w.copy_text || "" });
        this.loadedRevision = w.id + ":" + w.revision;
      }
    } catch (e) {
      this.setData({ error: e.message });
    } finally {
      this.setData({ loading: false }, () => {
        if (this.focusAction && this.data.work && !this.data.error) {
          this.focusAction = false;
          wx.pageScrollTo({ selector: "#work-current", duration: 0 });
        }
      });
    }
  },
  copyTopics() {
    const topics = this.data.brief.clipboardText;
    copyText(topics, {
      success: () => this.setData({ copiedTopics: topics, manualCopy: false }),
      fail: () => this.setData({ copiedTopics: "", manualCopy: true }),
    });
  },
  openRelated(key, id) {
    const pages = getCurrentPages();
    const previous = pages[pages.length - 2];
    if (previous?.route === "subpackages/task/creative/index" && previous.options?.[key] === id) {
      wx.navigateBack();
      return;
    }
    wx.navigateTo({
      url: "/subpackages/task/creative/index?" + key + "=" + encodeURIComponent(id),
      fail: () => wx.showToast({ title: "页面打开失败，请重试", icon: "none" }),
    });
  },
  showBrief() {
    if (this.data.work) {
      wx.navigateTo({ url: "/subpackages/task/creative/index?brief=1&work=" + encodeURIComponent(this.data.work.id) });
      return;
    }
    this.openRelated("task", this.data.task.id);
  },
  openWork() {
    this.openRelated("work", this.data.work.id);
  },
  select(e) {
    const { task, work } = e.currentTarget.dataset;
    wx.navigateTo({
      url:
        "/subpackages/task/creative/index?" +
        (work ? "work=" + work : "task=" + task),
    });
  },
  async act(fn, action = "saving") {
    if (this.data.busy) return;
    this.setData({ busy: action, actionError: "" });
    try {
      await fn();
      await this.load();
    } catch (e) {
      if (this.data.choosing) await this.load();
      this.setData({ actionError: e.message });
    } finally {
      this.setData({ busy: "" });
    }
  },
  openAccounts,
  closeAccounts,
  selectAccount,
  claim() {
    if (this.data.task?.redacted) return promptTaskEnrollment();
    if (this.data.work) return this.openWork();
    if (!this.data.online) return;
    this.openAccounts();
  },
  claimToday() {
    if (!this.data.choosing || !this.data.accountsReady || this.data.busy) return;
    return this.act(async () => {
      const selection = this.data.task.platforms.map(platform => this.data.selected[platform]).join("|");
      if (!this.key || this.claimSelection !== selection) this.key = newKey();
      this.claimSelection = selection;
      const id = await post(
        "/creative/tasks/" + this.data.task.id + "/claim",
        { accounts: this.data.selected },
        this.key,
      );
      this.setData({ choosing: false });
      this.key = "";
      this.openRelated("work", id);
    });
  },
  editCopy(e) {
    this.setData({ copy: e.detail.value });
  },
  editUrl(e) {
    this.setData({
      ["urls." + e.currentTarget.dataset.platform]: e.detail.value,
    });
  },
  async selectFiles() {
    if (this.data.busy) return;
    this.setData({ busy: "uploading", actionError: "" });
    try {
      const selected = await new Promise((resolve, reject) =>
        wx.chooseMedia({
          count: this.data.task.media_type === "video/mp4" ? 1 : 9,
          mediaType: [
            this.data.task.media_type === "video/mp4" ? "video" : "image",
          ],
          success: resolve,
          fail: () => reject(new Error("未选择作品")),
        }),
      );
      const ids = [];
      const localMedia = {};
      for (const file of selected.tempFiles) {
        const id = await upload(file.tempFilePath);
        ids.push(id);
        localMedia[id] = { src: file.tempFilePath, poster: file.thumbTempFilePath || "" };
      }
      this.setData({ files: ids, localMedia });
    } catch (e) {
      if (this.data.choosing) await this.load();
      this.setData({ actionError: e.message });
    } finally {
      this.setData({ busy: "" });
    }
  },
  submit() {
    return this.act(async () => {
      if (!this.data.files.length || !this.data.copy.trim()) throw new Error("请提交作品和发布文案");
      const missing = missingTopics(this.data.task.topics, this.data.copy);
      if (missing.length) throw new Error("发布文案缺少：" + missing.join("、"));
      if (wx.requestSubscribeMessage) await subscribe("creative");
      return post("/creative/works/" + this.data.work.id + "/submit", {
        revision: this.data.work.revision,
        copy_text: this.data.copy,
        files: this.data.files,
      });
    });
  },
  async cancelTask() {
    if (this.data.busy) return;
    const answer = await wx.showModal({ title: "放弃这个任务？", content: ["放弃后会释放领取名额，本次任务不予结算", this.data.work?.cancel_warning].filter(Boolean).join("\n"), confirmText: "确认放弃" });
    if (answer.confirm) return this.act(() => post("/creative/works/" + this.data.work.id + "/cancel", {}));
  },
  submitLinks() {
    return this.act(async () => {
      const links = this.data.platformRows.filter(row => row.editable).map(({ id: platform, link }) => {
        const url = publicationLink(platform, this.data.urls[platform] || "");
        if (!url)
          throw new Error("请填写" + platformName(platform) + "的作品链接");
        return { platform, url, ...(link ? { revision: link.revision } : {}) };
      });
      if (wx.requestSubscribeMessage) await subscribe("creative");
      await post("/creative/works/" + this.data.work.id + "/links", { links });
      this.setData({ urls: {} });
      wx.showToast({ title: "链接已提交", icon: "success" });
      this.focusAction = true;
    }, "links");
  },
});
