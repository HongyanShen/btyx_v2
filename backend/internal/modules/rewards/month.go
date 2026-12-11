package rewards

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creatormonth"
	"baituber.cn/yanxuan/v2/ent/user"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"sort"
	"time"
)

type Candidate struct {
	ID        string
	Name      string
	Completed int
}
type MonthReview struct {
	Month      string
	Candidates []Candidate
	Nominees   []Candidate
	Rules      incentive.Rules
	Board      incentive.Board
	Published  bool
	Token      string
}

func PreviousMonth(now time.Time) string {
	day := app.BeijingTime(now)
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location()).AddDate(0, -1, 0).Format("2006-01")
}

// Aggregate platforms before filtering by month so a cross-month posting occupies one slot.
const candidateSQL = `WITH publications AS (
 SELECT a.user_id,a.id AS work,COALESCE(s.published_at,s.created_at) AS published
 FROM submissions s JOIN assignments a ON a.id=s.assignment_id
 WHERE a.status='settled' AND NOT a.member_cancelled AND s.settlement_id<>''
 UNION ALL
 SELECT w.user_id,w.id,COALESCE(l.published_at,l.created_at)
 FROM creative_links l JOIN creative_works w ON w.id=l.work_id
 WHERE EXISTS (SELECT 1 FROM creative_earnings e WHERE e.work_id=w.id AND NOT e.likes_reward AND e.batch_id<>'')
 ), works AS (SELECT user_id,work,min(published) AS day
 FROM publications GROUP BY user_id,work)
 SELECT u.id,u.nickname,count(*) FROM works JOIN users u ON u.id=user_id AND NOT u.deleted
 WHERE day >= $1 AND day < $2 GROUP BY u.id,u.nickname ORDER BY count(*) DESC,u.id`

func ReviewMonth(ctx context.Context, db *ent.Client, month string, now time.Time) (MonthReview, error) {
	out := MonthReview{Month: month}
	from, err := time.ParseInLocation("2006-01", month, app.BeijingTime(now).Location())
	if err != nil || month > PreviousMonth(now) {
		return out, app.Invalid("请选择已经结束的月份")
	}

	saved, err := db.CreatorMonth.Query().Where(creatormonth.MonthEQ(month)).Only(ctx)
	if err == nil {
		out.Rules = saved.Rules.WithLegacyPrizes()
		out.Board = saved.Board
		out.Published = true
		return out, nil
	}

	if !ent.IsNotFound(err) {
		return out, err
	}

	out.Rules, err = Policy(ctx, db)
	if err != nil {
		return out, err
	}

	rows, err := db.QueryContext(ctx, candidateSQL, from, from.AddDate(0, 1, 0))
	if err != nil {
		return out, err
	}

	defer rows.Close()
	for rows.Next() {
		var c Candidate
		if err := rows.Scan(&c.ID, &c.Name, &c.Completed); err != nil {
			return out, err
		}

		out.Candidates = append(out.Candidates, c)
	}

	if err := rows.Err(); err != nil {
		return out, err
	}

	if out.Rules.Hot || out.Rules.Quality {
		people, err := db.User.Query().Where(user.BlockedEQ(false)).Order(ent.Asc(user.FieldID)).Select(user.FieldID, user.FieldNickname).All(ctx)
		if err != nil {
			return out, err
		}

		for _, person := range people {
			out.Nominees = append(out.Nominees, Candidate{
				ID:   person.ID,
				Name: person.Nickname,
			})
		}
	}

	raw, err := json.Marshal(out)
	out.Token = fmt.Sprintf("%x", sha256.Sum256(raw))
	return out, err
}

type Places struct{ Hot, Volume, Quality map[string]int }

func ranking(cs []Candidate, places map[string]int, mode string, r incentive.Rules) ([]incentive.Rank, error) {
	type ranked struct {
		pos int
		row incentive.Rank
	}
	var rows []ranked
	seen := make(map[int]bool)
	for _, c := range cs {
		pos := places[c.ID]
		if pos == 0 {
			continue
		}

		if pos < 1 || pos > r.TopN || seen[pos] {
			return nil, app.Invalid("名次须在展示范围内，同榜不可重复")
		}

		seen[pos] = true
		item := incentive.Rank{
			UserID:   c.ID,
			Nickname: c.Name,
			AwardFen: "0",
		}
		switch mode {
		case "hot":
			if pos <= len(r.HotPrizes) {
				item.Prize = r.HotPrizes[pos-1]
			}
		case "volume":
			item.Count = c.Completed
			item.Prize = r.VolumePrize(c.Completed)
		case "quality":
			if pos <= len(r.QualityPrizes) {
				item.Prize = r.QualityPrizes[pos-1]
			}
		}

		item.AwardFen = item.Prize.CashFen()
		rows = append(rows, ranked{pos, item})
	}

	if len(rows) != len(places) {
		return nil, app.Conflict("所选创作者已变化，请刷新重选")
	}

	sort.Slice(rows, func(i, j int) bool { return rows[i].pos < rows[j].pos })
	var out []incentive.Rank
	for i, v := range rows {
		if v.pos != i+1 {
			return nil, app.Invalid("请从第一名开始连续填写名次")
		}

		out = append(out, v.row)
	}

	return out, nil
}

