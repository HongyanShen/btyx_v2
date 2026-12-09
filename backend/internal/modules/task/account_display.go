package task

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"context"
)

// DisplayOptions adds unavailable accounts only after claim eligibility and quota calculation.
func DisplayOptions(ctx context.Context, db *ent.Client, uid string, options []PublishingOption) ([]PublishingOption, error) {
	rows, err := db.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid), distributionaccount.ReviewStatusNEQ(enum.EnrollmentApproved)).Order(ent.Asc(distributionaccount.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, err
	}

	for _, r := range rows {
		reason := "账号审核中"
		if r.ReviewStatus == enum.EnrollmentRejected {
			reason = "账号审核未通过"
			if r.ReviewReason != "" {
				reason += "：" + r.ReviewReason
			}
		}

		options = append(options, PublishingOption{
			ID:             r.ID,
			Handle:         r.Handle,
			AccountID:      r.AccountID,
			Platform:       r.Platform,
			DisabledReason: reason,
		})
	}

	return options, nil
}
