package creative

import (
	"context"
	"encoding/json"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

type ParticipantList struct {
	CanRemind bool
	Title     string
	Limit     int
	Rows      []Participant
}

type Participant struct {
	ID            string
	AwaitingLinks bool
	RealName      string
	Name          string
	Accounts      []ParticipantAccount
	ClaimedAt     time.Time
	Step          string
	Status        string
	WorkStatus    enum.CreativeWorkStatus
}

type ParticipantAccount struct {
	Platform enum.Platform
	Handle   string
}

// A verified author on a submitted link identifies the account actually used.
// Multiple approved accounts on the member profile alone cannot identify it.
const participantQuery = `
SELECT w.id, COALESCE(u.nickname,''), COALESCE(v.name_cipher,''), w.publishing_accounts, w.publishing_handles, w.created_at, w.status,
       COALESCE(l.platform,''), COALESCE(NULLIF(a.handle,''),l.author_account_id,''),
       max(l.created_at) OVER (PARTITION BY w.id),
       COALESCE((SELECT bool_and(e.amount_fen=0 OR e.batch_id<>'') FROM creative_earnings e WHERE e.work_id=w.id),false)
FROM creative_works w
LEFT JOIN users u ON u.id=w.user_id AND NOT u.deleted
LEFT JOIN user_verifications v ON v.user_id=u.id AND v.verified_at IS NOT NULL
LEFT JOIN creative_links l ON l.work_id=w.id
LEFT JOIN distribution_accounts a ON a.user_id=w.user_id AND a.platform=l.platform
    AND a.account_id=l.author_account_id AND NOT a.deleted
WHERE w.task_id=$1 AND w.status<>$2
ORDER BY w.created_at DESC,w.id,l.platform`

func (s *Service) Participants(ctx context.Context, taskID string) (ParticipantList, error) {
	task, err := s.Client.CreativeTask.Get(ctx, taskID)
	if err != nil {
		return ParticipantList{}, app.WrapMissing(err)
	}

	result := ParticipantList{
		Title: task.Title,
		Limit: task.ClaimLimit,
	}
	rows, err := s.DB.QueryContext(ctx, participantQuery, taskID, enum.CreativeCancelled)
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
		var lastLink *time.Time
		var paid bool
		var nameCipher string
		var ids, handles []byte
		err := rows.Scan(&id, &row.Name, &nameCipher, &ids, &handles, &row.ClaimedAt, &row.WorkStatus, &account.Platform, &account.Handle, &lastLink, &paid)
		if err != nil {
			return ParticipantList{}, err
		}

		if id != previousID {
			row.ID = id
			row.AwaitingLinks = row.WorkStatus == enum.CreativeApproved && now.Before(task.EndsAt)
			row.RealName = s.Decrypt(nameCipher)
			row.Accounts, err = participantAccounts(ids, handles)
			if err != nil {
				return ParticipantList{}, err
			}

			due := lastLink != nil && !now.Before(task.RewardAt) && !now.Before(app.BeijingTime(*lastLink).AddDate(0, 0, task.PublishDays))
			row.Step, row.Status = participantProgress(row.WorkStatus, due, paid)
			result.Rows = append(result.Rows, row)
			previousID = id
		}

		if len(ids) == 0 && account.Handle != "" {
			participant := &result.Rows[len(result.Rows)-1]
			participant.Accounts = append(participant.Accounts, account)
		}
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
	case enum.CreativeLinked:
		if due {
			return "兑奖", "待兑奖"
		}

		return "交链接", "已交链接"
	case enum.CreativeRewarded:
		if paid {
			return "结算", "已结算"
		}

		return "结算", "待结算"
	default:
		return "—", "—"
	}
}
