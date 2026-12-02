const config = require("../../../services/config");
const { EnrollmentStatus } = require("../../../services/generated/enums");
const {
  loadMarketingTasks,
  marketingBusinessDate,
  rememberClaimedAssignment,
} = require("../../../services/marketing-tasks");
const { doubleFen, formatFen } = require("../../../services/money");
const { newKey, post } = require("../../../services/request");
const {
  isCurrentSession,
  openLogin,
  tokenKey,
} = require("../../../services/session");

function claimAction(user, ready, today, hasContent, dailyLimit, used, distributionBlocked) {
  if (distributionBlocked) {
    return today
      ? { action: "open", actionLabel: "查看今日任务" }
      : { action: "", actionLabel: "今天已领创作任务" };
  }

  const more = used < dailyLimit;
  if (dailyLimit > 1 && !more) {
    return { action: "", actionLabel: "今天 " + dailyLimit + " 条已领满" };
  }

  if (today && !(ready && !user?.blocked && hasContent && more)) {
    return { action: "open", actionLabel: "查看今日任务" };
  }

  if (!user) {
    return { action: "login", actionLabel: "登录后领取" };
  }

  if (user.blocked) {
    return { action: "", actionLabel: "账号已暂停领取" };
  }

  if (!ready) {
    switch (user.status) {
      case EnrollmentStatus.EnrollmentApproved:
        return { action: "agreement", actionLabel: "去确认协议" };
      case EnrollmentStatus.EnrollmentPending:
        return { action: "enrollment", actionLabel: "查看报名审核" };
      case EnrollmentStatus.EnrollmentRejected:
        return { action: "enrollment", actionLabel: "重新报名" };
      default:
        return { action: "enrollment", actionLabel: "报名营销分发员" };
    }
  }

  return hasContent
    ? { action: "claim", actionLabel: today ? "再领一条" : "领取今日任务" }
    : { action: "", actionLabel: "暂无可领取任务" };
}

function displayPrices(priceFen) {
  return {
    price: formatFen(priceFen),
    twoPlatformPrice: formatFen(doubleFen(priceFen)),
  };
}

const { subscribe } = require("../../../services/subscriptions");

Page({
  data: {
    ...displayPrices(config.marketingReferencePriceFen),
    stages: ["拿内容和要求", "按要求发布", "交链接", "奖励记账"],
    loading: true,
    claiming: false,
    error: "",
    signedIn: false,
    ready: false,
    blocked: false,
    today: null,
    action: "",
    actionLabel: "",
  },

  onLoad() {
    const pages = getCurrentPages();
    const previous = pages[pages.length - 2];
    if (previous?.route === "pages/home/index") {
      this.initialOverview = previous.recentOverview();
    }
  },

  onShow() {
    if (!this.data.claiming) {
      return this.load();
    }
  },

  onUnload() {
    this.unloaded = true;
  },

  async load() {
    if (this.refreshing) {
      return;
    }

    this.refreshing = true;
    this.setData({ loading: true, error: "" });

    try {
      const overview = this.initialOverview || loadMarketingTasks();
      this.initialOverview = null;
      const {
        user,
        today,
        hasContent,
        priceFen,
        settlementLabel,
        accountOptions = [], nextPlatforms = [],
        dailyLimit = 1,
        used = today ? 1 : 0,
        creativeOnline,
        creativeLimit,
        allowMixedClaims = true,
        distributionBlocked = false,
      } = await overview;
      if (this.unloaded) {
        return;
      }

      const ready =
        user?.status === EnrollmentStatus.EnrollmentApproved &&
        !!user.consented;
      const offerPrice =
        ((used >= dailyLimit || distributionBlocked) && today?.price_fen) ||
        priceFen ||
        config.marketingReferencePriceFen;

      this.setData({
        accountGroups: nextPlatforms.map((platform) => ({
          platform, label: platform === "dy" ? "抖音" : "小红书",
          options: accountOptions.filter((option) => option.platform === platform),
        })),
        choosing: false,
        selected: {},
        ...displayPrices(offerPrice),
        ...claimAction(user, ready, today, hasContent, dailyLimit, used, distributionBlocked),
        allowMixedClaims,
        distributionBlocked,
        dailyLimit,
        used,
        creativeOnline,
        creativeLimit,
        signedIn: !!user,
        ready,
        today,
        blocked: !!user?.blocked,
        settlementLabel: settlementLabel || "按任务安排",
      });
    } catch (error) {
      if (!this.unloaded) {
        this.setData({ error: error.message });
      }
    } finally {
      this.refreshing = false;
      if (!this.unloaded) {
        this.setData({ loading: false });
      }
    }
  },

  followAction() {
    if (this.data.loading || this.data.claiming) {
      return;
    }

    if (this.data.error) {
      return this.load();
    }

    switch (this.data.action) {
      case "claim":
        if (this.data.accountGroups?.some((group) => group.options.length > 1)) {
          const selected = {};
          for (const group of this.data.accountGroups) {
            const available = group.options.filter((option) => option.remaining > 0);
            if (available.length === 1) selected[group.platform] = available[0].id;
          }
          this.setData({ choosing: true, selected });
          return;
        }
        return this.claimToday();
      case "open":
        return this.openAssignment(this.data.today.id);
      case "login":
        return openLogin();
      case "agreement":
        return wx.navigateTo({ url: "/subpackages/member/agreement/index" });
      case "enrollment":
        return wx.navigateTo({ url: "/subpackages/member/enrollment/index" });
    }
  },

  selectAccount(event) {
    const { platform, id } = event.currentTarget.dataset;
    this.setData({ selected: { ...this.data.selected, [platform]: id } });
  },
  closeAccounts() { this.setData({ choosing: false }); },
  async claimToday() {
    if (this.data.choosing && this.data.accountGroups.some((group) => group.options.some((row) => row.remaining > 0) && !this.data.selected[group.platform])) {
      wx.showToast({ title: "请为各平台选择发布账号", icon: "none" });
      return;
    }
    const choices = this.data.choosing ? this.data.selected : {};

    const date = marketingBusinessDate();
    if (this.claimAttempt?.date !== date) {
      this.claimAttempt = { date, key: newKey() };
    }

    this.setData({ claiming: true });

    try {
      const token = wx.getStorageSync(tokenKey);
      if (wx.requestSubscribeMessage) await subscribe("claim");
      const assignment = await post("/tasks/claim", Object.keys(choices).length ? {accounts: choices} : {}, this.claimAttempt.key);
      if (this.unloaded) {
        return;
      }

      this.claimAttempt = null;
      if (!isCurrentSession(token)) {
        await this.load();
        return;
      }
      rememberClaimedAssignment(assignment, token);

      this.setData({
        ...displayPrices(assignment.price_fen),
        today: assignment,
        action: "open",
        actionLabel: "查看今日任务",
      });
      this.openAssignment(assignment.id);
    } catch (error) {
      if (!this.unloaded) {
        wx.showToast({ title: error.message, icon: "none" });
        await this.load();
      }
    } finally {
      if (!this.unloaded) {
        this.setData({ claiming: false });
      }
    }
  },

  openCurrent() {
    if (this.data.today) this.openAssignment(this.data.today.id);
  },

  openAssignment(id) {
    wx.redirectTo({
      url: `/subpackages/task/detail/index?id=${id}`,
      fail: () => wx.showToast({ title: "任务打开失败，请重试", icon: "none" }),
    });
  },
});
