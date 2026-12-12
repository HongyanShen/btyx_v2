const { accountGroups, openAccounts, selectAccount, closeAccounts } = require("../account-picker");
const { mediaTypeLabel } = require("../../../services/labels");
const { promptTaskEnrollment } = require("../../../services/task-preview");
const config = require("../../../services/config");
const { EnrollmentStatus, VideoPreviewState } = require("../../../services/generated/enums");
const {
  loadMarketingTasks,
  loadGroupPage,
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
    return { action: "", actionLabel: "今日已无领取名额" };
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
    if (user.status === EnrollmentStatus.EnrollmentApproved) {
      return { action: "agreement", actionLabel: "去确认协议" };
    }
    return { action: "enrollment", actionLabel: "领取任务" };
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

function groupCards(groups) {
  return groups.map(group => ({
    ...group,
    price: formatFen(group.price_fen || "0"),
    hasMedia: !!group.thumbnails?.length,
    kind: mediaTypeLabel(group.media_type),
    thumbnails: (group.thumbnails || []).map((item, index) => ({
      index,
      ...item,
      video: item.media_type === "video/mp4",
    })),
    platformLabels: (group.platforms || []).map(platform => platform === "dy" ? "抖音" : "小红书"),
  }));
}

Page({
  promptTaskEnrollment,
  data: {
    ...displayPrices(config.marketingReferencePriceFen),
    stages: ["拿内容和要求", "按要求发布", "交链接", "奖励记账"],
    loading: true,
    claiming: false,
    listMode: true,
    detailMode: false,
    group: null,
    rulesOpen: false,
    bodyOpen: false,
    videoOpen: false,
    playingVideo: "",
    groups: [],
    hasGroups: false,
    nextCursor: "",
    moreError: "",
    loadingMore: false,
    error: "",
    signedIn: false,
    ready: false,
    blocked: false,
    today: null,
    action: "",
    actionLabel: "",
  },

  onLoad(options = {}) {
    this.batchID = options.batch || "";
    this.groupID = options.task || options.group || "";
    this.setData({ listMode: !this.groupID, detailMode: !!this.groupID });
    if (this.groupID) wx.setNavigationBarTitle({ title: "任务详情" });
    const pages = getCurrentPages();
    const previous = pages[pages.length - 2];
    if (!this.batchID && !this.groupID && previous?.route === "pages/home/index") {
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

  onHide() {
    if (this.data.videoOpen) this.closeVideo();
  },

  async load() {
    if (this.refreshing) {
      return;
    }

    this.refreshing = true;
    this.listRevision = (this.listRevision || 0) + 1;
    this.setData({ loading: true, error: "", moreError: "", loadingMore: false });

    try {
      const overview = this.initialOverview || loadMarketingTasks({ groupID: this.groupID, batchID: this.batchID });
      this.initialOverview = null;
      const {
        user,
        today,
        hasContent,
        priceFen,
        settlementLabel,
        claimReason = "", accountOptions = [], nextPlatforms = [], groups = [], nextCursor = "",
        dailyLimit = 1,
        used = today ? 1 : 0,
        allowMixedClaims = true,
        distributionBlocked = false,
      } = await overview;
      if (this.unloaded) {
        return;
      }

      const ready =
        user?.status === EnrollmentStatus.EnrollmentApproved &&
        !!user.consented;
      let rows = groupCards(groups);
      const detailGroupIndex = this.batchID && this.groupID && rows.length ? 0 : rows.findIndex(item => item.id === this.groupID);
      const group = rows[detailGroupIndex] || null;
      const offerPrice = group?.price_fen ||
        ((used >= dailyLimit || distributionBlocked) && today?.price_fen) ||
        priceFen ||
        config.marketingReferencePriceFen;

      const platforms = group?.platforms || nextPlatforms;
      const publishingGroups = accountGroups(platforms, accountOptions);
      let inspectAccounts = false;
      const action = claimAction(user, ready, today, hasContent, dailyLimit, used, distributionBlocked);
      if (ready && claimReason) Object.assign(action, { action: "", actionLabel: claimReason });
      if (this.groupID && user && !group) Object.assign(action, {action: "", actionLabel: "任务已下架"});
      else if (group?.unavailable_reason) Object.assign(action, {action:"", actionLabel:group.unavailable_reason});
      else if (group && group.remaining === 0) Object.assign(action, {action: "", actionLabel: "该素材已被领取"});
      else if (group && ready && publishingGroups.some(item => item.required && item.empty)) {
        inspectAccounts = true;
        Object.assign(action, { action: "", actionLabel: "所需平台缺少可用账号" });
      } else if (group && ready && publishingGroups.some(item => item.required && item.options.every(option => option.remaining <= 0))) {
        inspectAccounts = true;
        const unavailable = publishingGroups.find(group => group.required && group.options.every(option => option.remaining <= 0));
        const reason = unavailable.options.find(option => option.disabled_reason)?.disabled_reason;
        Object.assign(action, { action: "", actionLabel: reason || "今日已无领取名额" });
      }
      let cursor = nextCursor;
      let pagesLoaded = 1;
      const previousPages = !this.groupID && user ? this.pagesLoaded || 1 : 1;
      while (cursor && pagesLoaded < previousPages) {
        const next = await loadGroupPage({ batchID: this.batchID, after: cursor });
        if (this.unloaded) return;
        rows = rows.concat(groupCards(next.groups || []));
        cursor = next.next_group_cursor || "";
        pagesLoaded++;
      }
      this.pagesLoaded = pagesLoaded;
      this.setData({
        groups: rows,
        hasGroups: rows.length > 0,
        nextCursor: cursor,
        group,
        detailGroupIndex,
        hasMoreBody: !!group?.body && group.body.trim() !== (group.excerpt || "").trim(),
        listMode: !this.groupID && !!user && (ready || user.status !== EnrollmentStatus.EnrollmentApproved),
        accountGroups: publishingGroups,
        inspectAccounts,
        choosing: false,
        selected: {},
        ...displayPrices(offerPrice),
        ...action,
        allowMixedClaims,
        distributionBlocked,
        dailyLimit,
        used,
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

  onReachBottom() {
    if (!this.data.moreError) return this.loadMore();
  },

  async loadMore() {
    const { nextCursor, listMode, loading, loadingMore, error } = this.data;
    if (!listMode || loading || loadingMore || error || !nextCursor) return;
    const revision = this.listRevision;
    const token = wx.getStorageSync(tokenKey);
    this.setData({ loadingMore: true, moreError: "" });
    try {
      const next = await loadGroupPage({ batchID: this.batchID, after: nextCursor });
      if (this.unloaded || revision !== this.listRevision || !isCurrentSession(token)) return;
      const seen = new Set(this.data.groups.map(group => group.id));
      const rows = groupCards(next.groups || []).filter(group => !seen.has(group.id));
      this.pagesLoaded = (this.pagesLoaded || 1) + 1;
      const groups = this.data.groups.concat(rows);
      this.setData({ groups, hasGroups: groups.length > 0, nextCursor: next.next_group_cursor || "" });
    } catch (error) {
      if (!this.unloaded && revision === this.listRevision) this.setData({ moreError: error.message });
    } finally {
      if (!this.unloaded && revision === this.listRevision) this.setData({ loadingMore: false });
    }
  },

  async previewGroupMedia(event) {
    const { group, media } = event.currentTarget.dataset;
    const card = this.data.groups[group];
    const item = card?.thumbnails?.[media];
    if (!item || this.data.videoOpen) return;
    if (!item.video) {
      if (item.url && !item.failed) {
        wx.previewImage({ current: item.url, urls: card.thumbnails.filter(row => !row.video && row.url && !row.failed).map(row => row.url) });
      }
      return;
    }

    const attempt = {};
    this.videoAttempt = attempt;
    this.setData({ videoOpen: true, playingVideo: "" });
    try {
      if (!item.file_id) throw new Error("请刷新任务列表再播放");
      const token = wx.getStorageSync(tokenKey);
      const result = await loadGroupPage({ groupID: card.id, previewFileID: item.file_id });
      if (this.unloaded || this.videoAttempt !== attempt) return;
      if (!isCurrentSession(token)) throw new Error("登录状态已变化，请重新打开");
      const video = result.groups?.find(row => row.id === card.id)?.thumbnails?.find(row => row.file_id === item.file_id);
      if (!video) throw new Error("素材已更新，请刷新任务列表");
      if ([VideoPreviewState.PreviewRunning, VideoPreviewState.PreviewDelayed].includes(video.preview_state)) {
        throw new Error("视频转码中，请稍后再试");
      }
      if (video.preview_state !== VideoPreviewState.PreviewReady || !video.playback_url) {
        throw new Error("视频暂时无法播放");
      }
      this.setData({ playingVideo: video.playback_url });
    } catch (error) {
      if (this.unloaded || this.videoAttempt !== attempt) return;
      this.closeVideo();
      wx.showToast({ title: error.message, icon: "none" });
    }
  },

  closeVideo() {
    this.videoAttempt = null;
    this.setData({ videoOpen: false, playingVideo: "" });
  },

  videoFailed() {
    this.closeVideo();
    wx.showToast({ title: "视频播放失败，请重新打开", icon: "none" });
  },

  thumbnailFailed(event) {
    const { group, media, url } = event.currentTarget.dataset;
    if (this.data.groups[group]?.thumbnails?.[media]?.url === url) {
      const changes = { [`groups[${group}].thumbnails[${media}].failed`]: true };
      if (this.data.detailMode && Number(group) === this.data.detailGroupIndex && Number(media) === 0) {
        changes["group.thumbnails[0].failed"] = true;
      }
      this.setData(changes);
    }
  },

  toggleRules() {
    this.setData({ rulesOpen: !this.data.rulesOpen });
  },

  toggleBody() {
    this.setData({ bodyOpen: !this.data.bodyOpen });
  },

  openGroup(event) {
    wx.navigateTo({url: "/subpackages/task/today/index?task=" + encodeURIComponent(event.currentTarget.dataset.id)});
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
        return this.openAccounts();
      case "open":
        return this.openAssignment(this.data.today.id);
      case "login":
        return openLogin();
      case "agreement":
        return wx.navigateTo({ url: "/subpackages/member/agreement/index" });
      case "enrollment":
        return promptTaskEnrollment();
    }
  },

  openAccounts,
  selectAccount,
  closeAccounts,
  async claimToday() {
    if (!this.groupID || this.data.claiming || !this.data.choosing || !this.data.accountsReady) return;
    const choices = this.data.selected;

    const date = marketingBusinessDate();
    if (this.claimAttempt?.date !== date) {
      this.claimAttempt = { date, key: newKey() };
    }

    this.setData({ claiming: true });

    try {
      const token = wx.getStorageSync(tokenKey);
      if (wx.requestSubscribeMessage) await subscribe("claim");
      const assignment = await post("/tasks/claim", { ...(this.batchID ? {batch_id: this.batchID} : {task_id: this.groupID}), accounts: choices }, this.claimAttempt.key);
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
        choosing: false,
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
