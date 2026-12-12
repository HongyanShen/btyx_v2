package business

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/taskversion"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
)

type testGroupThumbnailSigner struct{}

func TestTaskPreviewsRequireApprovedEnrollment(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	member, err := s.DemoLogin(ctx, NewID())
	if err != nil {
		t.Fatal(err)
	}

	item := TaskInput{
		Title:     "未公开的艺人活动",
		Deadline:  s.Now().Add(48 * time.Hour).Format("2006-01-02"),
		Project:   "内部项目",
		Body:      "内部发布文案\nTAG：#保密活动",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	}
	group := NewID()
	published, err := s.CreateDistribution(ctx, "operator", []TaskInput{item}, "", group, nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.Creative.Create(ctx, "operator", creative.TaskInput{
		Title:        item.Title,
		Project:      item.Project,
		Requirements: item.Body,
		CopyText:     "春日出发一起再见",
		Platforms:    item.Platforms,
		MediaType:    enum.FilePNG,
		CreationFen:  "1500",
		StartsAt:     s.Now().Add(-time.Hour),
		EndsAt:       s.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	check := func(state string, redacted bool) {
		t.Helper()
		queries := []task.GroupQuery{
			{
				Paged:       true,
				IncludeHome: true,
			},
			{ID: published.TaskID},
		}
		for _, query := range queries {
			offer, err := s.TodayGroupPage(ctx, member.UserID, query)
			if err != nil || len(offer.Groups) != 1 {
				t.Fatalf("%s 分发预览: %v, %v", state, offer.Groups, err)
			}

			if query.IncludeHome {
				if len(offer.HomeGroups) != 1 {
					t.Fatalf("%s 首页缺少分发组", state)
				}

				home := offer.HomeGroups[0]
				if home.ID != published.TaskID || home.Redacted != redacted || home.ListedAt.IsZero() || home.Title != offer.Groups[0].Title {
					t.Fatalf("%s 首页分发标题、审核状态或上架时间错误", state)
				}
			}

			card := offer.Groups[0]
			if card.Redacted != redacted || card.PriceFen != "750" || (card.Title == item.Title) == redacted {
				t.Fatalf("%s 分发标题或价格错误: %+v", state, card)
			}

			if len(card.Platforms) != 1 || card.Platforms[0] != enum.PlatformDouyin || card.Remaining != 1 || card.Deadline != item.Deadline {
				t.Fatalf("%s 分发预览缺少公开参与条件: %+v", state, card)
			}

			if !redacted && (card.Excerpt != "内部发布文案" || (query.ID != "" && card.Body != item.Body)) {
				t.Fatalf("%s 报名通过后文案未解锁: %+v", state, card)
			}

			if redacted && (card.Title != "未***动" || card.Excerpt != "" || card.Project != "" || card.Body != "" || len(card.Thumbnails) != 0) {
				t.Fatalf("%s 分发信息泄露: %+v", state, card)
			}
		}

		catalog, err := s.Creative.Catalog(ctx, member.UserID)
		if err != nil || len(catalog.Tasks) != 1 {
			t.Fatalf("%s 创作预览: %v, %v", state, catalog.Tasks, err)
		}

		card := catalog.Tasks[0]
		if card.Redacted != redacted || card.ListedAt.IsZero() || card.CreationFen != "1500" || (card.Title == item.Title) == redacted {
			t.Fatalf("%s 创作标题或费用错误: %+v", state, card)
		}

		if len(card.Platforms) != 1 || card.Platforms[0] != enum.PlatformDouyin || card.MediaType != enum.FilePNG || card.StartsAt.IsZero() || card.EndsAt.IsZero() {
			t.Fatalf("%s 创作预览缺少类型、平台或活动时间: %+v", state, card)
		}

		if !redacted && card.CopyText != "春日出发一起再见" {
			t.Fatalf("%s 创作文案未解锁: %+v", state, card)
		}

		if redacted && (card.Title != "未***动" || card.CopyText != "" || card.Requirements != "" || card.Project != "" || len(card.Files) != 0 || card.MaterialURL != "") {
			t.Fatalf("%s 创作信息泄露: %+v", state, card)
		}
	}
	check("未实名未报名", true)
	if err := s.Client.UserVerification.Create().SetUserID(member.UserID).SetVerifiedAt(s.Now()).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	check("已实名未报名", true)
	enrollment, err := s.Client.UserEnrollment.Create().SetUserID(member.UserID).SetStatus(enum.EnrollmentPending).Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	check("报名待审", true)
	if err := enrollment.Update().SetStatus(enum.EnrollmentRejected).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	check("报名驳回", true)
	if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}

	check("报名通过", false)
}

func (testGroupThumbnailSigner) VideoPreview(ctx context.Context, ref objectstore.Reference, uploadedAt time.Time, lifetime time.Duration) (objectstore.VideoPreview, error) {
	return objectstore.VideoPreview{
		State: enum.PreviewReady,
		URL:   "play/" + ref.Key,
	}, nil
}

func (testGroupThumbnailSigner) SignThumbnail(ref objectstore.Reference, media enum.FileMediaType, lifetime time.Duration) (string, error) {
	return "thumbnail/" + ref.Key, nil
}

func TestDistributionListsIndividualTasksAndReturnsCancelledVideo(t *testing.T) {
	service := testService(t)
	ctx := t.Context()
	members := make([]string, 3)
	for i := range members {
		member, err := service.DemoLogin(ctx, NewID())
		if err != nil {
			t.Fatal(err)
		}

		if err := service.PrepareTestUser(ctx, member.UserID); err != nil {
			t.Fatal(err)
		}

		members[i] = member.UserID
	}

	first := TaskInput{
		Title:     "同一场直播",
		Body:      "第一个视频的文案",
		Project:   "测试项目",
		Platforms: []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu},
		PriceFen:  "750",
	}
	service.TaskService.Thumbnails = testGroupThumbnailSigner{}
	service.TaskService.VideoPreviews = testGroupThumbnailSigner{}
	file, err := service.Client.FileObject.Create().SetName("preview.mp4").SetMediaType(enum.FileMP4).SetSize(100).SetOwnerID("operator").SetStorage(enum.FileStorageTOS).SetObjectKey("clip").Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	second := first
	second.Files = []string{file.ID}
	second.Body = "第二个视频的文案"
	v, err := service.CreateDistribution(ctx, "operator", []TaskInput{first, second}, members[0], NewID(), nil)
	if err != nil {
		t.Fatal(err)
	}

	availability, err := service.UserTodayAvailability(ctx, members[1])
	if err != nil || len(availability.Groups) != 2 || availability.Groups[0].Remaining != 1 || availability.Groups[0].Excerpt != second.Body {
		t.Fatalf("expected one remaining video after assignment: %+v, %v", availability, err)
	}

	cards := availability.Groups[0].Thumbnails
	if len(cards) != 1 || cards[0].URL != "thumbnail/clip" {
		t.Fatalf("missing thumbnail: %+v", cards)
	}

	query := task.GroupQuery{
		ID:            availability.Groups[0].ID,
		PreviewFileID: file.ID,
	}
	info, err := service.TodayGroupPage(ctx, members[1], task.GroupQuery{ID: query.ID})
	if err != nil || len(info.Groups) != 1 || info.Groups[0].Body != second.Body || info.Groups[0].PriceFen != "750" || availability.Groups[0].Body != "" {
		t.Fatalf("group detail must show the available material's copy and allocation price: %v", err)
	}

	detail, err := service.TodayGroupPage(ctx, members[1], query)
	if err != nil || cards[0].FileID != file.ID || cards[0].PlaybackURL != "" || detail.Groups[0].Thumbnails[0].PlaybackURL != "play/clip" {
		t.Fatalf("expected playback only on demand: %v, %v", detail.Groups, err)
	}

	guestDetail, err := service.TodayGroupPage(ctx, "", query)
	if err != nil || len(guestDetail.Groups[0].Thumbnails) != 0 || guestDetail.Groups[0].MediaType != enum.FileMP4 {
		t.Fatalf("guest video preview: %v, %v", guestDetail.Groups, err)
	}

	query.PreviewFileID = NewID()
	unrelated, err := service.TodayGroupPage(ctx, members[1], query)
	if err != nil || unrelated.Groups[0].Thumbnails[0].PlaybackURL != "" {
		t.Fatalf("unrelated video preview: %v, %v", unrelated.Groups, err)
	}

	guest, err := service.TodayAvailability(ctx)
	if err != nil || guest.Groups[0].Excerpt != "" || len(guest.Groups[0].Thumbnails) != 0 {
		t.Fatalf("unexpected guest preview: %+v, %v", guest.Groups, err)
	}

	homeCount := func(uid string, count int) {
		t.Helper()
		page, err := service.TodayGroupPage(ctx, uid, task.GroupQuery{IncludeHome: true})
		if err != nil || len(page.HomeGroups) != count {
			t.Fatalf("homepage distribution groups=%d want=%d err=%v", len(page.HomeGroups), count, err)
		}
	}
	homeCount(members[0], 0)
	homeCount(members[1], 1)

	group := task.ClaimInput{TaskID: availability.Groups[0].ID}
	claimed, err := service.ClaimTodayAccounts(ctx, members[1], NewID(), group)
	if err != nil || claimed.TaskID == v.TaskID || claimed.Body != second.Body {
		t.Fatalf("expected second video: %+v, %v", claimed, err)
	}

	soldOut, err := service.UserTodayAvailability(ctx, members[2])
	if err != nil || len(soldOut.Groups) != 2 || soldOut.Groups[0].Remaining != 0 {
		t.Fatalf("sold-out group missing: %+v, %v", soldOut, err)
	}

	homeCount(members[2], 0)
	homeCount(members[1], 0)
	if err := service.CancelAssignment(ctx, members[1], claimed.ID); err != nil {
		t.Fatal(err)
	}

	homeCount(members[1], 0)

	returned, err := service.ClaimTodayAccounts(ctx, members[2], NewID(), group)
	if err != nil || returned.TaskID != claimed.TaskID || returned.Body != second.Body {
		t.Fatalf("cancelled video not returned to its own group: %+v, %v", returned, err)
	}
}

func TestExactClaimAfterMidnightKeepsOtherBatchItemsAvailable(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	member, err := s.DemoLogin(ctx, NewID())
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}

	first := TaskInput{
		Title:     "同批素材",
		Body:      "第一条",
		Platforms: []enum.Platform{enum.PlatformDouyin},
		PriceFen:  "750",
	}
	second := first
	second.Body = "第二条"
	published, err := s.CreateDistribution(ctx, "operator", []TaskInput{first, second}, "", NewID(), nil)
	if err != nil {
		t.Fatal(err)
	}

	page, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{IncludeHome: true})
	if err != nil || len(page.HomeGroups) != 2 {
		t.Fatalf("领取前应可选择两条: %v, %v", page.HomeGroups, err)
	}

	batchPage, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{
		IncludeHome: true,
		BatchCards:  true,
	})
	if err != nil || len(batchPage.HomeGroups) != 1 || batchPage.HomeGroups[0].Remaining != 2 || batchPage.HomeGroups[0].BatchID == "" {
		t.Fatalf("推荐应合并同批两条: %+v, %v", batchPage.HomeGroups, err)
	}

	batchRows, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{BatchID: batchPage.HomeGroups[0].BatchID})
	if err != nil || len(batchRows.Groups) != 2 {
		t.Fatalf("批次明细: %+v %v", batchRows.Groups, err)
	}

	selected := page.HomeGroups[0].ID
	if selected == published.TaskID {
		selected = page.HomeGroups[1].ID
	}

	key := NewID()
	request := task.ClaimInput{TaskID: selected}
	work, err := s.ClaimTodayAccounts(ctx, member.UserID, key, request)
	if err != nil || work.TaskID != selected || work.Body != second.Body {
		t.Fatalf("点第二条必须领到第二条: %+v, %v", work, err)
	}

	replay, err := s.ClaimTodayAccounts(ctx, member.UserID, key, request)
	if err != nil || replay.ID != work.ID {
		t.Fatalf("重复领取应返回原记录: %v", err)
	}

	nextDay := s.Now().AddDate(0, 0, 1)
	s.Now = func() time.Time { return nextDay }
	if _, err := s.ClaimTodayAccounts(ctx, member.UserID, NewID(), request); err == nil {
		t.Fatal("已占用的素材不能自动换成同批另一条")
	}

	page, err = s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{IncludeHome: true})
	if err != nil || page.Used != 0 || len(page.HomeGroups) != 1 || page.HomeGroups[0].ID != published.TaskID {
		t.Fatalf("跨日未完成的第二条不应隐藏第一条: %v, %v", page.HomeGroups, err)
	}
}

