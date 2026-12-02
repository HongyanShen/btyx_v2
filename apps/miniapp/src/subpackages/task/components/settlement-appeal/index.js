const { request, post } = require("../../../../services/request");
const { upload } = require("../../../../services/files");
const { beijingDateTime } = require("../../../../services/task-progress");

function appealStatus(row) {
  if (row.status === "approved") return "✓ 申诉通过：核实是平台原因，这条照常结算";
  if (row.status === "rejected") return "申诉没通过：核实是账号自身原因，这条不结算" + (row.reason ? "（" + row.reason + "）" : "");
  const at = beijingDateTime(row.at);
  const due = beijingDateTime(row.review_due_at);
  return "申诉已提交" + (at ? "（" + at + "）" : "") +
    (row.overdue ? "，已超过处理时限" : due ? "，预计 " + due + " 前处理" : "，等待工作人员处理");
}

Component({
  properties: {
    submissionId: String, workId: String, revision: Number,
    platform: String, amount: String, unavailable: Boolean, tip: String, days: Number,
  },
  data: {
    opened: false, ready: false, busy: "", current: null, statusText: "",
    error: "", loadError: "", explanation: "", files: [], keyboard: 0,
  },
  observers: {
    "submissionId, workId, revision"(submission, work, revision) {
      const key = [submission, work, revision].join(":");
      if (key === this.recordKey) return;
      this.recordKey = key;
      this.setData({ opened: false, ready: false, current: null, statusText: "", explanation: "", files: [], error: "", loadError: "", busy: "", keyboard: 0 });
      if (this.attachedToPage) this.load();
    },
  },
  lifetimes: {
    attached() { this.attachedToPage = true; this.load(); },
    detached() { this.attachedToPage = false; this.recordKey = null; },
  },
  pageLifetimes: {
    show() { if (this.attachedToPage && !this.data.opened) this.load(); },
  },
  methods: {
    async load() {
      const { submissionId, workId, revision } = this.data;
      if (!submissionId) return;
      const key = this.recordKey;
      const ticket = this.readTicket = (this.readTicket || 0) + 1;
      try {
        const rows = await request(workId
          ? "/creative/works/" + encodeURIComponent(workId) + "/appeals"
          : "/me/traffic-appeals?submission=" + encodeURIComponent(submissionId));
        if (key !== this.recordKey || ticket !== this.readTicket) return;
        const current = rows.find((row) => row.settlement_exception && row.submission_id === submissionId && (!workId || row.revision === revision)) || null;
        this.setData({ ready: true, current, statusText: current ? appealStatus(current) : "", loadError: "" });
      } catch (err) {
        if (key === this.recordKey && ticket === this.readTicket) this.setData({ ready: false, loadError: err.message || "申诉记录加载失败" });
      }
    },
    open() {
      const { current, ready, unavailable } = this.data;
      if (!ready || !unavailable || (current && !current.can_resubmit)) return;
      this.setData({ opened: true, error: "", keyboard: 0 });
    },
    cancel() {
      if (!this.data.busy) this.setData({ opened: false, explanation: "", files: [], keyboard: 0, error: "" });
    },
    edit(event) { this.setData({ explanation: event.detail.value }); },
    resizeKeyboard(event) { this.setData({ keyboard: event.detail.height || 0 }); },
    stopScroll() {},
    async add() {
      if (this.data.busy || this.data.files.length >= 9) return;
      const key = this.recordKey;
      this.setData({ busy: "upload", error: "" });
      try {
        const count = 9 - this.data.files.length;
        const paths = wx.chooseMedia
          ? (await wx.chooseMedia({ count, mediaType: ["image"] })).tempFiles.map((f) => f.tempFilePath)
          : (await wx.chooseImage({ count })).tempFilePaths;
        for (const src of paths) {
          if (key !== this.recordKey) return;
          const id = await upload(src);
          if (key !== this.recordKey) return;
          this.setData({ files: [...this.data.files, { id, src }] });
        }
      } catch (err) {
        if (key === this.recordKey && !/cancel/i.test(err.errMsg || "")) this.setData({ error: err.message || "截图上传失败，请重试" });
      } finally {
        if (key === this.recordKey) this.setData({ busy: "" });
      }
    },
    remove(event) {
      if (!this.data.busy) this.setData({ files: this.data.files.filter((file) => file.id !== event.currentTarget.dataset.id) });
    },
    preview(event) {
      wx.previewImage({ current: event.currentTarget.dataset.src, urls: this.data.files.map((file) => file.src) });
    },
    history() {
      const { submissionId, workId, revision } = this.data;
      const query = workId ? "work=" + encodeURIComponent(workId) + "&link=" + encodeURIComponent(submissionId) + "&revision=" + revision : "submission=" + encodeURIComponent(submissionId);
      wx.navigateTo({ url: "/subpackages/task/appeal/index?view=1&" + query });
    },
    async submit() {
      if (!this.data.opened || this.data.busy || !this.data.unavailable) return;
      const explanation = this.data.explanation.trim();
      if (!explanation) return this.setData({ error: "请写申诉理由" });
      if (!this.data.files.length) return this.setData({ error: "请上传平台的违规 / 下架通知截图" });
      const { workId, submissionId, revision } = this.data;
      const key = this.recordKey;
      this.setData({ busy: "submit", error: "" });
      try {
        await post(workId ? "/creative/works/" + encodeURIComponent(workId) + "/appeals" : "/submissions/" + encodeURIComponent(submissionId) + "/appeal", {
          ...(workId ? { revision, link_id: submissionId } : {}), explanation, files: this.data.files.map((file) => file.id),
        });
        if (key !== this.recordKey) return;
        this.setData({ opened: false, ready: false, current: { status: "pending" }, statusText: "申诉已提交，等待工作人员处理", files: [], explanation: "", keyboard: 0 });
        wx.showToast({ title: "已提交申诉", icon: "success" });
        await this.load();
      } catch (err) {
        if (key === this.recordKey) this.setData({ error: err.message || "提交失败，请重试" });
      } finally {
        if (key === this.recordKey) this.setData({ busy: "" });
      }
    },
  },
});
