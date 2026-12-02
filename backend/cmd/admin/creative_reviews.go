package main

import (
	"context"
	"sort"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/auditevent"
	"baituber.cn/yanxuan/v2/ent/creativetask"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/fileobject"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

type creativeReviewRow struct {
	ID          string
	TaskTitle   string
	Distributor string
	FileName    string
	MediaType   enum.FileMediaType
	Files       []string
	CopyText    string
	Status      enum.CreativeWorkStatus
	Reason      string
	Revision    int
	SubmittedAt time.Time
}

func (admin *admin) loadCreativeReviews(ctx context.Context, page *creativePage, filter string) error {
	db := admin.services.Client
	var totals []struct {
		Status enum.CreativeWorkStatus `json:"status"`
		Count  int                     `json:"count"`
	}
	err := db.CreativeWork.Query().
		Where(creativework.StatusNEQ(enum.CreativeDraft)).
		GroupBy(creativework.FieldStatus).
		Aggregate(ent.Count()).
		Scan(ctx, &totals)
	if err != nil {
		return err
	}

	page.Counts = make(map[string]int)
	for _, total := range totals {
		page.Counts[string(total.Status)] = total.Count
		page.Counts["all"] += total.Count
	}

	appeals, err := admin.services.Creative.Appeals(ctx, "", "")
	if err != nil {
		return err
	}

	page.Counts["appeals"] = len(appeals)
	if filter == "appeals" {
		page.Appeals = appeals
		page.Filter = filter
		return nil
	}

	page.Counts["approved"] += page.Counts["linked"] + page.Counts["rewarded"]
	query := db.CreativeWork.Query()
	switch filter {
	case "linked", "rewarded":
		page.Evidence = true
		page.Filter = filter
		page.Works, err = admin.services.Creative.WorksByStatus(ctx, enum.CreativeWorkStatus(filter))
		return err
	case "approved":
		query.Where(creativework.StatusIn(enum.CreativeApproved, enum.CreativeLinked, enum.CreativeRewarded))
	case "rejected":
		query.Where(creativework.StatusEQ(enum.CreativeRejected))
	case "all":
		query.Where(creativework.StatusNEQ(enum.CreativeDraft))
	default:
		filter = "pending"
		query.Where(creativework.StatusEQ(enum.CreativePending))
	}

	page.Filter = filter
	works, err := query.Order(ent.Desc(creativework.FieldID)).All(ctx)
	if err != nil || len(works) == 0 {
		return err
	}

	var workIDs, taskIDs, memberIDs, fileIDs []string
	for _, work := range works {
		workIDs = append(workIDs, work.ID)
		taskIDs = append(taskIDs, work.TaskID)
		memberIDs = append(memberIDs, work.UserID)
		if len(work.Files) == 1 && page.CanFiles {
			fileIDs = append(fileIDs, work.Files[0])
		}
	}

	tasks, err := db.CreativeTask.Query().Where(creativetask.IDIn(taskIDs...)).
		Select(creativetask.FieldID, creativetask.FieldTitle, creativetask.FieldMediaType).All(ctx)
	if err != nil {
		return err
	}

	taskByID := make(map[string]*ent.CreativeTask, len(tasks))
	for _, task := range tasks {
		taskByID[task.ID] = task
	}

	members, err := db.User.Query().Where(user.IDIn(memberIDs...)).
		Select(user.FieldID, user.FieldNickname).All(ctx)
	if err != nil {
		return err
	}

	names := make(map[string]string, len(members))
	for _, member := range members {
		names[member.ID] = member.Nickname
	}

	files := make(map[string]string, len(fileIDs))
	if len(fileIDs) > 0 {
		objects, err := db.FileObject.Query().Where(fileobject.IDIn(fileIDs...), fileobject.IdentityPrivateEQ(false)).
			Select(fileobject.FieldID, fileobject.FieldName).All(ctx)
		if err != nil {
			return err
		}

		for _, object := range objects {
			files[object.ID] = object.Name
		}
	}

	var dates []struct {
		WorkID      string    `json:"reference_id"`
		SubmittedAt time.Time `json:"max"`
	}
	err = db.AuditEvent.Query().
		Where(auditevent.ReferenceIDIn(workIDs...), auditevent.ActionEQ(enum.AuditCreativeSubmit)).
		GroupBy(auditevent.FieldReferenceID).
		Aggregate(ent.Max(auditevent.FieldCreatedAt)).
		Scan(ctx, &dates)
	if err != nil {
		return err
	}

	submitted := make(map[string]time.Time, len(dates))
	for _, date := range dates {
		submitted[date.WorkID] = date.SubmittedAt
	}

	for _, work := range works {
		row := creativeReviewRow{
			ID:          work.ID,
			Distributor: names[work.UserID],
			Files:       work.Files,
			CopyText:    work.CopyText,
			Status:      work.Status,
			Reason:      work.Reason,
			Revision:    work.Revision,
			SubmittedAt: submitted[work.ID],
		}
		if task := taskByID[work.TaskID]; task != nil {
			row.TaskTitle = task.Title
			row.MediaType = task.MediaType
		}

		if len(work.Files) == 1 {
			row.FileName = files[work.Files[0]]
		}

		page.ReviewRows = append(page.ReviewRows, row)
	}

	sort.SliceStable(page.ReviewRows, func(i, j int) bool {
		return page.ReviewRows[i].SubmittedAt.After(page.ReviewRows[j].SubmittedAt)
	})
	return nil
}