func TestDistributionGroupPages(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	template := TaskInput{
		Title:     "分页验收",
		Project:   "列表",
		Body:      "发布文案",
		Platforms: []enum.Platform{enum.PlatformDouyin},
		PriceFen:  "750",
	}
	var firstTaskID string
	for range 12 {
		created, err := s.CreateDistribution(ctx, "operator", []TaskInput{template, template}, "", NewID(), nil)
		if err != nil {
			t.Fatal(err)
		}

		if firstTaskID == "" {
			firstTaskID = created.TaskID
		}
	}

	member, err := s.DemoLogin(ctx, NewID())
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}

	first, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{Paged: true})
	if err != nil || len(first.Groups) != 10 || first.NextGroupCursor == "" {
		t.Fatalf("first page groups=%d, err=%v", len(first.Groups), err)
	}

	if _, err := s.CreateDistribution(ctx, "operator", []TaskInput{template}, "", NewID(), nil); err != nil {
		t.Fatal(err)
	}

	second, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{
		Paged: true,
		After: first.NextGroupCursor,
	})
	if err != nil || len(second.Groups) != 10 || second.NextGroupCursor == "" {
		t.Fatalf("second page groups=%d, err=%v", len(second.Groups), err)
	}

	third, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{After: second.NextGroupCursor})
	if err != nil || len(third.Groups) != 4 || third.NextGroupCursor != "" {
		t.Fatalf("last page: %+v, %v", third.Groups, err)
	}

	seen := make(map[string]bool)
	for _, group := range slices.Concat(first.Groups, second.Groups, third.Groups) {
		if seen[group.ID] || group.Remaining != 1 {
			t.Fatalf("unexpected duplicate or incorrect remaining count: %+v", group)
		}

		seen[group.ID] = true
	}

	home, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{IncludeHome: true})
	if err != nil || len(home.HomeGroups) != 10 || home.HomeCursor == "" {
		t.Fatalf("unexpected first homepage: %v", err)
	}

	more, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{
		IncludeHome: true,
		HomeAfter:   home.HomeCursor,
	})
	if err != nil || len(more.HomeGroups) != 10 || more.HomeCursor == "" {
		t.Fatalf("unexpected second homepage: %v", err)
	}

	last, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{
		IncludeHome: true,
		HomeAfter:   more.HomeCursor,
	})
	if err != nil || len(last.HomeGroups) != 5 || last.HomeCursor != "" {
		t.Fatalf("last homepage: %+v, %v", last.HomeGroups, err)
	}

	seen = make(map[string]bool)
	var previous time.Time
	for _, group := range slices.Concat(home.HomeGroups, more.HomeGroups, last.HomeGroups) {
		if seen[group.ID] || group.ListedAt.IsZero() || !previous.IsZero() && group.ListedAt.After(previous) {
			t.Fatal("homepage groups duplicated or out of listing order")
		}

		seen[group.ID] = true
		previous = group.ListedAt
	}

	detail, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{ID: second.Groups[0].ID})
	if err != nil || len(detail.Groups) != 1 || detail.Groups[0].ID != second.Groups[0].ID {
		t.Fatalf("second-page detail: %+v, %v", detail.Groups, err)
	}

	original, err := s.Client.Task.Get(ctx, firstTaskID)
	if err != nil {
		t.Fatal(err)
	}

	for _, online := range []bool{false, true} {
		if err := s.SetOnline(ctx, "operator", original.ID, online); err != nil {
			t.Fatal(err)
		}
	}

	relisted, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{IncludeHome: true})
	if err != nil || len(relisted.HomeGroups) == 0 || relisted.HomeGroups[0].ID != original.ID {
		t.Fatal("重新上架的组应排在推荐首位", err)
	}

	if err := s.SetOnline(ctx, "operator", original.ID, true); err != nil {
		t.Fatal(err)
	}

	replayed, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{IncludeHome: true})
	if err != nil || !replayed.HomeGroups[0].ListedAt.Equal(relisted.HomeGroups[0].ListedAt) {
		t.Fatal("重复上架操作改变了推荐顺序的时间依据", err)
	}
}

