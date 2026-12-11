package creative

import (
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

func TestReminderSettlementBoundary(t *testing.T) {
	now := time.Now()
	brief := &ent.CreativeTask{EndsAt: now.Add(-time.Hour)}
	cases := []struct {
		name   string
		status enum.CreativeWorkStatus
		tiers  bool
		paid   bool
		open   bool
	}{
		{"创作费未入账", enum.CreativeLinked, false, false, true},
		{"仅创作费且已入账", enum.CreativeLinked, false, true, false},
		{"创作费已入账但点赞待核定", enum.CreativeLinked, true, true, true},
		{"奖励已核定但仍有待入账款项", enum.CreativeRewarded, true, false, true},
		{"所有应付款项均已入账", enum.CreativeRewarded, true, true, false},
		{"已放弃领取", enum.CreativeCancelled, true, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := Participant{
				WorkStatus: tc.status,
				reminderState: reminderState{
					paid:     tc.paid,
					hasTiers: tc.tiers,
				},
			}
			options := row.reminderOptions(brief, now)
			if (len(options) != 0) != tc.open {
				t.Fatalf("催办选项与结算状态不一致：%v", options)
			}

			if tc.open && (len(options) != 1 || options[0].Kind != enum.RemindCustom) {
				t.Fatalf("等待后台处理时应提供自定义提醒：%v", options)
			}
		})
	}
}
