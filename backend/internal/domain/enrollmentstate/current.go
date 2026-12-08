package enrollmentstate

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/ent/userenrollment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"context"
)

func LoadCurrent(query *ent.UserEnrollmentQuery) {
	query.Where(userenrollment.IsCurrentEQ(true))
}

func Current(member *ent.User) *ent.UserEnrollment {
	for _, record := range member.Edges.Enrollment {
		if record.IsCurrent {
			return record
		}
	}

	return nil
}

func IsVerified(member *ent.User) bool {
	verification := member.Edges.Verification
	if verification != nil && verification.VerifiedAt != nil {
		return true
	}

	// Existing approved enrollments predate the verification timestamp.
	enrollment := Current(member)
	return enrollment != nil && enrollment.Status == enum.EnrollmentApproved
}

// Approval also establishes real-name verification, including for legacy enrollments.
func CanViewTaskDetails(ctx context.Context, client *ent.Client, uid string) (bool, error) {
	return client.User.Query().Where(
		user.IDEQ(uid),
		user.HasEnrollmentWith(userenrollment.IsCurrentEQ(true), userenrollment.StatusEQ(enum.EnrollmentApproved)),
	).Exist(ctx)
}