func TestDistributionAssignsVideosAndCaptionsInRecipientOrder(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	memberIDs := make([]string, 4)
	for i := range memberIDs {
		member, err := s.DemoLogin(ctx, NewID())
		if err != nil {
			t.Fatal(err)
		}

		if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
			t.Fatal(err)
		}

		memberIDs[i] = member.UserID
	}

	if err := s.Client.DistributionAccount.Create().
		SetUserID(memberIDs[0]).
		SetPlatform(enum.PlatformDouyin).
		SetAccountID(NewID()).
		SetReviewStatus(enum.EnrollmentApproved).
		Exec(ctx); err != nil {
		t.Fatal(err)
	}

	captions := []string{"剪辑一", "剪辑二", "剪辑三", "剪辑四"}
	var items []TaskInput
	for _, caption := range captions {
		items = append(items, TaskInput{
			Title:     "多位分发员",
			Project:   "列表",
			Body:      caption,
			Platforms: []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu},
			PriceFen:  "750",
		})
	}

	available, err := s.RecipientAvailability(ctx, memberIDs)
	if err != nil {
		t.Fatal(err)
	}

	var recipients []task.DistributionRecipient
	for i, uid := range memberIDs {
		choices := make(map[enum.Platform]string)
		for _, option := range available[uid].Options {
			choices[option.Platform] = option.ID
		}

		recipients = append(recipients, task.DistributionRecipient{
			MaterialNumber: i + 1,
			UserID:         uid,
			Accounts:       choices,
		})
	}

	// Select the second material for the first recipient and the first for the second.
	recipients[0].MaterialNumber = 2
	recipients[1].MaterialNumber = 1
	first, err := s.CreateDistributionForMembers(ctx, "operator", items, recipients[:2], NewID())
	if err != nil {
		t.Fatal(err)
	}

	// The first recipient qualifies but the second has used today's quota.
	if err := s.AssignDistributionMembers(ctx, "operator", first.TaskID, []task.DistributionRecipient{recipients[2], recipients[0]}, NewID()); err == nil {
		t.Fatal("expected the entire batch to fail")
	}

	count, err := s.Client.Assignment.Query().Where(assignment.UserIDEQ(memberIDs[2])).Count(ctx)
	if err != nil || count != 0 {
		t.Fatalf("failed batch left a partial allocation: %d, %v", count, err)
	}

	availability, err := s.RecipientAvailability(ctx, memberIDs)
	if err != nil || availability[memberIDs[0]].XHSReason == "" || availability[memberIDs[0]].DYReason != "" || availability[memberIDs[2]].XHSReason != "" {
		t.Fatalf("unexpected platform quota eligibility: %+v, %v", availability, err)
	}

	for _, i := range []int{3, 2} {
		version, err := s.Client.TaskVersion.Query().Where(taskversion.BodyEQ(captions[i])).Only(ctx)
		if err != nil {
			t.Fatal(err)
		}

		key := NewID()
		for range 2 {
			if err := s.AssignDistributionMembers(ctx, "operator", version.TaskID, recipients[i:i+1], key); err != nil {
				t.Fatal(err)
			}
		}
	}

	for i, uid := range memberIDs {
		order, err := s.Client.Assignment.Query().Where(assignment.UserIDEQ(uid)).Only(ctx)
		if err != nil {
			t.Fatal(err)
		}

		version, err := s.Client.TaskVersion.Get(ctx, order.VersionID)
		if err != nil || version.Body != captions[recipients[i].MaterialNumber-1] || len(order.PublishingAccounts) != 2 {
			t.Fatalf("recipient %d: %v, %v", i, version, err)
		}
	}
}

