const { getCurrentAgreement } = require("../../../services/agreement");
const { stopReading, watchAgreementEnd } = require("../agreement/reading");
const config = require("../../../services/config");
const { EnrollmentStatus } = require("../../../services/generated/enums");
const {
  identityAgeError,
  identityFormEvents,
} = require("../../../services/identity");
const { enrollmentLabels } = require("../../../services/labels");
const { doubleFen, formatFen } = require("../../../services/money");
const { request, post } = require("../../../services/request");
const { hasSession, openLogin } = require("../../../services/session");

const xiaohongshuNumberPattern = /^[^\s:/\\<>?#：／\x00-\x1f\x7f-\x9f]+$/;

const { subscribe } = require("../../../services/subscriptions");

Page({
  data: {
    loading: true,
    signedIn: false,
    phone: "",
    phoneReceipt: "",
    verifyingPhone: false,
    error: "",
    ageError: "",
    uploading: false,
    submitting: false,
    editable: false,
    rejected: false,
    statusLabel: "",
    user: null,
    douyin: "",
    xhs: "",
    extraDy: [], extraXhs: [], accountLimit: 3,
    accountErrors: { dy: [], xhs: [] },
    dailyLimit: null,
    needsXiaohongshuNumber: false,
    agreementOpen: false,
    readReady: false,
    readSeconds: 0,
    agreementLoading: false,
    agreement: null,
    agreementError: "",
    document: {},
    submittedAccounts: [],
    bothPlatformsPrice: formatFen(doubleFen(config.marketingReferencePriceFen)),
    referencePrice: formatFen(config.marketingReferencePriceFen),
  },

  onShow() {
    this.readHidden = false;
    if (this.data.agreementOpen) watchAgreementEnd(this, ".enrollment-agreement-terms");
    this.load();
  },

  onHide() {
    this.readHidden = true;
    stopReading(this);
    if (this.data.readSeconds) this.setData({ readSeconds: 0 });
  },

  onUnload() {
    this.readHidden = true;
    this.pendingEnrollment = null;
    stopReading(this);
  },

  addAccount(event) {
    const field = event.currentTarget.dataset.field;
    if (this.data[field].length + 1 < this.data.accountLimit) this.setData({ [field]: [...this.data[field], ""] });
  },
  editAccount(event) {
    const { field, index } = event.currentTarget.dataset;
    const values = [...this.data[field]];
    values[index] = event.detail.value;
    const platform = field === "extraDy" ? "dy" : "xhs";
    const errors = [...this.data.accountErrors[platform]];
    errors[Number(index) + 1] = "";
    this.setData({ [field]: values, ["accountErrors." + platform]: errors });
  },
  removeAccount(event) {
    const { field, index } = event.currentTarget.dataset;
    const platform = field === "extraDy" ? "dy" : "xhs";
    const errors = [...this.data.accountErrors[platform]];
    errors.splice(Number(index) + 1, 1);
    this.setData({
      [field]: this.data[field].filter((_, position) => position !== Number(index)),
      ["accountErrors." + platform]: errors,
    });
  },
  async load() {
    if (
      this.refreshing ||
      this.data.uploading ||
      this.data.submitting ||
      this.data.agreementLoading ||
      this.data.agreementOpen
    )
      return;

    this.refreshing = true;
    try {
      const user = await request("/me");
      request("/tasks/today").then((result) => {
        if (!result?.account_limit) return;
        const price = result.price_fen;
        this.setData({
          accountLimit: result.account_limit,
          dailyLimit: result.daily_limit || null,
          ...(price ? {
            referencePrice: formatFen(price),
            bothPlatformsPrice: formatFen(doubleFen(price)),
          } : {}),
        });
      }).catch(() => {});
      const rejected = user.status === EnrollmentStatus.EnrollmentRejected;
      const initialize =
        !this.data.user ||
        this.data.user.id !== user.id ||
        this.data.user.enrollment_id !== user.enrollment_id ||
        this.data.user.status !== user.status;
      const previousDocument = rejected && user.enrollment_document;
      const savedXhs = user.xhs?.trim() || "";
      const needsXiaohongshuNumber =
        !!savedXhs && !xiaohongshuNumberPattern.test(savedXhs);
      this.setData({
        user,
        signedIn: true,
        error: "",
        statusLabel: enrollmentLabels[user.status],
        submittedAccounts: user.status === EnrollmentStatus.EnrollmentApproved
          ? [
              { platform: "dy", label: "报名抖音号", values: user.platform_accounts?.dy || (user.douyin ? [user.douyin] : []) },
              { platform: "xhs", label: "报名小红书账号", values: user.platform_accounts?.xhs || (user.xhs ? [user.xhs] : []) },
            ]
          : [],
        rejected,
        editable:
          !user.blocked &&
          (user.status === EnrollmentStatus.EnrollmentNone || rejected),
        ...(initialize
          ? {
              phone: "",
              phoneReceipt: "",
              accountErrors: { dy: [], xhs: [] },
              extraDy: (user.platform_accounts?.dy || []).slice(1),
              extraXhs: (user.platform_accounts?.xhs || []).slice(1),
              douyin: user.douyin || "",
              xhs: needsXiaohongshuNumber ? "" : savedXhs,
              needsXiaohongshuNumber,
              ageError: "",
              document: previousDocument
                ? {
                    name: user.name || "",
                    front_file_id: previousDocument.front_file_id,
                    back_file_id: previousDocument.back_file_id,
                  }
                : {},
            }
          : {}),
        ...(user.identity_verified || user.blocked
          ? { ageError: "", document: {} }
          : {}),
      });
    } catch (error) {
      const signedIn = hasSession();
      this.setData({
        error: error.message,
        signedIn,
        ...(signedIn ? {} : { user: null, document: {}, ageError: "" }),
      });
    } finally {
      this.refreshing = false;
      this.setData({ loading: false });
    }
  },

  openLogin,
  ...identityFormEvents,

  change(event) {
    const field = event.currentTarget.dataset.field;
    const platform = field === "douyin" ? "dy" : "xhs";
    const errors = [...this.data.accountErrors[platform]];
    errors[0] = "";
    this.setData({
      [field]: event.detail.value,
      ["accountErrors." + platform]: errors,
      error: "",
    });
  },

  async getPhone(event) {
    if (!this.data.editable || this.data.verifyingPhone || this.data.submitting || this.data.agreementOpen) return;
    const code = event.detail.code;
    if (!code) return;
    this.setData({ verifyingPhone: true, error: "" });
    try {
      const result = await post("/me/phone", { code, use_for_contact: true });
      this.setData({ phone: result.verified_phone, phoneReceipt: result.contact_phone_receipt });
    } catch (error) {
      this.setData({ error: error.message });
    } finally {
      this.setData({ verifyingPhone: false });
    }
  },

  changePhone(event) {
    this.setData({ phone: event.detail.value, phoneReceipt: "", error: "" });
  },

  async submit() {
    const {
      editable,
      submitting,
      uploading,
      agreementOpen,
      agreementLoading,
      user,
      document,
    } = this.data;
    if (
      !editable || this.data.verifyingPhone ||
      this.data.ageError ||
      submitting ||
      uploading ||
      agreementOpen ||
      agreementLoading ||
      this.refreshing
    )
      return;

    const douyin = this.data.douyin.trim();
    const xhs = this.data.xhs.trim();
    const platformAccounts = {
      dy: [douyin, ...this.data.extraDy.map((value) => value.trim())],
      xhs: [xhs, ...this.data.extraXhs.map((value) => value.trim())],
    };
    const accountErrors = { dy: [], xhs: [] };
    for (const platform of ["dy", "xhs"]) {
      accountErrors[platform] = platformAccounts[platform].map((value) => {
        if (xiaohongshuNumberPattern.test(value)) return "";
        return platform === "dy" ? "请填写抖音号" : "请填写小红书号，可在小红书「我」页面查看";
      });
    }
    if (accountErrors.dy.some(Boolean) || accountErrors.xhs.some(Boolean)) {
      this.showAccountErrors(accountErrors);
      return;
    }

    const enrollmentDocument = {};
    if (!user.identity_verified) {
      if (!document.front_file_id || !document.back_file_id) {
        this.setData({ error: "请上传身份证人像面和国徽面" });
        return;
      }

      const reusingFront =
        this.data.rejected &&
        document.front_file_id === user.enrollment_document?.front_file_id;
      enrollmentDocument.front_file_id = document.front_file_id;
      enrollmentDocument.back_file_id = document.back_file_id;
      const name = (document.name || "").trim();
      const reuseSavedIdentity = reusingFront && !document.identity && name === (user.name || "");
      if (!reuseSavedIdentity) {
        if (!name || !document.identity) {
          this.setData({ error: "请填写与身份证一致的真实姓名和完整身份证号" });
          return;
        }
        const ageError = identityAgeError(document.identity);
        if (ageError) {
          this.setData({ ageError });
          return;
        }
        enrollmentDocument.name = name;
        enrollmentDocument.identity = document.identity;
      }
    }

    const phone = this.data.phone.trim();
    if (!this.data.phoneReceipt && !/^1[0-9]{10}$/.test(phone)) {
      this.setData({ error: "请填写有效的手机号或通过微信获取" });
      return;
    }

    const enrollment = {
      platform_accounts: platformAccounts,
      ...(this.data.phoneReceipt ? { contact_phone_receipt: this.data.phoneReceipt } : { phone }),
      douyin,
      xhs,
      ...(this.data.rejected
        ? { previous_enrollment_id: user.enrollment_id }
        : {}),
      ...enrollmentDocument,
    };
    this.setData({ accountErrors, agreementLoading: true, error: "", ageError: "" });
    try {
      const { issues } = await post("/enrollment/check-accounts", { platform_accounts: platformAccounts });
      if (issues.length) {
        this.showAccountIssues(issues);
        return;
      }
    } catch (error) {
      if (error.data?.issues?.length) this.showAccountIssues(error.data.issues);
      else this.setData({ error: error.message });
      return;
    } finally {
      this.setData({ agreementLoading: false });
    }
    this.pendingEnrollment = enrollment;
    await this.loadEnrollmentAgreement();
  },

  showAccountIssues(issues) {
    const accountErrors = { dy: [], xhs: [] };
    for (const issue of issues) accountErrors[issue.platform][issue.index] = issue.message;
    this.showAccountErrors(accountErrors);
  },

  showAccountErrors(accountErrors) {
    const platform = accountErrors.dy.some(Boolean) ? "dy" : "xhs";
    const index = accountErrors[platform].findIndex(Boolean);
    this.setData({ accountErrors, error: "" }, () => {
      wx.pageScrollTo({ selector: "#account-" + platform + "-" + index, duration: 200 });
    });
  },

  async loadEnrollmentAgreement() {
    const enrollment = this.pendingEnrollment;
    if (!enrollment || this.data.agreementLoading) return;

    const previousReadID = this.data.readReady && this.data.agreement?.id;
    stopReading(this);
    this.setData({
      readReady: false,
      readSeconds: 0,
      agreementLoading: true,
      agreement: null,
      agreementError: "",
    });
    try {
      const agreement = await getCurrentAgreement();
      if (this.pendingEnrollment !== enrollment) return;

      if (!agreement) {
        this.pendingEnrollment = null;
        this.setData({
          agreementOpen: false,
          agreementLoading: false,
          error: "暂无协议",
        });
        return;
      }

      this.setData({ agreement, agreementOpen: true, readReady: previousReadID === agreement.id },
        () => watchAgreementEnd(this, ".enrollment-agreement-terms"));
    } catch (error) {
      if (this.pendingEnrollment === enrollment) {
        this.setData({ agreementError: error.message, agreementOpen: true });
      }
    } finally {
      if (this.pendingEnrollment === enrollment) {
        this.setData({ agreementLoading: false });
      }
    }
  },

  dismissAgreement() {
    if (this.data.submitting || (this.data.agreement && !this.data.readReady)) return;

    stopReading(this);
    this.pendingEnrollment = null;
    this.setData({
      agreementOpen: false,
      agreementLoading: false,
      agreement: null,
      agreementError: "",
    });
  },

  async confirmEnrollment() {
    const { agreementOpen, agreement, agreementLoading, submitting, user } =
      this.data;
    if (!agreementOpen || !agreement?.id || !this.data.readReady || agreementLoading || submitting)
      return;

    this.setData({ submitting: true, agreementError: "" });
    try {
      if (wx.requestSubscribeMessage) await subscribe("enrollment");
      await post("/enrollment", {
        ...this.pendingEnrollment,
        agreement_id: agreement.id,
      });
      this.pendingEnrollment = null;
      this.setData({
        user: {
          ...user,
          status: EnrollmentStatus.EnrollmentPending,
          reason: "",
          consented: true,
        },
        agreementOpen: false,
        agreement: null,
        document: {},
        editable: false,
        rejected: false,
        statusLabel: enrollmentLabels[EnrollmentStatus.EnrollmentPending],
      });
      wx.showToast({ title: "报名已提交", icon: "success" });
    } catch (error) {
      if (error.data?.issues?.length) {
        this.pendingEnrollment = null;
        this.setData({ agreementOpen: false, agreement: null });
        this.showAccountIssues(error.data.issues);
        return;
      }

      if (error.status === 409) {
        await this.loadEnrollmentAgreement();
        if (!this.data.agreement) return;

        if (this.data.agreement.id !== agreement.id) {
          this.setData({
            agreementError: "协议已更新，请重新阅读并确认",
          });
          return;
        }
      }

      this.setData({ agreementError: error.message });
    } finally {
      this.setData({ submitting: false });
    }
  },
});
