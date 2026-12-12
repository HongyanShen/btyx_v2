const { request, post } = require("../../../services/request");
const { copyText } = require("../../../services/clipboard");
const { takeClaimedAssignment, loadMarketingTasks } = require("../../../services/marketing-tasks");
const { doubleFen, formatFen } = require("../../../services/money");
const { isPlaybackReviewed, workCard } = require("../../../services/work-view");
const {
  chooseImage,
  materialTicket,
  upload,
  saveMaterial,
} = require("../../../services/files");
const {
  platformLabels,
  assignmentLabels,
  sourceLabels,
  submissionLabels,
} = require("../../../services/labels");
const {
  AssignmentSource,
  AssignmentStatus,
  SubmissionStatus,
  TaskStep,
} = require("../../../services/generated/enums");
const {
  isClosed,
  taskDeadline,
  beijingDateTime,
  taskProgress,
} = require("../../../services/task-progress");
const {
  executionTimeline,
  presentMaterials,
  publicationLink,
  sharePlaceholder,
  taskRequirements,
} = require("./presentation");

const { subscribe } = require("../../../services/subscriptions");

Page({
  data: {
    loading: true,
    error: "",
    task: null,
    platforms: [],
    links: {},
    screenshots: {},
    localMedia: {},
    screenshotsOpen: false,
    saving: "",
    uploading: "",
    completing: false,
    savingFile: "",
    savingText: "",
    savedFiles: {},
    savedFileCount: 0,
    deadline: null,
    steps: TaskStep,
    openStage: "",
    materials: presentMaterials([]),
    loadingMaterials: false,
    galleryOpen: false,
    galleryIndex: 0,
    refreshingImage: "",
  },

  onLoad(options) {
    this.id = options.id;
    this.reissueOf = options.reissueOf;
    this.reissuePlatform = options.platform;
    this.section = options.section;
    this.drafts = {};
    this.submittedOnLastAttempt = new Set();
  },

  onShow() {
    this.visible = true;
    this.load();
  },

  onHide() {
    this.visible = false;
    clearInterval(this.deadlineTimer);
  },

  onUnload() {
    this.onHide();
    this.unloaded = true;
  },

  async cancelTask() {
    if (this.data.saving) return;
    const answer = await wx.showModal({ title: "放弃这条任务？", content: ["放弃后会释放领取名额，本次任务不予结算", this.data.task?.cancel_warning].filter(Boolean).join("\n"), confirmText: "确认放弃" });
    if (!answer.confirm) return;
    this.setData({ saving: true });
    try {
      await post("/assignments/" + this.id + "/cancel", {});
      await this.load();
    } catch (error) {
      this.setData({ error: error.message });
    } finally {
      this.setData({ saving: false });
    }
  },
  async load() {
    if (this.data.uploading) {
      this.refreshAfterScreenshot = true;
      return;
    }
    if (this.refreshing) {
      return;
    }

    this.refreshing = true;
    clearInterval(this.deadlineTimer);
    this.setData({ loading: true, error: "" });
    try {
      const { task, original } = await this.loadAssignment();
      if (this.unloaded || !task) return;
      this.setData({ canCancel: task.can_cancel, cancelRemaining: task.cancel_remaining ?? null });
      if (task.status === AssignmentStatus.AssignmentSettled) await this.refreshClaimAction();
      const closed = isClosed(task);
      const reissued = task.source === AssignmentSource.SourceReissued;
      const files = [...(task.files || [])];
      const links = {};
      const screenshots = {};
      const platforms = Array.from(task.platforms, (platform) => {
        const submission = task.submissions.find(
          (submission) => submission.platform === platform,
        );
        const invalid =
          submission?.status === SubmissionStatus.SubmissionInvalid;
        const readOnly = closed || !!submission?.settled || !!submission?.settlement_rejection || invalid;
        const reviewed = isPlaybackReviewed(submission?.status);
        const linkLocked = readOnly || reviewed;
        const draft = this.drafts[platform];
        const submittedURL = submission?.url || "";
        const submittedText = submission?.share_text || submittedURL;
        links[platform] =
          (!linkLocked ? draft?.text : undefined) ?? submittedText;
        screenshots[platform] =
          (!readOnly && reviewed && draft?.screenshotURL === submittedURL ? draft?.screenshot : undefined) ??
          submission?.screenshot ??
          "";

        return {
          exceptionOpen: submission?.visibility === "unavailable",
          appealID: (submission?.exception_at && ["approved", "waived", "settled"].includes(submission.status)) ? submission.id : "",
          key: platform,
          label: platformLabels[platform],
          placeholder: sharePlaceholder(platform, platformLabels[platform]),
          submittedURL,
          submittedText,
          submittedScreenshot: submission?.screenshot || "",
          status: submission?.settlement_rejection ? (submission.violation_flagged ? "不予结算 · " : "拒绝入账 · ") + submission.settlement_rejection : submission?.settled
            ? "已结算"
            : submission
              ? submissionLabels[submission.status]
              : "",
          reason: submission?.reason || "",
          rejected: submission?.status === SubmissionStatus.SubmissionRejected,
          reissued: invalid,
          readOnly,
          linkLocked,
          showPlayback: reviewed && !!submittedURL,
        };
      });
      const deadline = taskDeadline(task);
      const summary = workCard(task);
      const progress = taskProgress(task);
      const exceptionOpen = platforms.some((platform) => platform.appealID && platform.exceptionOpen);
      if (exceptionOpen) {
        progress.items = progress.items.map((item, index) => index === progress.items.length - 1 ? { ...item, label: "结算异常", state: "rejected" } : item);
        summary.statusLabel = "结算异常";
      }
      const platformNames = platforms.map((platform) => platform.label);
      const timeline = executionTimeline(progress, platformNames);
      const hasPlaybackPlatforms = platforms.some(
        ({ showPlayback }) => showPlayback,
      );
      const openScreenshots =
        this.section === "screenshots" && hasPlaybackPlatforms;
      const openStage = openScreenshots
        ? TaskStep.StepLinks
        : this.data.task?.timeline?.active === timeline.active
          ? this.data.openStage
          : timeline.active;

      this.setData({
        task: {
          ...task,
          exceptionOpen,
          summary,
          files,
          price: formatFen(task.price_fen),
          dualPlatformPrice:
            platforms.length === 2 ? formatFen(doubleFen(task.price_fen)) : "",
          statusLabel: assignmentLabels[task.status],
          sourceLabel: sourceLabels[task.source],
          showSource: task.source !== AssignmentSource.SourceClaim,
          reissued,
          expired: task.status === AssignmentStatus.AssignmentExpired,
          closed,
          platformText: platformNames.join(" + "),
          appNames: platformNames.join("、"),
          requirements: taskRequirements(task.body),
          contentDone: progress.items[0].state === "done",
          publishDone: progress.items[1].state === "done",
          canSubmitLinks: platforms.some(({ linkLocked }) => !linkLocked),
          hasPlaybackPlatforms,
          playbackDeadline: beijingDateTime(task.playback_deadline),
          progress,
          timeline,
          filesUpdated:
            !!original &&
            JSON.stringify(files) !== JSON.stringify(original.files || []),
          bodyUpdated: !!original && task.body !== original.body,
        },
        platforms,
        links,
        screenshots,
        screenshotsOpen:
          hasPlaybackPlatforms && (openScreenshots || this.data.screenshotsOpen),
        deadline,
        openStage,
      });
      if (!closed && openStage === TaskStep.StepContent) {
        this.loadMaterials(files);
      }
      if (this.visible && deadline && deadline.remaining !== "等待系统确认") {
        this.deadlineTimer = setInterval(() => {
          const current = taskDeadline(task);
          this.setData({ deadline: current });
          if (current?.remaining === "等待系统确认") {
            clearInterval(this.deadlineTimer);
            this.load();
          }
        }, 1000);
      }
    } catch (error) {
      if (!this.unloaded) this.setData({ error: error.message });
    } finally {
      this.refreshing = false;
      if (this.unloaded) return;
      this.setData({ loading: false }, () => {
        const target =
          this.section === "screenshots" && this.data.screenshotsOpen
            ? "screenshots"
            : this.scrollToActiveStage && this.data.openStage
              ? `stage-${this.data.openStage}`
              : "";
        this.section = "";
        this.scrollToActiveStage = false;
        if (target && !this.data.error) {
          wx.pageScrollTo({ selector: `#${target}`, duration: 0 });
        }
      });
    }
  },

  async loadMaterials(files) {
    if (!files.length || this.data.loadingMaterials) {
      return;
    }

    this.setData({ loadingMaterials: true });
    this.materialMetadata ??= new Map();
    const tickets = await Promise.all(
      files.map(async (id) => {
        try {
          const ticket = await materialTicket(id);
          this.materialMetadata.set(id, {
            name: ticket.name,
            media_type: ticket.media_type,
            storage: ticket.storage,
          });
          return ticket;
        } catch {
          return this.materialMetadata.get(id);
        }
      }),
    );
    if (!this.unloaded) {
      const materials = presentMaterials(files, tickets);
      const galleryIndex = Math.min(
        this.data.galleryIndex,
        Math.max(materials.images.length - 1, 0),
      );
      this.setData({
        materials,
        galleryOpen: this.data.galleryOpen && !!materials.images.length,
        galleryIndex,
        loadingMaterials: false,
      });
    }
  },

  toggleStage(event) {
    const selected = event.currentTarget.dataset;
    if (selected.state === "waiting") {
      return;
    }

    const openStage =
      this.data.openStage === selected.stage ? "" : selected.stage;
    this.setData({ openStage });
    if (openStage === TaskStep.StepContent) {
      this.loadMaterials(this.data.task.files);
    }
  },

  goToStage(event) {
    const { stage } = event.currentTarget.dataset;
    this.setData({ openStage: stage }, () => {
      wx.pageScrollTo({ selector: `#stage-${stage}`, duration: 0 });
    });
  },

  imageUnavailable(event) {
    const { index } = event.currentTarget.dataset;
    if (this.data.materials.images[index]?.imageURL) {
      this.setData({ [`materials.images[${index}].imageURL`]: "" });
    }
  },

  openGallery() {
    const { images } = this.data.materials;
    if (!images.length) {
      return;
    }

    this.setData({ galleryOpen: true, galleryIndex: 0 });
    const now = Date.now();
    if (
      this.data.task?.files &&
      images.some(
        ({ imageURL, expiresAt }) => !imageURL || Date.parse(expiresAt) <= now,
      )
    ) {
      return this.loadMaterials(this.data.task.files);
    }
  },

  closeGallery() {
    this.setData({ galleryOpen: false });
  },

  selectGalleryImage(event) {
    if (event.detail?.source === "") {
      return;
    }

    const index = event.detail?.current ?? event.currentTarget?.dataset?.index;
    if (this.data.materials.images[index] && index !== this.data.galleryIndex) {
      this.setData({ galleryIndex: index });
    }
  },

  async retryGalleryImage(event) {
    const { index } = event.currentTarget.dataset;
    const image = this.data.materials.images[index];
    if (!image || this.data.refreshingImage) {
      return;
    }

    this.setData({ refreshingImage: image.id });
    try {
      const ticket = await materialTicket(image.id);
      const refreshed = presentMaterials([image.id], [ticket]).images[0];
      if (!refreshed?.imageURL) {
        throw new Error("图片暂时无法预览");
      }

      if (
        !this.unloaded &&
        this.data.materials.images[index]?.id === image.id
      ) {
        this.setData({
          [`materials.images[${index}].imageURL`]: refreshed.imageURL,
          [`materials.images[${index}].expiresAt`]: refreshed.expiresAt,
        });
      }
    } catch (error) {
      if (!this.unloaded) {
        wx.showToast({ title: error.message, icon: "none" });
      }
    } finally {
      if (!this.unloaded) {
        this.setData({ refreshingImage: "" });
      }
    }
  },

  changeLink(event) {
    const platform = event.currentTarget.dataset.platform;
    const text = event.detail.value;
    this.submittedOnLastAttempt.delete(platform);
    this.drafts[platform] = { ...this.drafts[platform], text };
    this.setData({ [`links.${platform}`]: text });
  },

  async complete(event) {
    if (!this.data.task || this.data.task.closed || this.data.completing) {
      return;
    }

    this.setData({ completing: true });
    try {
      await post(`/assignments/${this.id}/steps`, {
        step: event.currentTarget.dataset.step,
      });
      this.scrollToActiveStage = true;
      await this.load();
    } catch (error) {
      wx.showToast({ title: error.message, icon: "none" });
    } finally {
      this.setData({ completing: false });
    }
  },

  async uploadScreenshot(event) {
    const platform = this.data.platforms.find(
      (item) => item.key === event.currentTarget.dataset.platform,
    );
    if (
      !platform?.showPlayback ||
      platform.readOnly ||
      this.data.loading ||
      this.data.uploading ||
      this.data.saving
    ) {
      return;
    }

    const key = platform.key;
    const retry = event.currentTarget.dataset.retry;
    this.setData({ uploading: key });
    try {
      let id = this.drafts[key]?.screenshot;
      if (retry) {
        if (!id || this.drafts[key].screenshotURL !== platform.submittedURL) return;
      } else {
        const path = await chooseImage();
        id = await upload(path);
        this.drafts[key] = { ...this.drafts[key], screenshot: id, screenshotURL: platform.submittedURL };
        this.setData({ [`screenshots.${key}`]: id, [`localMedia.${id}`]: { src: path } });
      }
      this.setData({ saving: key });
      if (wx.requestSubscribeMessage) await subscribe("screenshots");
      await this.saveSubmission(key, platform.submittedURL, id);
      delete this.drafts[key].screenshot;
      wx.showToast({ title: "播放量截图已提交", icon: "success" });
      this.refreshAfterScreenshot = true;
    } catch (error) {
      if (error.message !== "未选择图片") wx.showToast({ title: error.message, icon: "none" });
    } finally {
      this.setData({ uploading: "", saving: "" });
      if (this.refreshAfterScreenshot && !this.unloaded) {
        this.refreshAfterScreenshot = false;
        await this.load();
      }
    }
  },

  async submitLinks() {
    const { platforms, links, screenshots, saving, uploading, loading } =
      this.data;
    if (saving || uploading || loading) {
      return;
    }

    const editable = platforms.filter(
      ({ key, linkLocked }) => !linkLocked && links[key]?.trim(),
    );
    const toSubmit = editable.filter(
      ({ key, rejected, submittedText }) => rejected || links[key] !== submittedText,
    );

    if (!toSubmit.length) {
      wx.showToast({
        title: editable.length
          ? "链接已提交，等待审核"
          : "请粘贴要提交的平台发布链接",
        icon: "none",
      });
      return;
    }

    const retry = toSubmit.filter(({ key }) => !this.submittedOnLastAttempt.has(key));
    const selected = retry.length ? retry : toSubmit;
    const records = [];
    for (const platform of selected) {
      const text = links[platform.key].trim();
      const url =
        links[platform.key] === platform.submittedText || text === platform.submittedURL
          ? platform.submittedURL
          : publicationLink(platform.key, text);
      if (!url) {
        wx.showToast({
          title: `请粘贴${platform.label}的作品分享链接`,
          icon: "none",
        });
        return;
      }

      records.push({
        platform,
        url,
        text: links[platform.key],
        screenshot: screenshots[platform.key] || "",
      });
    }

    this.setData({ saving: "links" });
    try {
      if (wx.requestSubscribeMessage) await subscribe("links");
      const results = await Promise.allSettled(
        records.map(({ platform, url, screenshot, text }) =>
          this.saveSubmission(platform.key, url, screenshot, text),
        ),
      );
      const errors = [];
      for (const [index, result] of results.entries()) {
        const { platform } = records[index];
        if (result.status === "fulfilled") {
          delete this.drafts[platform.key];
          this.submittedOnLastAttempt.add(platform.key);
        } else {
          errors.push(`${platform.label}：${result.reason.message}`);
        }
      }

      if (errors.length < records.length) {
        await this.load();
      }
      if (errors.length) {
        wx.showToast({ title: errors.join("\n"), icon: "none" });
      } else {
        this.submittedOnLastAttempt.clear();
        wx.showToast({ title: "已提交审核", icon: "success" });
      }
    } finally {
      this.setData({ saving: "" });
    }
  },

  saveSubmission(platform, url, screenshot, shareText) {
    return post(`/assignments/${this.id}/submissions`, {
      platform,
      url,
      screenshot,
      ...(shareText === undefined ? {} : { share_text: shareText }),
    });
  },

  save(event) {
    return this.saveFile(event.currentTarget.dataset.id);
  },

  saveGalleryImage() {
    return this.saveFile(
      this.data.materials.images[this.data.galleryIndex]?.id,
    );
  },

  async saveFile(id) {
    if (!id || this.data.savingFile) {
      return;
    }

    this.setData({ savingFile: id, savingText: "下载中…" });
    try {
      await saveMaterial(id, (attempt) => this.setData({ savingText: "重试 " + attempt + "/3" }));
      const savedFiles = { ...this.data.savedFiles, [id]: true };
      this.setData({
        savedFiles,
        savedFileCount: Object.keys(savedFiles).length,
      });
      wx.showToast({ title: "已保存到相册", icon: "success" });
    } catch (error) {
      wx.showToast({ title: error.message, icon: "none" });
    } finally {
      this.setData({ savingFile: "", savingText: "" });
    }
  },

  copy(event) {
    copyText(event.currentTarget.dataset.value);
  },

  async loadAssignment() {
    let task;
    let original;
    if (this.id) {
      task = takeClaimedAssignment(this.id) || (await request(`/assignments/${this.id}`));
    } else if (this.reissueOf) {
      const assignments = await request("/assignments");
      task = assignments.find(
        (item) =>
          item.source === AssignmentSource.SourceReissued &&
          item.source_id === this.reissueOf &&
          item.platforms.includes(this.reissuePlatform),
      );
      if (!task) {
        if (this.visible) wx.switchTab({ url: "/pages/work/index" });
        return {};
      }
      this.id = task.id;
      original = assignments.find((item) => item.id === this.reissueOf);
    } else {
      throw new Error("缺少任务信息");
    }
    if (!original && task.source === AssignmentSource.SourceReissued && task.source_id) {
      original = await request(`/assignments/${task.source_id}`).catch(() => null);
    }
    return { task, original };
  },

  openReissue(event) {
    const platform = event.currentTarget.dataset.platform;
    wx.redirectTo({
      url: `/subpackages/task/detail/index?reissueOf=${encodeURIComponent(this.id)}&platform=${encodeURIComponent(platform)}`,
      fail: () => wx.showToast({ title: "任务打开失败，请重试", icon: "none" }),
    });
  },

  openPlayback() {
    wx.navigateTo({ url: "/subpackages/task/playback/index" });
  },

  goWork() {
    wx.switchTab({ url: "/pages/work/index" });
  },

  async refreshClaimAction() {
    try {
      const { user, distributionBlocked, used, dailyLimit, hasContent } =
        await loadMarketingTasks();
      const message =
        !user?.consented || user.blocked || distributionBlocked
          ? "暂不可领取分发任务"
          : used >= dailyLimit
            ? "今日名额已用完"
            : !hasContent
              ? "暂无可领取任务"
              : "";
      this.setData({ claimMessage: message, canClaimMore: !message });
      return !message;
    } catch {
      this.setData({
        claimMessage: "暂时无法获取领取名额",
        canClaimMore: false,
      });
      return false;
    }
  },
  async claimAnother() {
    if (this.checkingClaim) return;
    this.checkingClaim = true;
    try {
      if (await this.refreshClaimAction())
        wx.navigateTo({ url: "/subpackages/task/today/index" });
    } finally {
      this.checkingClaim = false;
    }
  },

  goWallet() {
    wx.switchTab({ url: "/pages/wallet/index" });
  },
});