func TestOfflineBatchKeepsClaimAndMasksUnverifiedPreview(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	member, err := s.DemoLogin(ctx, NewID())
	if err != nil {
		t.Fatal(err)
	}

	brief := TaskInput{
		Title:     "艺人未公开行程",
		Project:   "保密项目",
		Body:      "未发布文案",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	}
	group := NewID()
	first, err := s.CreateDistribution(ctx, "operator", []TaskInput{brief, brief}, "", group, nil)
	if err != nil {
		t.Fatal(err)
	}

	preview, err := s.TodayGroupPage(ctx, member.UserID, task.GroupQuery{ID: first.TaskID})
	if err != nil || len(preview.Groups) != 1 {
		t.Fatalf("未实名列表：%+v, %v", preview, err)
	}

	card := preview.Groups[0]
	if !card.Redacted || card.Title != "艺***程" || card.Excerpt != "" || card.Project != "" || card.Body != "" || card.PriceFen != "750" {
		t.Fatalf("未实名预览须保留费用并隐藏任务资料：%+v", card)
	}

	if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}

	work, err := s.Claim(ctx, member.UserID, first.TaskID, NewID())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.OfflineUnclaimed(ctx, "operator", first.TaskID, false); err == nil {
		t.Fatal("已领取内容不能单独下架")
	}

	for _, want := range []int{1, 0} {
		count, err := s.OfflineUnclaimed(ctx, "operator", group, true)
		if err != nil || count != want {
			t.Fatalf("批量下架应跳过已领取和已下架内容：%d, %v", count, err)
		}
	}

	assignedAt := s.Now()
	s.Now = func() time.Time {
		return assignedAt.Add(29 * time.Minute)
	}
	if err := s.CreateReminders(ctx); err != nil {
		t.Fatal(err)
	}

	checkReminders := func(want int) {
		t.Helper()
		notices, err := s.Notifications(ctx, member.UserID)
		if err != nil {
			t.Fatal(err)
		}

		count := 0
		for _, notice := range notices {
			if notice.Title == "发布链接提交提醒" && notice.ReferenceID == work.ID && strings.Contains(notice.Body, "抖音") {
				count++
			}
		}

		if count != want {
			t.Fatalf("预期 %d 条带平台的提醒，实际 %d 条", want, count)
		}
	}
	checkReminders(0)
	s.Now = func() time.Time {
		return assignedAt.Add(30 * time.Minute)
	}
	for range 2 {
		if err := s.CreateReminders(ctx); err != nil {
			t.Fatal(err)
		}

		checkReminders(1)
	}

	current, err := s.Assignment(ctx, member.UserID, work.ID)
	if err != nil || current.Status != enum.AssignmentInProgress {
		t.Fatalf("批量下架后仍可履约：%+v, %v", current, err)
	}
}

