const { startSession } = require("./services/session");

const inviteEntry = require("./services/invite-entry");

App({
  onLaunch(options) {
    inviteEntry.open(options, "launch");
  },
  onShow(options) {
    if (inviteEntry.open(options, "show")) return;
    return startSession().then(() => require("./services/subscriptions").flushPending()).catch(() => {});
  },
  globalData: {},
});
