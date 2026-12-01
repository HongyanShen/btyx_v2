package business

import (
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
)

func TestCreativeTaskBriefRoundTrip(t *testing.T) {
	s := testService(t)
	now := s.Now().Truncate(time.Microsecond)
	until := now.Add(72 * time.Hour)
	input := creative.TaskInput{
		Title:        "冬日日常",
		Requirements: "使用原声",
		Difficulty:   enum.CreativeMedium,
		Ideas:        "冬日氛围、雪景",
		Restrictions: "禁止刷赞",
		MaterialNote: "原声 BGM",
		MediaType:    enum.FileMP4,
		Platforms:    []enum.Platform{enum.PlatformDouyin},
		CreationFen:  "2000",
		PublishDays:  1,
		StartsAt:     now,
		EndsAt:       now.Add(time.Hour),
		RewardAt:     now.Add(48 * time.Hour),
		RewardUntil:  &until,
		Tiers: []creative.Tier{{
			Likes:      100,
			UpperLikes: 500,
			RewardFen:  "10000",
		}},
	}
	id, err := s.Creative.Create(t.Context(), "operator", input)
	if err != nil {
		t.Fatal(err)
	}

	tasks, err := s.Creative.Tasks(t.Context(), false)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("read task: %v, count %d", err, len(tasks))
	}

	got := tasks[0]
	if got.ClaimLimit != 1 {
		t.Fatal("新任务须有默认总领取上限")
	}

	if got.ID != id || got.Difficulty != input.Difficulty || got.Ideas != input.Ideas || got.Restrictions != input.Restrictions || got.MaterialNote != input.MaterialNote || got.RewardUntil == nil || !got.RewardUntil.Equal(until.Truncate(time.Microsecond)) || got.Tiers[0] != input.Tiers[0] {
		t.Fatalf("任务要求、兑奖时间或奖励档位未回显: %+v", got)
	}
}