func TestMemberAssignsTwoAccountsToOneDistributionGroup(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	member, err := s.DemoLogin(ctx, "group-two-accounts")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}

	if err := s.Client.DistributionAccount.Create().
		SetUserID(member.UserID).
		SetPlatform(enum.PlatformDouyin).
		SetAccountID(NewID()).
		SetReviewStatus(enum.EnrollmentApproved).
		Exec(ctx); err != nil {
		t.Fatal(err)
	}

	input := TaskInput{
		Title:     "同组分发",
		Project:   "账号选择",
		Body:      "依序分发",
		Platforms: []enum.Platform{enum.PlatformDouyin},
		PriceFen:  "750",
	}
	group, err := s.CreateDistributionForMembers(ctx, "operator", []TaskInput{input, input}, nil, NewID())
	if err != nil {
		t.Fatal(err)
	}

	states, err := s.RecipientAvailability(ctx, []string{member.UserID})
	if err != nil {
		t.Fatal(err)
	}

	var recipients []task.DistributionRecipient
	for _, option := range states[member.UserID].Options {
		if option.Platform == enum.PlatformDouyin {
			recipients = append(recipients, task.DistributionRecipient{
				UserID:   member.UserID,
				Accounts: map[enum.Platform]string{option.Platform: option.ID},
			})
		}
	}

	items, err := s.UserTodayAvailability(ctx, member.UserID)
	if err != nil || len(items.Groups) != 2 {
		t.Fatalf("expected two individual tasks in batch %s: %v", group.TaskID, err)
	}

	for i, item := range items.Groups {
		key := NewID()
		for range 2 {
			if err := s.AssignDistributionMembers(ctx, "operator", item.ID, recipients[i:i+1], key); err != nil {
				t.Fatal(err)
			}
		}
	}

	rows, err := s.Client.Assignment.Query().Where(assignment.UserIDEQ(member.UserID)).All(ctx)
	if err != nil || len(rows) != 2 || rows[0].TaskID == rows[1].TaskID || rows[0].PublishingAccounts[enum.PlatformDouyin] == rows[1].PublishingAccounts[enum.PlatformDouyin] {
		t.Fatalf("分配结果 %v %v", rows, err)
	}
}

