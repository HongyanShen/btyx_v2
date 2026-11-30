const { marketingBusinessDate } = require("../../../services/marketing-tasks");
const day = (value) => marketingBusinessDate(Date.parse(value));
const { request, post, newKey } = require("../../../services/request");
const { formatFen } = require("../../../services/money");
const { platformLabels } = require("../../../services/labels");
const { taskView, taskBrief } = require("./presentation");
const {
  chooseImage,
  upload,
  saveMaterial,
} = require("../../../services/files");
const { publicationLink } = require("../detail/presentation");
const { catalogCard, creativeWorkStatus } = require("../../../services/creative-catalog");
const platformName = (p) => platformLabels[p];
function filteredCatalog(catalog, keyword) {
  const query = keyword.trim().toLowerCase();
  const matches = (task) => [task.title, task.kind, task.requirements, task.platformNames]
    .some((field) => field.toLowerCase().includes(query));
  return {
    tasks: catalog.tasks.filter(matches),
    mine: catalog.mine.filter((work) => matches(work.task)),
  };
}
function workView(w) {
  const { paid = false, label } = creativeWorkStatus(w);
  return {
    ...w,
    task: taskView(w.task),
    label,
    paid,
    links: (w.links || []).map((l) => {
      const tier =
        l.likes === null || w.task.combined_likes
          ? undefined
          : [...w.task.tiers].reverse().find((t) => t.likes <= l.likes);
      return {
        ...l,
        label: platformName(l.platform),
        reward:
          l.likes === null || w.task.combined_likes
            ? ""
            : tier
              ? "奖励 ¥" + formatFen(tier.reward_fen)
              : "未达奖励档",
      };
    }),
    earnings: (w.earnings || []).map((e) => ({
      ...e,
      amount: formatFen(e.amount_fen),
      date: day(e.eligible_at),
    })),
  };
}
const { subscribe } = require("../../../services/subscriptions");

