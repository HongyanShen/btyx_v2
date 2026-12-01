const development =
  typeof wx !== "undefined" &&
  wx.getAccountInfoSync?.()?.miniProgram?.envVersion === "develop";

module.exports = Object.freeze({
  apiBase: development
    ? "https://dev-btyx-mini-api.baituber.cn/api/v1"
    : "https://btyx-mini-api.baituber.cn/api/v1",
  tokenKey: development ? "btyx-dev-session" : "btyx-session",
  memberKey: development ? "btyx-dev-member-id" : "btyx-member-id",
  allowLocalDemo: false,
  marketingReferencePriceFen: "750",
});