func TestBatchClaimUsesUploadOrderAndNeverAnotherBatch(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	member, err := s.DemoLogin(ctx, NewID())
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}

	first := TaskInput{
		Title:     "同批素材",
		Body:      "第一条",
		Platforms: []enum.Platform{enum.PlatformDouyin},
		PriceFen:  "750",
	}
	second := first
	second.Body = "第二条"
	published, err := s.CreateDistribution(ctx, "operator", []TaskInput{first, second}, "", NewID(), nil)
	if err != nil {
		t.Fatal(err)
	}

	other := first
	other.Title = "另一批素材"
	if _, err := s.CreateDistribution(ctx, "operator", []TaskInput{other}, "", NewID(), nil); err != nil {
		t.Fatal(err)
	}

	root, err := s.Client.Task.Get(ctx, published.TaskID)
	if err != nil {
		t.Fatal(err)
	}

	key := NewID()
	req := task.ClaimInput{BatchID: root.DistributionGroup}
	taken, err := s.ClaimTodayAccounts(ctx, member.UserID, key, req)
	if err != nil || taken.TaskID != root.ID || taken.Body != first.Body {
		t.Fatalf("批内首条: %+v %v", taken, err)
	}

	replay, err := s.ClaimTodayAccounts(ctx, member.UserID, key, req)
	if err != nil || replay.ID != taken.ID {
		t.Fatalf("批次重试: %+v %v", replay, err)
	}

	now := s.Now()
	s.Now = func() time.Time { return now.AddDate(0, 0, 1) }
	next, err := s.ClaimTodayAccounts(ctx, member.UserID, NewID(), req)
	if err != nil || next.Body != second.Body {
		t.Fatalf("批内次条: %+v %v", next, err)
	}

	s.Now = func() time.Time { return now.AddDate(0, 0, 2) }
	if _, err := s.ClaimTodayAccounts(ctx, member.UserID, NewID(), req); err == nil {
		t.Fatal("空批次跨批领取")
	}
}
