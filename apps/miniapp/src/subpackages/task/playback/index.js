const { request, post } = require("../../../services/request");
const {
  hasSession,
  openLogin,
  pendingSession,
} = require("../../../services/session");
const {
  chooseImage,
  materialTicket,
  upload,
} = require("../../../services/files");
const {
  activePlaybackRows,
  playbackWeeks,
} = require("../../../services/work-view");

const { subscribe } = require("../../../services/subscriptions");

Page({
  data: {
    loading: true,
    signedIn: false,
    error: "",
    uploading: "",
    submitting: "",
    submittedEarlier: false,
    drafts: {},
    screenshotPreviews: {},
  },

  onShow() {
    return this.load();
  },

  onPullDownRefresh() {
    return this.load().finally(() => wx.stopPullDownRefresh());
  },

  async load() {
    if (this.refreshing || this.data.submitting || this.data.uploading) return;
    this.refreshing = true;
    this.setData({ loading: true, error: "" });
    try {
      await pendingSession();
      this.setData({ signedIn: hasSession() });
      if (hasSession()) {
        this.present(await request("/assignments"));
        return this.loadScreenshotPreviews();
      }

      this.screenshotIds = new Set();
      this.setData({ drafts: {}, screenshotPreviews: {} });
    } catch (error) {
      this.setData({ signedIn: hasSession(), error: error.message });
    } finally {
      this.refreshing = false;
      this.setData({ loading: false });
    }
  },

  present(
    records,
    drafts = this.data.drafts,
    previews = this.data.screenshotPreviews,
  ) {
    const weeks = playbackWeeks(records);
    const rows = activePlaybackRows(weeks);
    const pending = rows.flatMap((row) =>
      row.platforms
        .filter(({ screenshot }) => !screenshot)
        .map((platform) => ({
          ...platform,
          taskId: row.id,
          slot: row.id + "_" + platform.key,
        })),
    );
    const activeDrafts = {};
    for (const { slot, url } of pending) {
      if (drafts[slot]?.url === url) activeDrafts[slot] = drafts[slot];
    }

    const visibleRows = [...weeks.last.rows, ...weeks.older, ...weeks.current.rows];
    const screenshots = visibleRows.flatMap(({ platforms }) =>
      platforms.map(({ screenshot }) => screenshot).filter(Boolean),
    );
    this.screenshotIds = new Set(screenshots);
    this.pending = pending;
    this.setData({
      ...weeks,
      drafts: activeDrafts,
      screenshotPreviews: Object.fromEntries(
        Object.entries(previews).filter(([id]) => this.screenshotIds.has(id)),
      ),
      pendingCount: pending.length,
    });
  },

  loadScreenshotPreviews() {
    return Promise.all(
      [...this.screenshotIds]
        .filter((id) => !this.data.screenshotPreviews[id]?.src)
        .map((id) => this.loadScreenshotPreview(id)),
    );
  },

  setScreenshotPreview(id, preview) {
    if (!this.screenshotIds.has(id)) return;

    this.setData({
      screenshotPreviews: { ...this.data.screenshotPreviews, [id]: preview },
    });
  },

  async loadScreenshotPreview(id) {
    if (
      !this.screenshotIds?.has(id) ||
      this.data.screenshotPreviews[id]?.loading
    ) {
      return;
    }

    this.setScreenshotPreview(id, { loading: true });
    try {
      const ticket = await materialTicket(id);
      const src = ticket.previewPath || ticket.url;
      this.setScreenshotPreview(id, {
        src: src || "",
        expiresAt: ticket.expires_at || "",
      });
    } catch {
      this.setScreenshotPreview(id, { src: "" });
    }
  },

  retryScreenshotPreview(event) {
    return this.loadScreenshotPreview(event.currentTarget.dataset.fileId);
  },

  screenshotPreviewError(event) {
    const { fileId, src } = event.currentTarget.dataset;
    if (fileId && this.data.screenshotPreviews[fileId]?.src === src) {
      this.setScreenshotPreview(fileId, { src: "" });
    }
  },

  async previewScreenshot(event) {
    const { fileId, src } = event.currentTarget.dataset;
    const preview = this.data.screenshotPreviews[fileId];
    let previewSrc = src;
    if (Date.parse(preview?.expiresAt) <= Date.now()) {
      await this.loadScreenshotPreview(fileId);
      previewSrc = this.data.screenshotPreviews[fileId]?.src;
    }

    if (previewSrc) wx.previewImage({ urls: [previewSrc], current: previewSrc });
  },

  async chooseScreenshot(event) {
    const { slot, retry } = event.currentTarget.dataset;
    const platform = this.pending?.find((item) => item.slot === slot);
    if (!platform || this.data.loading || this.data.uploading || this.data.submitting) return;

    let draft = this.data.drafts[slot];
    this.setData({ uploading: slot });
    try {
      if (!retry) {
        const preview = await chooseImage();
        const screenshot = await upload(preview);
        draft = { screenshot, url: platform.url, preview };
        this.setData({ drafts: { ...this.data.drafts, [slot]: draft } });
      }
      if (!draft || draft.url !== platform.url) return;

      this.setData({ uploading: "", submitting: slot });
      if (wx.requestSubscribeMessage) await subscribe("screenshots");
      const records = await request("/assignments");
      this.present(records);
      const latest = this.pending.find((item) => item.slot === slot);
      const task = records.find((row) => row.id === platform.taskId);
      const submission = task?.submissions.find((row) => row.platform === platform.key);
      if (!latest || latest.url !== draft.url) {
        if (submission?.screenshot === draft.screenshot && submission.url === draft.url) {
          wx.showToast({ title: "播放量截图已提交", icon: "success" });
        } else {
          wx.showToast({ title: "任务状态已更新，请查看最新记录", icon: "none" });
        }
        void this.loadScreenshotPreviews();
        return;
      }

      await post("/assignments/" + encodeURIComponent(platform.taskId) + "/submissions", {
        platform: platform.key, url: draft.url, screenshot: draft.screenshot,
      });
      submission.screenshot = draft.screenshot;
      submission.settlement_eligible_at = "";
      let updated = records;
      try {
        updated = await request("/assignments");
      } catch {
        // Keep the confirmed screenshot until the next refresh.
      }
      this.present(updated, this.data.drafts, {
        ...this.data.screenshotPreviews,
        [draft.screenshot]: { src: draft.preview },
      });
      if (!this.data.pendingCount) this.setData({ submittedEarlier: true });
      wx.showToast({ title: "播放量截图已提交", icon: "success" });
      void this.loadScreenshotPreviews();
    } catch (error) {
      if (error.message === "未选择图片") return;
      if (draft && this.data.drafts[slot]?.screenshot === draft.screenshot) {
        this.setData({ drafts: { ...this.data.drafts, [slot]: { ...draft, error: error.message } } });
      }
      wx.showToast({ title: error.message, icon: "none" });
    } finally {
      this.setData({ uploading: "", submitting: "" });
    }
  },

  openLogin,

  goWork() {
    wx.switchTab({ url: "/pages/work/index" });
  },

  goWallet() {
    wx.switchTab({ url: "/pages/wallet/index" });
  },
});
