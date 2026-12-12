import { post } from "../../api/client.js";
import "./creative-reminders.js";
import { download } from "../../api/files.js";
import { releaseMarketingCovers } from "./marketing-covers.js";
import {
  finishCreativeAction,
  showCreativeAction,
  showCreativeSuccess,
  showFileError,
} from "./creative-feedback.js";

showCreativeSuccess();

function fen(raw) {
  const value = String(raw).trim();
  if (!/^\d+(\.\d{1,2})?$/.test(value))
    throw new Error("金额请填写非负元数，最多两位小数");
  const [whole, part = ""] = value.split(".");
  return (whole + part.padEnd(2, "0")).replace(/^0+(?=\d)/, "");
}

async function createTask(data) {
  const amounts = data.getAll("tier_reward");
  const uppers = data.getAll("tier_upper");
  const tiers = data.getAll("tier_likes").map((value, index) => {
    const likes = Number(value);
    const upper = Number(uppers[index]);
    const reward = fen(amounts[index]);
    if (upper <= likes || (index && Number(uppers[index - 1]) !== likes))
      throw new Error("请检查点赞区间，相邻档位的边界须一致");
    if (reward === "0") throw new Error("奖励须大于零");
    return { likes, upper_likes: upper, reward_fen: reward };
  });
  const start = data.get("start"),
    end = data.get("end");
  const reward = data.get("reward"),
    rewardEnd = data.get("reward_end");
  if (start >= end || (tiers.length && (reward < end || rewardEnd <= reward)))
    throw new Error("请检查投稿和兑奖时间，兑奖须在投稿截止后，截止须晚于开始");
  const fee = fen(data.get("fee"));
  const platforms = data.getAll("platforms");
  return post("/creative/tasks", {
    title: data.get("title").trim(),
    project: data.get("project").trim(),
    requirements: data.get("requirements").trim(),
    copy_text: data.get("copy_text").trim() || "文案内容不限",
    topics: data.get("topics").trim(),
    difficulty: data.get("difficulty"),
    ideas: data.get("ideas").trim(),
    restrictions: data.get("restrictions").trim(),
    media_type: data.get("media_type"),
    files: data.getAll("files"),
    platforms,
    creation_fen: fee,
    tiers,
    reward_mode:
      tiers.length && platforms.length > 1
        ? data.get("like_mode")
        : platforms[0],
    claim_limit: Number(data.get("claim_limit")),
    material_url: data.get("material_url").trim(),
    material_password: data.get("material_password").trim(),
    publish_days: Number(data.get("days")),
    starts_at: start + ":00+08:00",
    ends_at: end + ":00+08:00",
    reward_at: (tiers.length ? reward : end) + ":00+08:00",
    reward_until: tiers.length ? rewardEnd + ":00+08:00" : null,
  });
}

function validateFields(form, fields) {
  const invalid = Array.from(fields).find(
    (field) => field.willValidate && !field.validity.valid,
  );
  if (!invalid) return true;
  const label =
    invalid.getAttribute("aria-label") ||
    invalid.labels?.[0]?.textContent.trim() ||
    "此项";
  const output = form.querySelector("output");
  output.textContent = invalid.validity.valueMissing
    ? "请填写" + label
    : label + "，" + invalid.validationMessage;
  invalid.setAttribute("aria-invalid", "true");
  invalid.focus();
  return false;
}

