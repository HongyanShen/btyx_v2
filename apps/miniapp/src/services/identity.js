const weights = [7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2];
const minimumAgeError = "实名认证和报名均须年满 18 周岁";

function identityAgeError(value, now = new Date()) {
  const number = value.trim().toUpperCase();
  const invalid = "请输入有效的 18 位身份证号";
  if (!/^[0-9]{17}[0-9X]$/.test(number)) return invalid;

  const checksum = weights.reduce((sum, weight, index) => {
    return sum + Number(number[index]) * weight;
  }, 0);
  if (number[17] !== "10X98765432"[checksum % 11]) return invalid;

  const year = Number(number.slice(6, 10));
  const month = Number(number.slice(10, 12));
  const day = Number(number.slice(12, 14));
  if (year < 1800) return invalid;

  const birthday = new Date(Date.UTC(year, month - 1, day));
  const beijingDate = new Date(now.getTime() + 8 * 60 * 60 * 1000);
  if (
    birthday.getUTCMonth() !== month - 1 ||
    birthday.getUTCDate() !== day ||
    birthday > beijingDate
  ) {
    return invalid;
  }

  if (new Date(Date.UTC(year + 18, month - 1, day)) > beijingDate) {
    return minimumAgeError;
  }

  return "";
}

function updateIdentityFields(page, identity, ageError, fields = {}) {
  const warn = ageError === minimumAgeError && page.data.ageError !== ageError;
  page.setData({ ...fields, "document.identity": identity, ageError, error: "" });
  if (warn) {
    wx.showModal({ title: "未满 18 周岁", content: ageError, showCancel: false });
  }
}

const identityFormEvents = {
  changeName(event) {
    this.setData({ "document.name": event.detail.value, error: "" });
  },

  changeIdentity(event) {
    const identity = event.detail.value.toUpperCase();
    const ageError = identity.length === 18 ? identityAgeError(identity) : "";
    updateIdentityFields(this, identity, ageError);
  },

  photoBusy(event) {
    this.setData({ uploading: event.detail.busy });
  },

  photoChanged(event) {
    const { side, fileID } = event.detail;
    const fields = { [`document.${side}_file_id`]: fileID };
    if (side === "front") {
      fields["document.name"] = "";
      fields["document.identity"] = "";
      fields.ageError = "";
    }

    this.setData({ ...fields, error: "" });
  },

  identityRecognized(event) {
    const { name, identity } = event.detail;
    updateIdentityFields(this, identity, identityAgeError(identity), {
      "document.name": name,
    });
  },
};

module.exports = { identityAgeError, identityFormEvents };
