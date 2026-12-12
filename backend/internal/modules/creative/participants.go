package creative

import (
	"context"
	"encoding/json"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

type ParticipantList struct {
	CanRemind bool
	Title     string
	Limit     int
	Rows      []Participant
}

type Participant struct {
	Reminders []ReminderOption
	reminderState
	UserID     string
	ID         string
	CanRemind  bool
	RealName   string
	Name       string
	Accounts   []ParticipantAccount
	ClaimedAt  time.Time
	Step       string
	Status     string
	WorkStatus enum.CreativeWorkStatus
}

type ParticipantAccount struct {
	Platform enum.Platform
	Handle   string
}

// A verified author on a submitted link identifies the account actually used.
// Multiple approved accounts on the member profile alone cannot identify it.
const participantQuery = `
SELECT w.id, w.user_id, COALESCE(u.nickname,''), COALESCE(v.name_cipher,''), w.publishing_accounts, w.publishing_handles, w.created_at, w.status,
       COALESCE(l.platform,''), COALESCE(NULLIF(a.handle,''),l.author_account_id,''),
       max(l.created_at) OVER (PARTITION BY w.id),
       COALESCE((SELECT bool_and(e.amount_fen=0 OR e.batch_id<>'') FROM creative_earnings e WHERE e.work_id=w.id),false),
       EXISTS(SELECT 1 FROM creative_tiers t WHERE t.task_id=w.task_id), COALESCE(w.reason,''),
       COALESCE(l.visibility=$4 AND NOT EXISTS(
           SELECT 1 FROM traffic_appeals ap WHERE ap.submission_id=l.id AND ap.creative_work_id=w.id
           AND ap.revision=w.revision AND ap.settlement_exception AND (ap.status=$5 OR NOT $6)
       ),false)
FROM creative_works w
LEFT JOIN users u ON u.id=w.user_id AND NOT u.deleted
LEFT JOIN user_verifications v ON v.user_id=u.id AND v.verified_at IS NOT NULL
LEFT JOIN creative_links l ON l.work_id=w.id
LEFT JOIN distribution_accounts a ON a.user_id=w.user_id AND a.platform=l.platform
    AND a.account_id=l.author_account_id AND NOT a.deleted
WHERE w.task_id=$1 AND w.status<>$2 AND ($3='' OR w.id=$3)
ORDER BY w.created_at DESC,w.id,l.platform`

func (s *Service) Participants(ctx context.Context, taskID string) (ParticipantList, error) {
	brief, err := s.Client.CreativeTask.Get(ctx, taskID)
	if err != nil {
		return ParticipantList{}, app.WrapMissing(err)
	}

	return s.participants(ctx, s.Client, brief, "")
}

func (s *Service) participants(ctx context.Context, client *ent.Client, brief *ent.CreativeTask, workID string) (ParticipantList, error) {
	policy, err := task.LoadMarketingPolicy(ctx, client)
	if err != nil {
		return ParticipantList{}, err
	}

	result := ParticipantList{
		Title: brief.Title,
		Limit: brief.ClaimLimit,
	}
	rows, err := client.QueryContext(ctx, participantQuery, brief.ID, enum.CreativeCancelled, workID, enum.VisibilityUnavailable, enum.AppealPending, policy.RepeatAppeal)
	if err != nil {
		return ParticipantList{}, err
	}

	defer rows.Close()

	now := s.Now()
	var previousID string
	for rows.Next() {
		var id string
		var row Participant
		var account ParticipantAccount
		var appealOpen bool
		var nameCipher string
		var ids, handles []byte
		err := rows.Scan(&id, &row.UserID, &row.Name, &nameCipher, &ids, &handles, &row.ClaimedAt, &row.WorkStatus, &account.Platform, &account.Handle,
			&row.lastLink, &row.paid, &row.hasTiers, &row.reason, &appealOpen)
		if err != nil {
			return ParticipantList{}, err
		}

		if id != previousID {
			row.ID = id
			row.RealName = s.Decrypt(nameCipher)
			row.Accounts, err = participantAccounts(ids, handles)
			if err != nil {
				return ParticipantList{}, err
			}

			result.Rows = append(result.Rows, row)
			previousID = id
		}

		participant := &result.Rows[len(result.Rows)-1]
		if account.Platform != "" {
			participant.linked = append(participant.linked, account.Platform)
		}

		if appealOpen {
			participant.exceptions = append(participant.exceptions, account.Platform)
		}

		if len(ids) == 0 && account.Handle != "" {
			participant.Accounts = append(participant.Accounts, account)
		}
	}

	for i := range result.Rows {
		row := &result.Rows[i]
		due := row.lastLink != nil && !now.Before(brief.RewardAt) && !now.Before(row.visibleUntil(brief))
		row.Step, row.Status = participantProgress(row.WorkStatus, due, row.paid)
		if row.WorkStatus == enum.CreativeLinked && !row.hasTiers {
			row.Step, row.Status = participantProgress(enum.CreativeRewarded, false, row.paid)
		}

		row.Reminders = row.reminderOptions(brief, now)
		row.CanRemind = len(row.Reminders) > 0
	}

	return result, rows.Err()
}

func participantAccounts(ids, handles []byte) ([]ParticipantAccount, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	var accounts, labels map[enum.Platform]string
	if err := json.Unmarshal(ids, &accounts); err != nil {
		return nil, err
	}

	if len(handles) != 0 {
		if err := json.Unmarshal(handles, &labels); err != nil {
			return nil, err
		}
	}

	var result []ParticipantAccount
	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		if accounts[platform] == "" {
			continue
		}

		handle := labels[platform]
		if handle == "" {
			handle = accounts[platform]
		}

		result = append(result, ParticipantAccount{
			Platform: platform,
			Handle:   handle,
		})
	}

	return result, nil
}

func participantProgress(status enum.CreativeWorkStatus, due, paid bool) (string, string) {
	switch status {
	case enum.CreativeDraft:
		return "领取", "已领取"
	case enum.CreativePending:
		return "交作品", "待审核"
	case enum.CreativeRejected:
		return "交作品", "已驳回"
	case enum.CreativeApproved:
		return "发布", "可以发布"
	case enum.CreativeLinksReview:
		return "链接审核", "待审核"
	case enum.CreativeLinksRejected:
		return "链接审核", "待重交"
	case enum.CreativeLinked:
		if due {
			return "兑奖", "待兑奖"
		}

		return "链接审核", "链接已通过"
	case enum.CreativeRewarded:
		if paid {
			return "结算", "已结算"
		}

		return "结算", "待结算"
	default:
		return "—", "—"
	}
}