func Publish(ctx context.Context, runtime *app.Runtime, actor, month, token string, places Places) error {
	_, err := app.Transaction(ctx, runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.ExecContext(ctx, "LOCK TABLE creator_months IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return false, err
		}

		review, err := ReviewMonth(ctx, tx.Client(), month, runtime.Now())
		if err != nil {
			return false, err
		}

		if review.Published {
			return true, nil
		}

		if review.Token != token {
			return false, app.Conflict("候选人或奖励规则已变化，请刷新核对")
		}

		r := review.Rules
		var board incentive.Board
		if r.Hot {
			board.Hot, err = ranking(review.Nominees, places.Hot, "hot", r)
			if err != nil {
				return false, err
			}
		}

		if r.Volume {
			if len(places.Volume) == 0 {
				places.Volume = make(map[string]int)
				for i, c := range review.Candidates[:min(r.TopN, len(review.Candidates))] {
					places.Volume[c.ID] = i + 1
				}
			}

			board.Volume, err = ranking(review.Candidates, places.Volume, "volume", r)
			if err != nil {
				return false, err
			}
		}

		if r.Quality {
			board.Quality, err = ranking(review.Nominees, places.Quality, "quality", r)
			if err != nil {
				return false, err
			}
		}

		if len(board.Hot)+len(board.Quality)+len(board.Volume) == 0 {
			return false, app.Invalid("请先填写启用榜单的名次")
		}

		saved, err := tx.CreatorMonth.Create().SetMonth(month).SetRules(r).SetBoard(board).SetOperatorID(actor).Save(ctx)
		if err != nil {
			return false, err
		}

		pay := func(key, mode, uid, name string, prize incentive.Prize) error {
			if prize.Kind == enum.PrizePhysical {
				return tx.CreatorFulfillment.Create().
					SetMonth(month).
					SetMode(key).
					SetUserID(uid).
					SetNickname(name).
					SetPrize(prize).
					Exec(ctx)
			}

			fen := prize.CashFen()
			return accrue(ctx, tx, uid, "month:"+month+":"+key+":"+uid, saved.ID, month+" "+mode, enum.LedgerCreatorReward, decimal.RequireFromString(fen), runtime.Now())
		}
		for _, v := range board.Hot {
			if err := pay("hot", r.HotName, v.UserID, v.Nickname, v.Prize); err != nil {
				return false, err
			}
		}

		for _, v := range board.Quality {
			if err := pay("quality", r.QualityName, v.UserID, v.Nickname, v.Prize); err != nil {
				return false, err
			}
		}

		if r.Volume {
			for _, c := range review.Candidates {
				if err := pay("volume", r.VolumeName, c.ID, c.Name, r.VolumePrize(c.Completed)); err != nil {
					return false, err
				}
			}
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditCreatorPublish, saved.ID, month+" 创作者月榜发布")
	})
	return err
}

type Display struct {
	BoardRules *incentive.Rules `json:"board_rules,omitempty"`
	Rules      incentive.Rules  `json:"rules"`
	Month      string           `json:"month"`
	Board      incentive.Board  `json:"board"`
	Published  bool             `json:"published"`
}

func Incentives(ctx context.Context, db *ent.Client, now time.Time) (Display, error) {
	rules, err := Policy(ctx, db)
	out := Display{
		Rules: rules,
		Month: PreviousMonth(now),
	}
	if err != nil {
		return out, err
	}

	saved, err := db.CreatorMonth.Query().Where(creatormonth.MonthEQ(out.Month)).Only(ctx)
	if ent.IsNotFound(err) {
		return out, nil
	}

	if err != nil {
		return out, err
	}

	snapshot := saved.Rules.WithLegacyPrizes()
	out.BoardRules = &snapshot
	out.Board = saved.Board
	out.Published = true
	return out, nil
}
