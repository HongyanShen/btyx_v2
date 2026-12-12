package accounts

import (
	"context"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/ent/userenrollment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"strings"
)

type Service struct {
	*app.Runtime
	Reader okdata.Reader
}

type BindInput struct {
	Platform enum.Platform `json:"platform"`
	Value    string        `json:"value"`
}

type Account struct {
	Remaining    int                   `json:"remaining"`
	RemoveReason string                `json:"remove_reason,omitempty"`
	Status       enum.EnrollmentStatus `json:"status"`
	Reason       string                `json:"reason"`
	TodayUsed    int                   `json:"today_used"`
	EnrollmentID string                `json:"enrollment_id,omitempty"`
	ID           string                `json:"id"`
	Platform     enum.Platform         `json:"platform"`
	Handle       string                `json:"handle"`
	Nickname     string                `json:"nickname"`
}

type List struct {
	DailyLimit int       `json:"daily_limit"`
	Limit      int       `json:"limit"`
	Accounts   []Account `json:"accounts"`
}

func (s *Service) List(ctx context.Context, uid string) (List, error) {
	policy, err := task.LoadMarketingPolicy(ctx, s.Client)
	if err != nil {
		return List{}, err
	}

	rows, err := s.Client.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid)).
		Order(ent.Asc(distributionaccount.FieldPlatform), ent.Asc(distributionaccount.FieldCreatedAt)).All(ctx)
	if err != nil {
		return List{}, err
	}

	out := List{
		DailyLimit: policy.DailyLimit,
		Limit:      policy.AccountLimit,
		Accounts:   make([]Account, 0, len(rows)),
	}
	options, err := task.PublishingOptions(ctx, s.Client, uid, s.Day(), policy)
	if err != nil {
		return List{}, err
	}

	rules, err := loadRemovalRules(ctx, s.Client, uid)
	if err != nil {
		return List{}, err
	}

	remaining := map[string]int{}
	used := make(map[string]int)
	for _, option := range options {
		used[option.ID] = option.Used
		remaining[option.ID] = option.Remaining
	}

	for _, row := range rows {
		out.Accounts = append(out.Accounts, Account{
			Remaining:    remaining[row.ID],
			RemoveReason: rules.reason(row),
			Status:       row.ReviewStatus,
			Reason:       row.ReviewReason,
			TodayUsed:    used[row.ID],
			EnrollmentID: row.EnrollmentID,
			ID:           row.ID,
			Platform:     row.Platform,
			Handle:       row.Handle,
			Nickname:     row.Nickname,
		})
	}

	return out, nil
}

func (s *Service) Bind(ctx context.Context, actor, uid string, input BindInput) error {
	info, err := s.ResolveAccount(ctx, input.Platform, input.Value)
	if err != nil {
		return err
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return false, app.WrapMissing(err)
		}

		previous, err := tx.DistributionAccount.Query().Where(distributionaccount.PlatformEQ(input.Platform), distributionaccount.AccountIDEQ(info.ID)).Only(ctx)
		if err == nil {
			if previous.UserID == uid {
				return false, nil
			}

			return false, app.Conflict("该账号已绑定其他分发员")
		}

		if !ent.IsNotFound(err) {
			return false, err
		}

		policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return false, err
		}

		count, err := tx.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid), distributionaccount.PlatformEQ(input.Platform)).Count(ctx)
		if err != nil {
			return false, err
		}

		if count >= policy.AccountLimit {
			return false, app.Conflict("该平台分发账号已达上限")
		}

		status := enum.EnrollmentApproved
		if actor == uid {
			eligible, err := tx.UserEnrollment.Query().Where(userenrollment.UserIDEQ(uid), userenrollment.IsCurrentEQ(true), userenrollment.StatusEQ(enum.EnrollmentApproved)).Exist(ctx)
			if err != nil {
				return false, err
			}

			if !eligible {
				return false, app.Forbidden("报名通过后可添加分发账号")
			}

			status = enum.EnrollmentPending
		}

		row, err := tx.DistributionAccount.Create().SetReviewStatus(status).SetUserID(uid).SetPlatform(input.Platform).SetAccountID(info.ID).
			SetNickname(info.Name).SetHandle(info.Username).Save(ctx)
		if ent.IsConstraintError(err) {
			return false, app.Conflict("该账号已绑定其他分发员")
		}

		if err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditAccountBind, row.ID, "", "分发员编号："+uid)
	})
	return err
}

