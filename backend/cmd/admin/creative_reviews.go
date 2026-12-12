package main

import (
	"context"
	"slices"
	"sort"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/auditevent"
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/ent/creativetask"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/fileobject"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"entgo.io/ent/dialect/sql"
)

type creativeReviewRow struct {
	PendingLinks []creative.Link
	Links        []creative.Link
	ID           string
	Project      string
	TaskTitle    string
	Distributor  string
	FileName     string
	MediaType    enum.FileMediaType
	Files        []string
	CopyText     string
	Status       enum.CreativeWorkStatus
	Reason       string
	Revision     int
	SubmittedAt  time.Time
}

func (admin *admin) loadCreativeReviews(ctx context.Context, page *creativePage, filter string) error {
	db := admin.services.Client
	var totals []struct {
		Status enum.CreativeWorkStatus `json:"status"`
		Count  int                     `json:"count"`
	}
	query := db.CreativeWork.Query().Where(creativework.StatusNEQ(enum.CreativeDraft))
	var taskIDs []string
	if len(page.TaskFilter.Values) > 0 || len(page.ProjectFilter.Values) > 0 {
		taskIDs = []string{}
		for _, choice := range page.TaskChoices {
			if page.matchesTask(choice.ID, choice.Project) {
				taskIDs = append(taskIDs, choice.ID)
			}
		}

		query.Where(creativework.TaskIDIn(taskIDs...))
	}

	if err := page.filterSubmittedDate(query); err != nil {
		return err
	}

	err := query.Clone().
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

	page.Counts["pending"] += page.Counts["links_review"]
	page.Counts["rejected"] += page.Counts["links_rejected"]
	page.Counts["approved"] += page.Counts["linked"] + page.Counts["rewarded"]
	if len(page.StateFilter.Values) == 0 && filter != "all" {
		if filter == "" {
			filter = "pending"
		}

		page.StateFilter.Values = []string{filter}
	}

	var states []enum.CreativeWorkStatus
	for _, value := range page.StateFilter.Values {
		state := enum.CreativeWorkStatus(value)
		if !state.Valid() || state == enum.CreativeDraft {
			return app.Invalid("创作审核状态无效")
		}

		states = append(states, state)
		if state == enum.CreativePending {
			states = append(states, enum.CreativeLinksReview)
		}

		if state == enum.CreativeRejected {
			states = append(states, enum.CreativeLinksRejected)
		}

		if state == enum.CreativeApproved {
			states = append(states, enum.CreativeLinked, enum.CreativeRewarded)
		}
	}

	page.Filter = "all"
	if len(states) > 0 {
		page.Filter = "multiple"
		if page.StateFilter.Exclude {
			query.Where(creativework.StatusNotIn(states...))
		} else {
			query.Where(creativework.StatusIn(states...))
			if len(page.StateFilter.Values) == 1 {
				page.Filter = page.StateFilter.Values[0]
			}

			page.Evidence = !slices.ContainsFunc(page.StateFilter.Values, func(value string) bool {
				return value != "linked" && value != "rewarded"
			})
		}
	}

	if page.Evidence {
		ids, err := query.IDs(ctx)
		if err != nil || len(ids) == 0 {
			return err
		}

		page.Works, err = admin.services.Creative.WorksByIDs(ctx, ids)
		return err
	}

	works, err := query.Order(ent.Desc(creativework.FieldID)).All(ctx)
	if err != nil || len(works) == 0 {
		return err
	}

	var workIDs, rowTaskIDs, memberIDs, fileIDs []string
	for _, work := range works {
		workIDs = append(workIDs, work.ID)
		rowTaskIDs = append(rowTaskIDs, work.TaskID)
		memberIDs = append(memberIDs, work.UserID)
		if len(work.Files) == 1 && page.CanFiles {
			fileIDs = append(fileIDs, work.Files[0])
		}
	}

	links, err := db.CreativeLink.Query().Where(creativelink.WorkIDIn(workIDs...)).Order(ent.Asc(creativelink.FieldPlatform)).All(ctx)
	if err != nil {
		return err
	}

	byWork := make(map[string][]*ent.CreativeLink)
	for _, link := range links {
		byWork[link.WorkID] = append(byWork[link.WorkID], link)
	}

	tasks, err := db.CreativeTask.Query().Where(creativetask.IDIn(rowTaskIDs...)).
		Select(creativetask.FieldID, creativetask.FieldTitle, creativetask.FieldProject, creativetask.FieldMediaType).All(ctx)
	if err != nil {
		return err
	}

	taskByID := make(map[string]*ent.CreativeTask, len(tasks))
	for _, task := range tasks {
		taskByID[task.ID] = task
	}

	members, err := admin.services.UsersByIDs(ctx, memberIDs)
	if err != nil {
		return err
	}

	names := make(map[string]string, len(members))
	for _, member := range members {
		names[member.ID] = creatorIdentity(member)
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
		for _, link := range byWork[work.ID] {
			view := creative.Link{
				ID:              link.ID,
				ReviewStatus:    link.ReviewStatus,
				ReviewReason:    link.ReviewReason,
				Visibility:      link.Visibility,
				CheckedAt:       link.GuestCheckedAt,
				ExceptionAt:     link.ExceptionAt,
				Handle:          work.PublishingHandles[link.Platform],
				AuthorAccountID: link.AuthorAccountID,
				PublishedLink: creative.PublishedLink{
					URL:      link.URL,
					Revision: link.ReviewRevision,
					Platform: link.Platform,
				},
			}
			row.Links = append(row.Links, view)
			if link.ReviewStatus == enum.SubmissionPending {
				row.PendingLinks = append(row.PendingLinks, view)
			}
		}

		if task := taskByID[work.TaskID]; task != nil {
			row.Project = task.Project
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

func (page *creativePage) filterSubmittedDate(query *ent.CreativeWorkQuery) error {
	if page.SubmittedFrom == "" && page.SubmittedTo == "" {
		return nil
	}

	var bounds []*sql.Predicate
	lastSubmit := sql.Max(auditevent.FieldCreatedAt)
	if page.SubmittedFrom != "" {
		from, err := time.ParseInLocation(time.DateOnly, page.SubmittedFrom, beijing)
		if err != nil {
			return app.Invalid("提交开始日期无效")
		}

		bounds = append(bounds, sql.GTE(lastSubmit, from))
	}

	if page.SubmittedTo != "" {
		to, err := time.ParseInLocation(time.DateOnly, page.SubmittedTo, beijing)
		if err != nil || page.SubmittedFrom > page.SubmittedTo {
			return app.Invalid("提交结束日期无效或早于开始日期")
		}

		bounds = append(bounds, sql.LT(lastSubmit, to.AddDate(0, 0, 1)))
	}

	query.Where(func(selector *sql.Selector) {
		events := sql.Table(auditevent.Table)
		reference := events.C(auditevent.FieldReferenceID)
		latest := sql.Select(reference).From(events).
			Where(sql.EQ(events.C(auditevent.FieldAction), enum.AuditCreativeSubmit)).
			GroupBy(reference).
			Having(sql.And(bounds...))
		selector.Where(sql.In(selector.C(creativework.FieldID), latest))
	})
	return nil
}
