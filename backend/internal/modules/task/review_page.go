package task

import (
	"context"
	"math"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/auditevent"
	"baituber.cn/yanxuan/v2/ent/predicate"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/taskversion"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/listfilter"
	"entgo.io/ent/dialect/sql"
)

const reviewPageSize = 12

// ReviewPage retains the existing assignment-status API for its callers.
func (s *Service) ReviewPage(ctx context.Context, page int, status enum.AssignmentStatus, platform enum.Platform) ([]AssignmentDTO, int, error) {
	var filter ReviewFilter
	if status != "" {
		filter.Status.Values = []string{string(status)}
	}

	if platform != "" {
		filter.Platform.Values = []string{string(platform)}
	}

	return s.FilteredReviewPage(ctx, page, filter)
}

type ReviewFilter struct {
	Status   listfilter.Set
	Platform listfilter.Set
	TaskID   listfilter.Set
}

func withSubmission(conditions ...predicate.Submission) predicate.Assignment {
	return func(selector *sql.Selector) {
		table := sql.Table(submission.Table)
		matching := sql.Select(table.C(submission.FieldAssignmentID)).From(table)
		for _, condition := range conditions {
			condition(matching)
		}

		selector.Where(sql.In(selector.C(assignment.FieldID), matching))
	}
}

func reviewStatusCondition(value string, platforms []enum.Platform) (predicate.Assignment, error) {
	var conditions []predicate.Submission
	if len(platforms) > 0 {
		conditions = append(conditions, submission.PlatformIn(platforms...))
	}

	if result, ok := strings.CutPrefix(value, "result:"); ok {
		if result == "settled" {
			return withSubmission(append(conditions, submission.SettlementIDNEQ(""))...), nil
		}

		status := enum.SubmissionStatus(result)
		if !status.Valid() {
			return nil, app.Invalid("平台审核结果无效")
		}

		return withSubmission(append(conditions, submission.StatusEQ(status), submission.SettlementIDEQ(""))...), nil
	}

	// Bare pending_review and rejected are historical links to platform review results.
	switch value {
	case string(enum.AssignmentPendingReview):
		return withSubmission(append(conditions, submission.StatusEQ(enum.SubmissionPending))...), nil
	case string(enum.AssignmentRejected):
		return withSubmission(append(conditions, submission.StatusEQ(enum.SubmissionRejected))...), nil
	}

	status := enum.AssignmentStatus(strings.TrimPrefix(value, "task:"))
	if !status.Valid() {
		return nil, app.Invalid("任务状态无效")
	}

	return assignment.StatusEQ(status), nil
}

func (s *Service) FilteredReviewPage(ctx context.Context, page int, filter ReviewFilter) ([]AssignmentDTO, int, error) {
	if page < 1 || page > math.MaxInt/reviewPageSize {
		return nil, 0, app.Invalid("分页参数无效")
	}

	query := s.Client.Assignment.Query()
	if filter.TaskID.Exclude {
		query.Where(assignment.TaskIDNotIn(filter.TaskID.Values...))
	} else if len(filter.TaskID.Values) > 0 {
		query.Where(assignment.TaskIDIn(filter.TaskID.Values...))
	}

	var platforms []enum.Platform
	for _, value := range filter.Platform.Values {
		platform := enum.Platform(value)
		if !platform.Valid() {
			return nil, 0, app.Invalid("发布平台无效")
		}

		platforms = append(platforms, platform)
	}

	if len(platforms) > 0 {
		match := withSubmission(submission.PlatformIn(platforms...))
		if filter.Platform.Exclude {
			query.Where(assignment.Not(match))
			platforms = nil
		} else {
			query.Where(match)
		}
	}

	var states []predicate.Assignment
	for _, value := range filter.Status.Values {
		if value == "all" {
			continue
		}

		condition, err := reviewStatusCondition(value, platforms)
		if err != nil {
			return nil, 0, err
		}

		states = append(states, condition)
	}

	if len(states) > 0 {
		match := assignment.Or(states...)
		if filter.Status.Exclude {
			match = assignment.Not(match)
		}

		query.Where(match)
	}

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * reviewPageSize
	if offset >= total {
		return []AssignmentDTO{}, total, nil
	}

	rows, err := query.
		Order(ent.Desc(assignment.FieldCreatedAt, assignment.FieldID)).
		Offset(offset).
		Limit(reviewPageSize).
		All(ctx)
	if err != nil {
		return nil, 0, err
	}

	details, err := s.reviewDetails(ctx, rows)
	return details, total, err
}

func (s *Service) reviewDetails(ctx context.Context, rows []*ent.Assignment) ([]AssignmentDTO, error) {
	details := make([]AssignmentDTO, 0, len(rows))
	if len(rows) == 0 {
		return details, nil
	}

	assignmentIDs := make([]string, 0, len(rows))
	versionIDs := make([]string, 0, len(rows))
	taskIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		taskIDs = append(taskIDs, row.TaskID)
		assignmentIDs = append(assignmentIDs, row.ID)
		versionIDs = append(versionIDs, row.VersionID)
	}

	codes, err := taskCodes(ctx, s.Client, taskIDs)
	if err != nil {
		return nil, err
	}

	versions, err := s.Client.TaskVersion.Query().
		Where(taskversion.IDIn(versionIDs...)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	submissions, err := s.Client.Submission.Query().
		Where(submission.AssignmentIDIn(assignmentIDs...)).
		Order(ent.Asc(submission.FieldPlatform)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	events, err := s.Client.AuditEvent.Query().
		Where(
			auditevent.ReferenceIDIn(assignmentIDs...),
			auditevent.ActionEQ(enum.AuditSubmissionSubmit),
		).
		Order(ent.Asc(auditevent.FieldCreatedAt)).
		Select(auditevent.FieldReferenceID, auditevent.FieldReason, auditevent.FieldCreatedAt).
		All(ctx)
	if err != nil {
		return nil, err
	}

	versionsByID := make(map[string]*ent.TaskVersion, len(versions))
	for _, version := range versions {
		versionsByID[version.ID] = version
	}

	submissionsByAssignment := make(map[string][]*ent.Submission, len(rows))
	for _, record := range submissions {
		submissionsByAssignment[record.AssignmentID] = append(submissionsByAssignment[record.AssignmentID], record)
	}

	type submissionKey struct {
		assignmentID string
		platform     enum.Platform
	}

	submissionTimes := make(map[submissionKey]time.Time, len(events))
	for _, event := range events {
		key := submissionKey{
			assignmentID: event.ReferenceID,
			platform:     enum.Platform(event.Reason),
		}
		submissionTimes[key] = event.CreatedAt
	}

	for _, row := range rows {
		version := versionsByID[row.VersionID]
		if version == nil {
			return nil, app.NotFound()
		}

		records := submissionsByAssignment[row.ID]
		detail := assignmentDetail(row, version, records)
		detail.TaskCode = codes[row.TaskID]
		for index, record := range records {
			key := submissionKey{
				assignmentID: row.ID,
				platform:     record.Platform,
			}
			if submittedAt, found := submissionTimes[key]; found {
				detail.Submissions[index].SubmittedAt = &submittedAt
			} else if record.Revision == 1 {
				detail.Submissions[index].SubmittedAt = &record.CreatedAt
			}
		}

		details = append(details, detail)
	}

	return details, nil
}