document.addEventListener("submit", async (event) => {
  const form = event.target.closest("form[data-creative-action]");
  if (!form) return;
  event.preventDefault();
  const button = event.submitter;
  if (
    form.dataset.busy ||
    !button ||
    form.querySelector('[data-file-widget][aria-busy="true"]')
  )
    return;
  if (
    form.dataset.creativeAction === "create" &&
    !form.elements.project.value
  ) {
    form.querySelector("output").textContent = "请选择艺人／项目";
    form.querySelector("[data-project-toggle]").focus();
    return;
  }
  const likesInput = button.hasAttribute("data-save-likes")
    ? button.closest(".creative-platform").querySelector("input[data-platform]")
    : null;
  if (!validateFields(form, likesInput ? [likesInput] : form.elements)) return;
  if (button.dataset.confirm) {
    const id = form.dataset.id;
    if (form.dataset.creativeAction === "visibility") {
      const online = form.dataset.online === "true";
      showCreativeAction(button, async () => {
        await post("/creative/tasks/" + id + "/visibility", { online });
        return online ? "创作任务已上架" : "创作任务已下架";
      });
    } else if (form.dataset.creativeAction === "award") {
      const inputs = [...form.querySelectorAll("input[data-platform]")];
      showCreativeAction(button, async () => {
        await post("/creative/works/" + id + "/award", {
          links: inputs.map((input) => ({
            platform: input.dataset.platform,
            likes: Number(input.value),
          })),
        });
        return "点赞奖励已核定，已进入待结算";
      });
    }
    return;
  }
  const output = form.querySelector("output");
  const data = new FormData(form);
  const widget = form.querySelector("[data-file-widget]");
  if (widget) widget.inert = true;
  form.dataset.busy = "true";
  button.disabled = true;
  const reject = form.querySelector("[data-reject-work]");
  if (reject) reject.disabled = true;
  output.textContent = "正在提交";
  const id = form.dataset.id;
  try {
    if (likesInput) {
      likesInput.readOnly = true;
      await post("/creative/works/" + id + "/likes", {
        platform: likesInput.dataset.platform,
        likes: likesInput.valueAsNumber,
      });
      output.textContent = button.dataset.saveLikes + "点赞数已保存";
    } else if (form.dataset.creativeAction === "create") {
      await createTask(data);
      finishCreativeAction("创作任务已新建并上架");
    } else if (form.dataset.creativeAction === "edit") {
      await post("/creative/tasks/" + id + "/edit", {
        title: data.get("title"),
        requirements: data.get("requirements"),
        copy: data.get("copy"),
        topics: data.get("topics"),
        claim_limit: Number(data.get("claim_limit")),
        material_url: data.get("material_url"),
        material_password: data.get("material_password"),
        clear_tiers: data.has("clear_tiers"),
        creation_fen: fen(data.get("fee")),
        files: data.getAll("files"),
      });
      finishCreativeAction("创作任务已更新");
    } else if (form.dataset.creativeAction === "link-review") {
      const option = form.elements.platforms.selectedOptions[0];
      const decision = data.get("decision");
      const reason = (data.get("reason") || "").trim();
      if (!option?.value || !["approve", "reject"].includes(decision))
        throw new Error("请选择发布平台和审核结果");
      if (decision === "reject" && !reason) throw new Error("请填写不通过原因");
      await post("/creative/works/" + id + "/review", {
        platform: option.value,
        revision: Number(option.dataset.revision),
        approve: decision === "approve",
        reason: decision === "reject" ? reason : "",
      });
      finishCreativeAction("审核结果已保存，已通知分发员");
    } else if (form.dataset.creativeAction === "review") {
      await post("/creative/works/" + id + "/review", {
        revision: Number(form.dataset.revision),
        approve: true,
        reason: "",
      });
      finishCreativeAction("已通过，分发员可以发布了");
    }
  } catch (error) {
    output.textContent = error.message;
  } finally {
    if (likesInput) likesInput.readOnly = false;
    if (widget) widget.inert = false;
    delete form.dataset.busy;
    button.disabled = false;
    if (reject) reject.disabled = false;
  }
});
document.addEventListener("keydown", (event) => {
  if (event.key !== "Enter" || !event.target.matches("input[data-platform]"))
    return;
  const save = event.target
    .closest(".creative-platform")
    ?.querySelector("[data-save-likes]");
  if (save) {
    event.preventDefault();
    save.form.requestSubmit(save);
  }
});
document.addEventListener("click", (event) => {
  const button = event.target.closest("[data-reject-work]");
  if (!button || button.disabled) return;
  const { id, revision } = button.form.dataset;
  showCreativeAction(button, async (reason) => {
    await post("/creative/works/" + id + "/review", {
      revision: Number(revision),
      approve: false,
      reason,
    });
    return "已驳回，分发员能看到原因";
  });
});
document.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-creative-file]");
  if (!button || button.disabled) return;
  button.parentElement.querySelector(".file-feedback")?.remove();
  button.disabled = true;
  try {
    await download(button.dataset.creativeFile);
  } catch (error) {
    showFileError(button, error.message);
  } finally {
    button.disabled = false;
  }
});
const defaultTiers = [
  [3000, 5000, "100"],
  [5000, 10000, "266"],
  [10000, 50000, "466"],
  [50000, 100000, "888"],
  [100000, 300000, "1500"],
];

function appendTier(group, values) {
  const row = group.querySelector("template").content.cloneNode(true);
  const fields = row.querySelectorAll("input");
  fields.forEach((field, index) => {
    field.value = values[index];
  });
  group.querySelector("tbody").append(row);
  syncRewards(group);
}

function syncRewards(group) {
  const enabled = !!group.querySelector("tbody tr");
  const form = group.closest("form");
  for (const node of form.querySelectorAll("[data-reward-settings]")) {
    node.hidden = !enabled;
    for (const field of node.querySelectorAll("input, select"))
      field.disabled = !enabled;
  }
}

function showRewardPlatforms(form) {
  const selected = form.querySelectorAll('[name="platforms"]:checked');
  const single = selected.length === 1;
  form.querySelector("[data-single-reward]").hidden = !single;
  form.querySelector("[data-dual-reward]").hidden = single;
  if (single) {
    const platform = selected[0].labels[0].textContent.trim();
    form.querySelector("[data-reward-platform-name]").textContent =
      "按" + platform + "点赞数核算";
  }
}

