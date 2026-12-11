const { getCurrentAgreement } = require("../../../services/agreement");
const { stopReading, watchAgreementEnd } = require("./reading");
const { request, post } = require("../../../services/request");

Page({
  data: {
    loading: true,
    error: "",
    agreement: null,
    consented: false,
    checked: false,
    readReady: false,
    readSeconds: 0,
    submitting: false,
  },

  async onShow() {
    this.readHidden = false;
    const load = {};
    this.activeLoad = load;
    const { agreement: previous, checked: wasChecked, readReady } = this.data;
    stopReading(this);
    this.setData({
      loading: true,
      error: "",
      agreement: null,
      consented: false,
      checked: false,
      readReady: false,
      readSeconds: 0,
    });
    try {
      const agreement = await getCurrentAgreement();
      if (!agreement) return;

      const user = await request("/me");
      if (load !== this.activeLoad) return;
      this.setData({
        agreement,
        consented: user.consented,
        checked: previous?.id === agreement.id && wasChecked,
        readReady: previous?.id === agreement.id && readReady,
      });
    } catch (error) {
      if (load === this.activeLoad) this.setData({ error: error.message });
    } finally {
      if (load === this.activeLoad) this.setData({ loading: false }, () => {
        if (!this.data.consented) watchAgreementEnd(this);
      });
    }
  },

  onHide() {
    this.readHidden = true;
    this.activeLoad = null;
    stopReading(this);
  },

  onUnload() {
    this.onHide();
  },

  toggle(event) {
    if (!this.data.readReady) return;
    this.setData({ checked: event.detail.value.length > 0 });
  },

  async confirm() {
    const { agreement, checked, submitting } = this.data;
    if (!agreement?.id || !this.data.readReady || !checked || submitting || this.data.consented) {
      return;
    }

    this.setData({ submitting: true, error: "" });

    try {
      await post("/agreement/consent", {
        agreement_id: agreement.id,
      });
      this.setData({ consented: true });
      wx.showToast({ title: "协议已确认", icon: "success" });
    } catch (error) {
      this.setData({ error: error.message });
    } finally {
      this.setData({ submitting: false });
    }
  },
});
