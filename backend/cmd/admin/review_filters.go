package main

import (
	"context"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	taskentity "baituber.cn/yanxuan/v2/ent/task"
	"baituber.cn/yanxuan/v2/ent/taskversion"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"entgo.io/ent/dialect/sql"
)

func (page *creativePage) listFilters(account string, explicit bool) tableFilters {
	projects := tableFilter{
		Key:        "project",
		Label:      "项目名",
		Set:        page.ProjectFilter,
		Searchable: true,
	}
	for _, project := range page.FilterProjects {
		projects.Choices = append(projects.Choices, filterChoice{
			Value: project,
			Label: project,
		})
	}

	tasks := tableFilter{
		Key:        "task_id",
		Label:      "任务",
		Set:        page.TaskFilter,
		Searchable: true,
		Parent:     "project",
	}
	for _, row := range page.TaskChoices {
		if !page.ProjectFilter.Matches(row.Project) {
			continue
		}

		label := row.Title
		if row.Project != "" {
			label = row.Project + " · " + label
		}

		tasks.Choices = append(tasks.Choices, filterChoice{
			Value:       row.ID,
			Label:       label,
			ParentValue: row.Project,
		})
	}

	if !page.Reviewing {
		return tableFilters{
			Account:  account,
			Path:     creativeTasksRoute.Path,
			Explicit: explicit,
			Fields:   []tableFilter{projects, tasks},
		}
	}

	state := tableFilter{
		Key:   "state",
		Label: "状态",
		Set:   page.StateFilter,
		Empty: "all",
	}
	state.Choices = []filterChoice{
		{
			Value: "pending",
			Label: "待审核",
		},
		{
			Value: "approved",
			Label: "已通过",
		},
		{
			Value: "rejected",
			Label: "已驳回",
		},
		{
			Value: "cancelled",
			Label: "已取消",
		},
		{
			Value: "linked",
			Label: "待核点赞",
		},
		{
			Value: "rewarded",
			Label: "已核奖励",
		},
	}

	dates := tableFilter{
		Key:       "submitted",
		DateRange: true,
		Label:     "提交时间",
		From:      page.SubmittedFrom,
		To:        page.SubmittedTo,
	}
	return tableFilters{
		Account:  account,
		Path:     creativeWorksRoute.Path,
		Explicit: explicit,
		Fields:   []tableFilter{dates, projects, tasks, state},
	}
}

func publishFilters(account string, explicit bool, filter task.ReviewFilter, tasks []filterChoice) tableFilters {
	status := filter.Status
	status.Values = slices.Clone(status.Values)
	for i, value := range status.Values {
		switch value {
		case string(enum.AssignmentPendingReview):
			status.Values[i] = "result:pending"
		case string(enum.AssignmentRejected):
			status.Values[i] = "result:rejected"
		default:
			if !strings.Contains(value, ":") {
				status.Values[i] = "task:" + value
			}
		}
	}

	state := tableFilter{
		Key:   "status",
		Label: "状态",
		Set:   status,
		Empty: "all",
	}
	for _, value := range []enum.SubmissionStatus{enum.SubmissionPending, enum.SubmissionApproved, enum.SubmissionRejected, enum.SubmissionWaived, enum.SubmissionInvalid} {
		state.Choices = append(state.Choices, filterChoice{
			Value: "result:" + string(value),
			Label: submissionStateLabels[value],
			Group: "平台审核结果",
		})
	}

	state.Choices = append(state.Choices, filterChoice{
		Value: "result:settled",
		Label: "已结算",
		Group: "平台审核结果",
	})
	for _, value := range []enum.AssignmentStatus{enum.AssignmentInProgress, enum.AssignmentPendingReview, enum.AssignmentRejected, enum.AssignmentPendingSettlement, enum.AssignmentSettled, enum.AssignmentRevoked, enum.AssignmentExpired, enum.AssignmentNotPayable} {
		state.Choices = append(state.Choices, filterChoice{
			Value: "task:" + string(value),
			Label: assignmentStateLabels[value],
			Group: "任务整体状态",
		})
	}

	platform := tableFilter{
		Key:   "platform",
		Label: "发布平台",
		Set:   filter.Platform,
	}
	for _, value := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		platform.Choices = append(platform.Choices, filterChoice{
			Value: string(value),
			Label: platformNames[value],
		})
	}

	tasksField := tableFilter{
		Key:        "task_id",
		Label:      "任务",
		Set:        filter.TaskID,
		Searchable: true,
		Choices:    tasks,
	}
	return tableFilters{
		Account:  account,
		Path:     reviewsRoute.Path,
		Explicit: explicit,
		Fields:   []tableFilter{tasksField, state, platform},
	}
}

// Include titles from assigned versions so operators can find a task by its historical title.
func (admin *admin) publishTaskChoices(ctx context.Context) ([]filterChoice, error) {
	db := admin.services.Client
	versions, err := db.TaskVersion.Query().Where(func(selector *sql.Selector) {
		rows := sql.Table(assignment.Table)
		selector.Where(sql.In(selector.C(taskversion.FieldID), sql.Select(rows.C(assignment.FieldVersionID)).From(rows)))
	}).Select(taskversion.FieldTaskID, taskversion.FieldTitle).Order(ent.Desc(taskversion.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}

	labels := make(map[string][]string)
	var ids []string
	for _, version := range versions {
		if _, ok := labels[version.TaskID]; !ok {
			ids = append(ids, version.TaskID)
		}

		labels[version.TaskID] = append(labels[version.TaskID], version.Title)
	}

	rows, err := db.Task.Query().Where(taskentity.IDIn(ids...)).
		Select(taskentity.FieldID, taskentity.FieldDisplayNumber, taskentity.FieldProjectCode).
		All(ctx)
	if err != nil {
		return nil, err
	}

	codes := make(map[string]string, len(rows))
	for _, row := range rows {
		code, err := task.DisplayCode(row.DisplayNumber, row.ProjectCode)
		if err != nil {
			return nil, err
		}

		codes[row.ID] = code
	}

	choices := make([]filterChoice, 0, len(ids))
	for _, id := range ids {
		titles := labels[id]
		label := titles[0]
		if code := codes[id]; code != "" {
			label = code + " · " + label
		}

		choices = append(choices, filterChoice{
			Value:    id,
			Label:    label,
			Keywords: strings.Join(titles, " "),
		})
	}

	return choices, nil
}
