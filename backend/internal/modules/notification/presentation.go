package notification

import (
	"net/url"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
	"github.com/segmentio/ksuid"
)

func noticeTaskPath(n *ent.Notification) string {
	if n.ReferenceID == "" {
		return ""
	}

	id := url.QueryEscape(n.ReferenceID)
	switch n.Title {
	case "创作链接审核结果", "创作任务催办", "作品已驳回", "作品已通过，可发布并提交链接", "点赞奖励已核定":
		return "/subpackages/task/creative/index?work=" + id
	case "任务内容已更新":
		if strings.HasPrefix(n.Card.Page, "subpackages/task/creative/index?work=") {
			return "/subpackages/task/creative/index?work=" + id
		}
	case "营销任务已分配", "任务指派已撤回", "任务重新派发", "发布审核结果", linkReminderTitle, playbackReminderTitle:
	default:
		return ""
	}

	return "/" + wxnotice.Detail(id)
}

func noticeBody(n *ent.Notification) string {
	body := strings.TrimSpace(n.Body)
	if _, err := ksuid.Parse(body); err == nil || body == n.ReferenceID {
		body = ""
	}

	taskName := "这项任务"
	if body != "" {
		taskName = "「" + body + "」"
	}

	switch n.Title {
	case "营销任务已分配":
		return taskName + "已分配给你，请查看素材和发布要求。"
	case "任务内容已更新":
		return taskName + "的素材或要求已更新，请查看最新任务详情。"
	case linkReminderTitle:
		if strings.Contains(body, "：请提交") {
			return body
		}

		return taskName + "请及时提交发布链接。"
	case playbackReminderTitle:
		return "请查看" + taskName + "的播放数据提交要求。"
	case "作品已通过，可发布并提交链接":
		return taskName + "的创作作品已通过审核，请发布并提交链接。"
	case "点赞奖励已核定":
		return taskName + "的点赞奖励已核定，请查看任务中的兑奖结果。"
	case "发布审核结果":
		platform, result, ok := strings.Cut(body, "：")
		if ok && (platform == "dy" || platform == "xhs") {
			label := "抖音"
			if platform == "xhs" {
				label = "小红书"
			}

			status, reason, _ := strings.Cut(strings.TrimSpace(result), " ")
			switch status {
			case "approved":
				return label + "发布链接已通过审核，等待结算。"
			case "rejected":
				return strings.TrimSpace(label + "发布链接已驳回。 " + reason)
			}
		}
	case "提现结果":
		switch body {
		case "success":
			return "提现成功，款项已转入微信零钱。"
		case "failed", "cancelled":
			return "本次提现未完成，冻结金额已退回可提现余额。"
		}
	case "作品已驳回":
		reason := n.Card.Data["thing5"].Value
		if reason != "" && reason != "无" {
			return taskName + "的作品审核未通过，请修改后重新提交。原因：" + reason
		}
	}

	if body == "" {
		if noticeTaskPath(n) != "" {
			return "请查看任务详情，了解当前进度和发布要求。"
		}

		return n.Title
	}

	return body
}
