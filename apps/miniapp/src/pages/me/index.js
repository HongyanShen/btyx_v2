const { request, tokenKey } = require("../../services/request");
const { profilePhotoURL } = require("../../services/profile");
const {
  hasSession,
  isCurrentSession,
  openLogin,
  pendingSession,
} = require("../../services/session");
const { accountGroups } = require("../../services/distribution-accounts");
const {
  settings,
  scenes,
  subscribeTasks,
} = require("../../services/subscriptions");

Page({
  data: {
    loading: true,
    signedIn: false,
    error: "",
    user: null,
    avatar: "",
    identityTag: "",
    accountCaption: "",
    showSubscription: false,
    identityAction: "去认证",
    unread: 0,
  },

  onShow() {
    require("../../services/notification-badge").refreshBadge();
    return this.load();
  },

  async load() {
    const loadID = (this.loadID || 0) + 1;
    this.loadID = loadID;
    this.setData({ loading: true, error: "", unread: 0 });

    await pendingSession();
    if (this.loadID !== loadID) return;

    const token = wx.getStorageSync(tokenKey);
    const isCurrent = () => this.loadID === loadID && isCurrentSession(token);
    this.setData({
      signedIn: !!token,
      loading: !!token,
      showSubscription: false,
    });
    if (!token) {
      this.setData({ user: null, avatar: "", identityAction: "去认证" });

      return;
    }

    if (this.profileToken !== token) {
      this.setData({ user: null, avatar: "", identityAction: "去认证" });
    }

    this.profileToken = token;
    try {
      const user = await request("/me");
      if (!isCurrent()) return;

      const resubmissionRequired = user.identity_resubmission_required;
      this.profileToken = wx.getStorageSync(tokenKey);
      this.setData({
        user,
        phoneLabel: user.verified_phone
          ? "手机 " +
            user.verified_phone.replace(/^(\d{3})\d{4}(\d{4})$/, "$1****$2")
          : "未验证手机号",
        accountCaption:
          {
            approved: "正在读取账号…",
            pending: "报名审核中",
            rejected: "报名未通过，可查看原因并重新报名",
          }[user.status] || "还没报名，报名通过后在这里管理号",
        avatar:
          this.data.user?.avatar_file_id === user.avatar_file_id
            ? this.data.avatar
            : "",
        identityTag: user.identity_verified
          ? "已实名"
          : resubmissionRequired
            ? "实名待补交"
            : "未实名",
        identityAction: user.identity_verified
          ? "已认证"
          : resubmissionRequired
            ? "去补交"
            : "去认证",
      });
      await Promise.all([
        this.checkSubscription(isCurrent),
        user.status === "approved" &&
          request("/me/accounts")
            .then((result) => {
              if (!isCurrent()) return;
              const { groups, limit } = accountGroups(result);
              this.setData({
                accountCaption:
                  groups
                    .map((g) => g.name + " " + g.approved + " 个")
                    .join(" · ") +
                  "（每个平台最多 " +
                  limit +
                  " 个）",
              });
            })
            .catch(() => {
              if (isCurrent())
                this.setData({
                  accountCaption: "报名已通过，可管理账号",
                });
            }),
        profilePhotoURL(user.avatar_file_id).then((avatar) => {
          if (isCurrent()) this.setData({ avatar });
        }),
        request("/notifications")
          .then((messages) => {
            if (isCurrent()) {
              this.setData({
                unread: messages.filter((message) => !message.read).length,
              });
            }
          })
          .catch(() => {}),
      ]);
    } catch (error) {
      if (isCurrent()) {
        this.setData({ error: error.message });
      }
    } finally {
      if (this.loadID === loadID) {
        if (!hasSession()) {
          this.setData({ signedIn: false, user: null, avatar: "", unread: 0 });
        }

        this.setData({ loading: false });
      }
    }
  },

  openLogin,

  openAccounts() {
    if (!hasSession()) return openLogin();
    const page = this.data.user?.status === "approved" ? "accounts" : "enrollment";
    wx.navigateTo({ url: "/subpackages/member/" + page + "/index" });
  },

  openProfile() {
    if (!hasSession() && !pendingSession()) return openLogin();

    wx.navigateTo({ url: "/subpackages/member/profile/index" });
  },

  navigate(event) {
    if (!hasSession()) return openLogin();

    wx.navigateTo({
      url: `/subpackages/member/${event.currentTarget.dataset.page}/index`,
    });
  },

  soon() {
    wx.showToast({ title: "即将上线，敬请期待", icon: "none" });
  },

  async checkSubscription(isCurrent) {
    const prefs = await settings();
    if (isCurrent())
      this.setData({
        showSubscription:
          prefs.mainSwitch === false ||
          scenes.tasks.some((id) => prefs.itemSettings?.[id] === "reject"),
      });
  },

  async subscribe() {
    if (!hasSession()) return openLogin();

    if (this.subscribing) return;
    this.subscribing = true;
    try {
      await subscribeTasks();
      await this.checkSubscription(hasSession);
    } finally {
      this.subscribing = false;
    }
  },
});