function openEditor(dialog) {
  const form = dialog.querySelector("form");
  form.reset();
  for (const field of form.querySelectorAll('[aria-invalid="true"]'))
    field.removeAttribute("aria-invalid");
  form.querySelector("output").textContent = "";
  const group = form.querySelector("[data-creative-tiers]");
  group.querySelector("tbody").replaceChildren();
  for (const tier of defaultTiers) appendTier(group, tier);
  showRewardPlatforms(form);
  const list = form.querySelector("[data-file-list]");
  if (list) {
    releaseMarketingCovers(list);
    list.replaceChildren();
    form.querySelector("[data-file-status]").hidden = true;
  }
  dialog.showModal();
  dialog.querySelector(".creative-fields").scrollTop = 0;
}

document.addEventListener("click", async (event) => {
  const target = event.target;
  const preview = target.closest("[data-creative-preview]");
  if (preview) {
    document.getElementById(preview.dataset.creativePreview).showModal();
    return;
  }
  const copy = target.closest("[data-copy-topics]");
  if (copy) {
    try {
      await navigator.clipboard.writeText(copy.dataset.copyTopics);
      copy.textContent = "已复制";
    } catch {
      copy.textContent = "请选择话题文字复制";
    }
    return;
  }
  if (target.closest("[data-creative-create]")) {
    openEditor(document.getElementById("creative-create-editor"));
    return;
  }
  const editor = target.closest(".creative-editor");
  if (!editor || editor.querySelector("form").dataset.busy) return;
  const form = editor.querySelector("form");
  const group = target.closest("[data-creative-tiers]");
  if (!group) return;
  const rows = group.querySelectorAll("tbody tr");
  const last = rows[rows.length - 1];
  if (target.closest("[data-add-tier]")) {
    if (!last) {
      appendTier(group, defaultTiers[0]);
      group.querySelector("tbody input").focus();
      return;
    }
    if (!validateFields(form, last.querySelectorAll("input"))) return;
    try {
      const upper = last.querySelector("[name=tier_upper]").valueAsNumber;
      const cents =
        BigInt(fen(last.querySelector("[name=tier_reward]").value)) + 10000n;
      const remainder = cents % 100n;
      const amount =
        String(cents / 100n) +
        (remainder ? "." + String(remainder).padStart(2, "0") : "");
      appendTier(group, [upper, upper * 2, amount]);
      group.querySelector("tbody tr:last-child input").focus();
      form.querySelector("output").textContent = "";
    } catch (error) {
      form.querySelector("output").textContent = error.message;
    }
  } else if (target.closest("[data-remove-tier]")) {
    const row = target.closest("tr");
    if (row.previousElementSibling && row.nextElementSibling) {
      row.previousElementSibling.querySelector("[name=tier_upper]").value =
        row.nextElementSibling.querySelector("[name=tier_likes]").value;
    }
    row.remove();
    syncRewards(group);
    form.querySelector("output").textContent = "";
  }
});

document.addEventListener("change", (event) => {
  const field = event.target;
  const form = field.closest(".creative-editor form");
  if (!form) return;
  if (field.name === "platforms") {
    const platforms = [...form.querySelectorAll("[name=platforms]")];
    if (!platforms.some((box) => box.checked))
      platforms.find((box) => box !== field).checked = true;
    showRewardPlatforms(form);
  } else if (field.name === "tier_upper") {
    const next = field.closest("tr").nextElementSibling;
    if (next) next.querySelector("[name=tier_likes]").value = field.value;
  } else if (field.name === "tier_likes") {
    const previous = field.closest("tr").previousElementSibling;
    if (previous)
      previous.querySelector("[name=tier_upper]").value = field.value;
  }
});

document.addEventListener("input", (event) => {
  const form = event.target.closest("form[data-creative-action]");
  if (form && event.target.validity?.valid)
    event.target.removeAttribute("aria-invalid");
  if (form && !form.dataset.busy) form.querySelector("output").textContent = "";
});

document.addEventListener("click", (event) => {
  const button = event.target.closest?.("[data-creative-edit]");
  if (button)
    document
      .getElementById("creative-edit-" + button.dataset.creativeEdit)
      ?.showModal();
});

document.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-check-link]");
  if (!button || button.disabled) return;
  button.disabled = true;
  button.textContent = "检测中…";
  try {
    await post(
      "/creative/works/" +
        encodeURIComponent(button.dataset.checkWork) +
        "/links/" +
        encodeURIComponent(button.dataset.checkLink) +
        "/check",
      {},
    );
    location.reload();
  } catch (error) {
    button.disabled = false;
    button.textContent = "重新检测";
    window.alert(error.message);
  }
});

document.addEventListener("click", (event) => {
  const button = event.target.closest("[data-review-creative-links]");
  if (!button) return;
  const dialog = document.getElementById(button.dataset.reviewCreativeLinks);
  const form = dialog.querySelector("form");
  form.reset();
  form.querySelector("output").textContent = "";
  dialog.showModal();
});
