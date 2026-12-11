package creative

import (
	"context"
	"slices"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
	"github.com/segmentio/ksuid"
)

type ReminderInput struct {
	Kind    enum.CreativeReminder `json:"kind"`
	Note    string                `json:"note"`
	Preview string                `json:"preview"`
}

type ReminderOption struct {
	Kind    enum.CreativeReminder
	Label   string
	Message string
}

type reminderState struct {
	paid       bool
	hasTiers   bool
	reason     string
	lastLink   *time.Time
	linked     []enum.Platform
	exceptions []enum.Platform
}

func (state reminderState) visibleUntil(brief *ent.CreativeTask) time.Time {
	return app.BeijingTime(*state.lastLink).AddDate(0, 0, brief.PublishDays)
}

func platformNames(platforms []enum.Platform) string {
	var names []string
	for _, platform := range platforms {
		switch platform {
		case enum.PlatformDouyin:
			names = append(names, "抖音")
		case enum.PlatformXiaohongshu:
			names = append(names, "小红书")
		}
	}

	return strings.Join(names, "、")
}

func (row Participant) reminderOptions(brief *ent.CreativeTask, now time.Time) []ReminderOption {
	if row.WorkStatus == enum.CreativeCancelled || row.paid && (row.WorkStatus == enum.CreativeRewarded || row.WorkStatus == enum.CreativeLinked && !row.hasTiers) {
		return nil
	}

	var options []ReminderOption
	if len(row.exceptions) != 0 {
		message := platformNames(row.exceptions) + "作品链接当前不可见。如需申诉，请填写原因并上传平台违规或下架通知截图。"
		options = append(options, ReminderOption{enum.RemindException, "处理链接不可见异常", message})
	}

	if now.Before(brief.EndsAt) {
		switch row.WorkStatus {
		case enum.CreativeDraft:
			options = append(options, ReminderOption{enum.RemindSubmit, "提交创作作品", "请按任务要求提交作品和发布文案，方便运营审核。"})
		case enum.CreativeRejected:
			message := "请按审核意见修改后重新提交。上次驳回原因：" + row.reason
			options = append(options, ReminderOption{enum.RemindRevise, "修改并重新提交作品", message})
		case enum.CreativeApproved:
			var missing []enum.Platform
			for _, platform := range brief.Platforms {
				if !slices.Contains(row.linked, platform) {
					missing = append(missing, platform)
				}
			}

			if len(row.linked) == 0 {
				message := "你的作品已通过审核，请用领取时选定的账号发布到" + platformNames(missing) + "。"
				options = append(options, ReminderOption{enum.RemindPublish, "发布已通过的作品", message})
			}

			if len(missing) != 0 {
				message := "请提交" + platformNames(missing) + "的作品链接。"
				options = append(options, ReminderOption{enum.RemindLinks, "提交或补齐发布链接", message})
			}
		}
	}

	if row.lastLink != nil && len(row.exceptions) == 0 && (row.WorkStatus == enum.CreativeLinked || row.WorkStatus == enum.CreativeRewarded) {
		until := row.visibleUntil(brief)
		if now.Before(until) {
			message := "请将" + platformNames(row.linked) + "作品保持公开至北京时间" + until.Format("2006-01-02 15:04") + "，以便核验。"
			options = append(options, ReminderOption{enum.RemindVisible, "保持作品公开可见", message})
		}
	}

	return append(options, ReminderOption{
		Kind:  enum.RemindCustom,
		Label: "自定义提醒",
	})
}

func (s *Service) Remind(ctx context.Context, actor, id, key string, in ReminderInput) error {
	if _, err := ksuid.Parse(key); err != nil {
		return app.Invalid("催办请求标识无效，请重新打开领取明细")
	}

	note := strings.TrimSpace(in.Note)
	if in.Kind == enum.RemindCustom && note == "" {
		return app.Invalid("请填写自定义提醒内容")
	}

	return s.change(ctx, id, "", func(tx *ent.Tx, work *ent.CreativeWork, brief *ent.CreativeTask) error {
		const title = "创作任务催办"
		existing, err := tx.Notification.Get(ctx, key)
		if err == nil {
			if existing.UserID == work.UserID && existing.ReferenceID == id && existing.Title == title && existing.Body == in.Preview {
				return nil
			}

			return app.Conflict("催办请求已使用，请重新打开领取明细")
		}

		if !ent.IsNotFound(err) {
			return err
		}

		list, err := s.participants(ctx, tx.Client(), brief, id)
		if err != nil {
			return err
		}

		if len(list.Rows) == 0 || !list.Rows[0].CanRemind {
			return app.Conflict("当前任务已结束催办，请重新打开领取明细")
		}

		for _, option := range list.Rows[0].Reminders {
			if option.Kind != in.Kind {
				continue
			}

			message := option.Message
			if note != "" {
				if message != "" {
					message += "\n补充说明："
				}

				message += note
			}

			body := brief.Title + "：" + message
			if body != in.Preview {
				return app.Conflict("催办文案已变化，请重新打开领取明细并预览")
			}

			card := wxnotice.TaskStatus(brief.Title, option.Label, message, "subpackages/task/creative/index?work="+id)
			if err := s.NotifyWithID(ctx, tx, key, work.UserID, title, body, id, card); err != nil {
				return err
			}

			return app.Audit(ctx, tx, actor, enum.AuditCreativeRemind, id, option.Label)
		}

		return app.Conflict("当前进度不适用此催办内容，请重新打开领取明细")
	})
}
