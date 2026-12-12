package wallet

import (
	"context"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"github.com/shopspring/decimal"
)

// Each row represents one unpaid settlement item. The wallet sums these same rows.
const pendingItemsQuery = `
SELECT id, title, detail, eligible_date, amount, kind FROM (
 SELECT s.id, COALESCE(NULLIF(v.title,''),'分发任务') AS title,
   concat_ws(' · ', '分发任务', CASE s.platform WHEN 'dy' THEN '抖音' WHEN 'xhs' THEN '小红书' END,
     NULLIF(a.publishing_handles ->> s.platform,'')) AS detail,
   COALESCE(to_char(s.settlement_eligible_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'),s.eligible_date,'') AS eligible_date,
   a.price_fen AS amount, '' AS kind, s.created_at
 FROM submissions s JOIN assignments a ON a.id=s.assignment_id LEFT JOIN task_versions v ON v.id=a.version_id
 WHERE a.user_id=$1 AND s.status IN ($2,$3) AND s.settlement_id='' AND s.settlement_rejection=''
   AND s.visibility NOT IN ($4,$5)
 UNION ALL
 SELECT e.id,COALESCE(NULLIF(t.title,''),'创作任务'),CASE WHEN e.likes_reward THEN '创作任务 · 点赞奖励' ELSE '创作任务 · 创作费' END,
   to_char(e.eligible_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'),e.amount_fen,'',e.created_at
 FROM creative_earnings e LEFT JOIN creative_works w ON w.id=e.work_id LEFT JOIN creative_tasks t ON t.id=w.task_id
 WHERE e.user_id=$1 AND e.batch_id='' AND e.settlement_rejection='' AND NOT EXISTS (
   SELECT 1 FROM creative_links l WHERE l.work_id=e.work_id AND l.visibility IN ($4,$5))
 UNION ALL
 SELECT r.id,r.reason,CASE r.kind WHEN 'manual_credit' THEN '人工补发' WHEN 'creator_reward' THEN '创作者激励' ELSE '邀请奖励' END,
   to_char(r.eligible_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'),r.amount_fen,r.kind,r.created_at
 FROM reward_earnings r WHERE r.user_id=$1 AND r.batch_id='' AND r.settlement_rejection=''
) items ORDER BY eligible_date,created_at,id`

func pendingBalance(ctx context.Context, tx *ent.Tx, userID string) ([]PendingItem, string, string, error) {
	rows, err := tx.Client().QueryContext(ctx, pendingItemsQuery, userID, enum.SubmissionApproved, enum.SubmissionWaived, enum.VisibilityUnknown, enum.VisibilityUnavailable)
	if err != nil {
		return nil, "", "", err
	}

	defer rows.Close()
	items := []PendingItem{}
	total := decimal.Zero
	creator := decimal.Zero
	for rows.Next() {
		var item PendingItem
		var amount decimal.Decimal
		var kind string
		if err := rows.Scan(&item.ID, &item.Title, &item.Detail, &item.EligibleDate, &amount, &kind); err != nil {
			return nil, "", "", err
		}

		item.AmountFen = amount.String()
		items = append(items, item)
		total = total.Add(amount)
		if kind == string(enum.LedgerCreatorReward) {
			creator = creator.Add(amount)
		}
	}

	return items, total.String(), creator.String(), rows.Err()
}