Page({
  data: {
    loading: true,
    error: "",
    busy: false,
    work: null,
    task: null,
    mine: [],
    tasks: [],
    files: [],
    localMedia: {},
    copy: "",
    urls: {},
    platformRows: [],
    mineOnly: false,
    catalogPage: false,
    briefPage: false,
    briefSteps: ["领取任务", "交作品给运营审", "审核通过后发布", "交发布链接"],
    materialNames: {},
    savedFiles: {},
    savingFile: "",
    copiedTopics: "",
    manualCopy: false,
    keyword: "",
    steps: [],
  },
  onLoad(query) {
    this.query = query;
    this.focusAction = !!query.work && query.focus === "action";
    const mineOnly = query.mine === "1";
    const catalogPage = !mineOnly && !query.task && !query.work;
    this.setData({ mineOnly, catalogPage, briefPage: !!query.task && !query.work });
  },
  onShow() {
    const title = this.data.catalogPage ? "营销分发" : this.data.briefPage ? "创作任务" : "我的创作任务";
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
          (w) => w.id === this.query.work || w.task.id === this.query.task,
        ) || null;
      const t = w?.task || tasks.find((t) => t.id === this.query.task) || null;
      if ((this.query.work || this.query.task) && !t)
        throw new Error("任务已下架或无法访问");
      let rows = { tasks: [], mine: this.data.mineOnly ? mine : [] };
      if (this.data.catalogPage) {
        const worksByTask = new Map(mine.map((work) => [work.task.id, work]));
        this.catalog = {
          tasks: tasks.map((task) => {
            const work = worksByTask.get(task.id);
            return catalogCard(work?.task || task, work);
          }),
          mine: mine.filter((work) => !work.paid),
        };
        rows = filteredCatalog(this.catalog, this.data.keyword);
      }
      this.setData({
        ...rows,
        work: w,
        task: t,
        brief: this.data.briefPage && t ? taskBrief(t) : null,
        online: catalog.online,
        limit: catalog.limit,
        used: catalog.used,
        allowMixedClaims: catalog.allow_mixed_claims !== false,
        creativeBlocked: catalog.allow_mixed_claims === false && !!catalog.claimed_distribution_today,
        error: "",
        platformRows: (t?.platforms || []).map((p) => ({
          id: p,
          label: platformName(p),
        })),
        steps: ["领取", "交作品审核", "审核通过", "发布交链接", "兑奖", "结算"],
        stage: w?.paid ? 6 : w
          ? {
              draft: 1,
              pending: 1,
              rejected: 1,
              approved: 3,
              linked: 4,
              rewarded: 5,
            }[w.status]
          : 0,
      });
      if (this.data.briefPage && t?.files?.length) this.loadMaterialNames(t.files);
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
  async loadMaterialNames(ids) {
    await Promise.all(ids.filter((id) => !this.data.materialNames[id]).map(async (id) => {
      try {
        const ticket = await request("/files/" + id + "/download");
        if (ticket.name) this.setData({ ["materialNames." + id]: ticket.name });
      } catch {
        // The download button retries with a fresh ticket.
      }
    }));
  },
  copyTopics() {
    const topics = this.data.brief.clipboardText;
    wx.setClipboardData({
      data: topics,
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
    this.openRelated("task", this.data.task.id);
  },
  openWork() {
    this.openRelated("work", this.data.work.id);
  },
  search(e) {
    this.filter(e.detail.value);
  },
  clearSearch() {
    this.filter("");
  },
  filter(keyword) {
    const rows = this.catalog ? filteredCatalog(this.catalog, keyword) : {};
    this.setData({ keyword, ...rows });
  },
  select(e) {
    const { task, work } = e.currentTarget.dataset;
    wx.navigateTo({
      url:
        "/subpackages/task/creative/index?" +
        (work ? "work=" + work : "task=" + task),
    });
  },
  async act(fn) {
    if (this.data.busy) return;
    this.setData({ busy: true, actionError: "" });
    try {
      await fn();
      await this.load();
    } catch (e) {
      this.setData({ actionError: e.message });
    } finally {
      this.setData({ busy: false });
    }
  },
  claim() {
    if (this.data.work) return this.openWork();
    if (!this.data.online || this.data.creativeBlocked || this.data.used >= this.data.limit) return;
    return this.act(async () => {
      this.key = this.key || newKey();
      const id = await post(
        "/creative/tasks/" + this.data.task.id + "/claim",
        {},
        this.key,
      );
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
    this.setData({ busy: true, actionError: "" });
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
      this.setData({ actionError: e.message });
    } finally {
      this.setData({ busy: false });
    }
  },
  submit() {
    return this.act(async () => {
      if (!this.data.files.length || !this.data.copy.trim()) throw new Error("请提交作品和发布文案");
      if (wx.requestSubscribeMessage) await subscribe("creative");
      return post("/creative/works/" + this.data.work.id + "/submit", {
        revision: this.data.work.revision,
        copy_text: this.data.copy,
        files: this.data.files,
      });
    });
  },
  submitLinks() {
    return this.act(async () => {
      const links = this.data.task.platforms.map((platform) => {
        const url = publicationLink(platform, this.data.urls[platform] || "");
        if (!url)
          throw new Error("请填写" + platformName(platform) + "的作品链接");
        return { platform, url };
      });
      if (wx.requestSubscribeMessage) await subscribe("screenshots");
      await post("/creative/works/" + this.data.work.id + "/links", { links });
    });
  },
  evidence(e) {
    const platform = e.currentTarget.dataset.platform;
    return this.act(async () => {
      if (wx.requestSubscribeMessage) await subscribe("creative");
      const src = await chooseImage();
      const screenshot = await upload(src);
      await post("/creative/works/" + this.data.work.id + "/evidence", {
        platform,
        screenshot,
      });
      this.setData({ ["localMedia." + screenshot]: { src } });
    });
  },
  async save(e) {
    const id = e.currentTarget.dataset.id;
    if (this.data.savingFile) return;
    this.setData({ savingFile: id, actionError: "" });
    try {
      await saveMaterial(id);
      this.setData({ ["savedFiles." + id]: true });
      wx.showToast({ title: "已保存到相册", icon: "success" });
    } catch (e) {
      wx.showToast({ title: e.message, icon: "none" });
    } finally {
      this.setData({ savingFile: "" });
    }
  },
  distribution() {
    const pages = getCurrentPages();
    if (
      [
        "subpackages/task/today/index",
        "subpackages/task/market/index",
      ].includes(pages[pages.length - 2]?.route)
    )
      wx.navigateBack();
    else wx.redirectTo({ url: "/subpackages/task/market/index" });
  },
});
