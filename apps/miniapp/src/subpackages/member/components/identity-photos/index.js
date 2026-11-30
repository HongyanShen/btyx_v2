const { chooseImage, upload } = require("../../../../services/files");
const { profilePhotoURL } = require("../../../../services/profile");
const {
  addIdentityWatermark,
} = require("../../../../services/identity-watermark");
const { post } = require("../../../../services/request");

Component({
  properties: {
    disabled: Boolean,
    frontId: String,
    backId: String,
  },

  data: {
    front: "",
    back: "",
    busy: "",
    watermarking: false,
    recognizing: false,
    uploadError: "",
    recognitionError: "",
  },
  observers: {
    "frontId, backId"() {
      this.restoreSide("front");
      this.restoreSide("back");
    },
  },

  methods: {
    async restoreSide(side, force = false) {
      const id = this.data[side + "Id"] || "";
      this.photoIds = this.photoIds || {};
      if (!force && this.photoIds[side] === id) return;
      this.photoIds[side] = id;
      this.setData({ [side]: "" });
      if (!id) return;
      const src = await profilePhotoURL(id);
      if (this.photoIds[side] === id) this.setData({ [side]: src });
    },
    async previewPhoto(event) {
      const side = event.currentTarget.dataset.side;
      if (!this.data[side] && this.data[side + "Id"]) await this.restoreSide(side, true);
      const current = this.data[side];
      if (!current) {
        wx.showToast({ title: "照片未能加载，请重试", icon: "none" });
        return;
      }
      wx.previewImage({
        current, urls: [this.data.front, this.data.back].filter(Boolean),
        fail: ({ errMsg } = {}) => {
          if (errMsg?.includes("cancel")) return;
          this.restoreSide(side, true);
          wx.showToast({ title: "预览失败，请重试", icon: "none" });
        },
      });
    },
    photoError(event) {
      const { side, src } = event.currentTarget.dataset;
      if (src === this.data[side]) this.setData({ [side]: "" });
    },
    setBusy(side) {
      this.setData({ busy: side });
      this.triggerEvent("busy", { busy: !!side });
    },

    async choosePhoto(event) {
      if (this.data.busy || this.data.disabled) return;

      const { side } = event.currentTarget.dataset;
      this.setBusy(side);

      try {
        let source;
        try {
          source = await chooseImage();
        } catch {
          return;
        }

        this.setData({ uploadError: "" });
        const canvas = await new Promise((resolve) => {
          this.setData({ watermarking: true }, () => {
            this.createSelectorQuery()
              .select(".identity-canvas")
              .fields({ node: true }, (result) => resolve(result?.node))
              .exec();
          });
        });
        const watermarked = await addIdentityWatermark(canvas, source);
        const fileID = await upload(watermarked);
        this.photoIds = { ...this.photoIds, [side]: fileID };
        this.setData({ [side]: watermarked });
        this.triggerEvent("photo", { side, fileID });

        if (side === "front") {
          this.frontFileID = fileID;
          await this.recognize();
        }
      } catch (error) {
        this.setData({ uploadError: error.message });
      } finally {
        this.setData({ watermarking: false });
        this.setBusy("");
      }
    },

    async retryRecognition() {
      if (this.data.busy || this.data.disabled || !this.frontFileID) return;

      this.setBusy("front");
      try {
        await this.recognize();
      } finally {
        this.setBusy("");
      }
    },

    async recognize() {
      this.setData({ recognizing: true, recognitionError: "" });
      try {
        const result = await post("/me/identity/recognize", {
          file_id: this.frontFileID,
        });
        this.triggerEvent("recognize", result);
      } catch (error) {
        this.setData({ recognitionError: error.message });
      } finally {
        this.setData({ recognizing: false });
      }
    },
  },
});
