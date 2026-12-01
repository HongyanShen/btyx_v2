function failureReason(error, fallback) {
  const message = error?.errMsg || "";
  const code = error?.errno;
  if (code === 112 || /api scope is not declared in the privacy agreement/i.test(message)) {
    return "小程序未声明剪贴板用途";
  }
  if (code === 104 || /privacy permission is not authorized/i.test(message)) {
    return "未同意隐私指引";
  }
  return Number.isInteger(code) ? fallback + "（" + code + "）" : fallback;
}

function copyText(text, { success, fail } = {}) {
  if (typeof text !== "string" || !text.trim()) {
    wx.showToast({ title: "没有可复制的内容", icon: "none" });
    return;
  }

  function manualCopy(reason) {
    fail?.();
    wx.showToast({ title: reason + "，请长按原文复制", icon: "none", duration: 3500 });
  }

  function write() {
    wx.setClipboardData({
      data: text,
      success() {
        success?.();
        wx.showToast({ title: "已复制", icon: "success" });
      },
      fail: (error) => manualCopy(failureReason(error, "剪贴板写入失败")),
    });
  }

  if (typeof wx.setClipboardData !== "function") {
    manualCopy("当前微信不支持自动复制");
  } else if (typeof wx.requirePrivacyAuthorize === "function") {
    wx.requirePrivacyAuthorize({
      success: write,
      fail: (error) => manualCopy(failureReason(error, "隐私授权失败")),
    });
  } else {
    write();
  }
}

module.exports = { copyText };