func (s *Service) Remove(ctx context.Context, actor, uid, id string) error {
	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return false, app.WrapMissing(err)
		}

		row, err := tx.DistributionAccount.Query().Where(distributionaccount.IDEQ(id), distributionaccount.UserIDEQ(uid)).ForUpdate().Only(ctx)
		if ent.IsNotFound(err) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		rules, err := loadRemovalRules(ctx, tx.Client(), uid)
		if err != nil {
			return false, err
		}

		if reason := rules.reason(row); reason != "" {
			return false, app.Conflict(reason)
		}

		if err := tx.DistributionAccount.DeleteOne(row).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditAccountUnbind, id, "", "分发员编号："+uid)
	})
	return err
}

func (s *Service) Review(ctx context.Context, actor, uid, id string, approve bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !approve && reason == "" {
		return app.Invalid("请输入不通过原因")
	}

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return false, app.WrapMissing(err)
		}

		row, err := tx.DistributionAccount.Query().Where(distributionaccount.IDEQ(id), distributionaccount.UserIDEQ(uid)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if row.EnrollmentID != "" {
			application, err := tx.UserEnrollment.Get(ctx, row.EnrollmentID)
			if err != nil {
				return false, err
			}

			if application.Status == enum.EnrollmentPending {
				return false, app.Conflict("请先处理该账号所属的报名")
			}
		}

		status := enum.EnrollmentRejected
		if approve {
			status = enum.EnrollmentApproved
		}

		if row.ReviewStatus == status && row.ReviewReason == reason {
			return true, nil
		}

		if row.ReviewStatus != enum.EnrollmentPending {
			return false, app.Conflict("账号审核结果已更新")
		}

		if err := tx.DistributionAccount.UpdateOne(row).SetReviewStatus(status).SetReviewReason(reason).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditAccountBind, id, reason, "分发账号审核："+string(status))
	})
	return err
}

type removalRules struct {
	approved    map[enum.Platform]int
	unpublished map[enum.Platform]map[string]bool
}

func loadRemovalRules(ctx context.Context, db *ent.Client, uid string) (removalRules, error) {
	rules := removalRules{
		approved:    map[enum.Platform]int{},
		unpublished: map[enum.Platform]map[string]bool{},
	}
	rows, err := db.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid), distributionaccount.ReviewStatusEQ(enum.EnrollmentApproved)).Select(distributionaccount.FieldPlatform).All(ctx)
	if err != nil {
		return rules, err
	}

	for _, row := range rows {
		rules.approved[row.Platform]++
	}

	works, err := db.CreativeWork.Query().
		Where(creativework.UserIDEQ(uid), creativework.StatusIn(enum.CreativeDraft, enum.CreativePending, enum.CreativeRejected, enum.CreativeApproved, enum.CreativeLinksReview, enum.CreativeLinksRejected)).
		Select(creativework.FieldPublishingAccounts).
		All(ctx)
	if err != nil {
		return rules, err
	}

	for _, work := range works {
		for platform, id := range work.PublishingAccounts {
			rules.reserve(platform, id)
		}
	}

	jobs, err := db.Assignment.Query().Where(assignment.UserIDEQ(uid), assignment.StatusIn(enum.AssignmentInProgress, enum.AssignmentRejected, enum.AssignmentPendingReview)).Select(assignment.FieldPublishingAccounts).All(ctx)
	if err != nil {
		return rules, err
	}

	ids := make([]string, 0, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}

	if len(ids) == 0 {
		return rules, nil
	}

	links, err := db.Submission.Query().Where(submission.AssignmentIDIn(ids...), submission.URLNEQ("")).Select(submission.FieldAssignmentID, submission.FieldPlatform).All(ctx)
	if err != nil {
		return rules, err
	}

	type slot struct {
		job      string
		platform enum.Platform
	}
	linked := make(map[slot]bool, len(links))
	for _, link := range links {
		linked[slot{link.AssignmentID, link.Platform}] = true
	}

	for _, job := range jobs {
		for platform, id := range job.PublishingAccounts {
			if !linked[slot{job.ID, platform}] {
				rules.reserve(platform, id)
			}
		}
	}

	return rules, nil
}

func (rules removalRules) reserve(platform enum.Platform, id string) {
	if rules.unpublished[platform] == nil {
		rules.unpublished[platform] = make(map[string]bool)
	}

	rules.unpublished[platform][id] = true
}

func (rules removalRules) reason(row *ent.DistributionAccount) string {
	if row.ReviewStatus == enum.EnrollmentPending {
		return "账号正在等待运营审核"
	}

	if row.ReviewStatus != enum.EnrollmentApproved {
		return ""
	}

	if rules.unpublished[row.Platform][row.AccountID] {
		return "这个账号还有未交发布链接的任务"
	}

	if rules.approved[row.Platform] <= 1 {
		return "这是该平台最后一个可用账号，请先添加新号并等待审核通过"
	}

	return ""
}
