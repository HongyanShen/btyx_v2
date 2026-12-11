package task

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/operator"
	"baituber.cn/yanxuan/v2/ent/task"
	"baituber.cn/yanxuan/v2/ent/taskversion"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type GroupThumbnail struct {
	FileID       string                 `json:"file_id"`
	PlaybackURL  string                 `json:"playback_url,omitempty"`
	PreviewState enum.VideoPreviewState `json:"preview_state,omitempty"`
	URL          string                 `json:"url,omitempty"`
	MediaType    enum.FileMediaType     `json:"media_type"`
}

type DistributionGroup struct {
	ListedAt   time.Time          `json:"listed_at"`
	MediaType  enum.FileMediaType `json:"media_type,omitempty"`
	Redacted   bool               `json:"redacted,omitempty"`
	Body       string             `json:"body,omitempty"`
	PriceFen   string             `json:"price_fen,omitempty"`
	Deadline   string             `json:"deadline,omitempty"`
	Excerpt    string             `json:"excerpt,omitempty"`
	Thumbnails []GroupThumbnail   `json:"thumbnails,omitempty"`
	ID         string             `json:"id"`
	Title      string             `json:"title"`
	Project    string             `json:"project"`
	Platforms  []enum.Platform    `json:"platforms"`
	Remaining  int                `json:"remaining"`
	Matched    bool               `json:"matched"`
}

func nextGroupVideo(ctx context.Context, client *ent.Client, group, day, uid string, reclaim bool, options []PublishingOption) (*ent.TaskVersion, error) {
	rows, err := client.Task.Query().Where(task.Or(task.DistributionGroupEQ(group), task.IDEQ(group))).Order(ent.Asc(task.FieldQueuePosition)).All(ctx)
	if err != nil {
		return nil, err
	}

	var ids []string
	for _, row := range rows {
		ids = append(ids, row.CurrentVersionID)
	}

	cancelled, err := cancelledAccounts(ctx, client, uid, reclaim)
	if err != nil {
		return nil, err
	}

	available, err := unallocatedVersions(client, day).Where(taskversion.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]*ent.TaskVersion, len(available))
	for _, version := range available {
		byID[version.ID] = version
	}

	for _, id := range ids {
		if version := byID[id]; version != nil && coversPlatforms(version.Platforms, usableOptions(options, cancelled[version.TaskID], nil)) {
			return version, nil
		}
	}

	return nil, app.Conflict("该任务暂无可领取的视频")
}

const groupPageSize = 10

type GroupQuery struct {
	IncludeHome   bool
	HomeAfter     string
	homeUser      string
	PreviewFileID string
	Paged         bool
	After         string
	ID            string
}

type groupCursor struct {
	Matched bool
	Created time.Time
	ID      string
}

func (s *Service) distributionGroups(ctx context.Context, options []PublishingOption, query GroupQuery, previewAllowed bool, policy MarketingPolicy) ([]DistributionGroup, string, error) {
	var after groupCursor
	if query.After != "" {
		data, err := base64.RawURLEncoding.DecodeString(query.After)
		if err != nil || len(data) > 1024 || json.Unmarshal(data, &after) != nil || after.ID == "" || after.Created.IsZero() {
			return nil, "", app.Invalid("分页参数无效，请刷新任务列表")
		}
	}

	tags := make(map[enum.Platform][]string)
	for _, option := range options {
		if len(option.Tags) > 0 {
			tags[option.Platform] = append(tags[option.Platform], option.Tags...)
		}
	}

	tagJSON, err := json.Marshal(tags)
	if err != nil {
		return nil, "", err
	}

	// Select one representative version per task group while counting every available item.
	const grouped = `WITH items AS (
		SELECT coalesce(nullif(t.distribution_group,''), t.id) AS group_id, t.id,
			CASE WHEN $11='' THEN t.created_at ELSE greatest(t.created_at,
				(SELECT max(e.created_at) FROM audit_events e WHERE e.reference_id=t.id AND e.action=$12)
			) END AS created_at,
			t.queue_position, v.title, v.project, v.platforms, v.tags, v.body, v.files, v.price_fen, v.deadline,
			NOT EXISTS (SELECT 1 FROM assignments a WHERE a.allocation_key=t.id) AS available
		FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
		WHERE NOT t.deleted AND t.online AND (v.deadline='' OR v.deadline >= $1)
			AND ($2='' OR coalesce(nullif(t.distribution_group,''),t.id)=$2)
	), groups AS (
		SELECT DISTINCT ON (group_id) group_id, title, project, platforms, tags,
			max(created_at) OVER (PARTITION BY group_id) AS created_at,
			count(*) FILTER (WHERE available) OVER (PARTITION BY group_id) AS remaining
		FROM items ORDER BY group_id, queue_position, id
	), ranked AS (
		SELECT groups.*, EXISTS (
			SELECT 1 FROM jsonb_each($3::jsonb) account
			WHERE platforms ? account.key AND tags ?| ARRAY(SELECT jsonb_array_elements_text(account.value))
		) AS matched FROM groups
	), paged AS (
		SELECT group_id,title,project,platforms,remaining,matched,created_at FROM ranked
		WHERE ($4 OR ((matched AND $11=''),created_at,group_id) < ($5,$6,$7))
			AND ($11='' OR NOT EXISTS (
				SELECT 1 FROM assignments a JOIN tasks past ON past.id=a.task_id
				WHERE a.user_id=$11 AND NOT past.deleted
					AND coalesce(nullif(past.distribution_group,''),past.id)=ranked.group_id
					AND (a.member_cancelled OR a.status <> ALL($13::text[]))
			))
		ORDER BY (matched AND $11='') DESC,created_at DESC,group_id DESC LIMIT $8
	)
	SELECT p.*, CASE WHEN NOT $9 THEN '' WHEN $10 THEN sample.body ELSE left(sample.body,1000) END,
		sample.price_fen, sample.deadline,
		coalesce((SELECT fo.media_type FROM file_objects fo
			WHERE fo.id=sample.files->>0 AND fo.status='ready' AND NOT fo.identity_private),''),
		coalesce((SELECT jsonb_agg(to_jsonb(f)) FROM (
			SELECT fo.id,fo.media_type,fo.bucket,fo.object_key,fo.version_id,fo.storage FROM items i
			CROSS JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(i.files)='array' THEN i.files ELSE '[]'::jsonb END) WITH ORDINALITY AS asset(id,pos)
			JOIN file_objects fo ON fo.id=asset.id AND fo.status='ready' AND NOT fo.identity_private
			WHERE $9 AND i.group_id=p.group_id
			ORDER BY i.available DESC,i.queue_position,i.id,asset.pos LIMIT 3
		) f),'[]'::jsonb)
	FROM paged p CROSS JOIN LATERAL (
		SELECT i.body,i.price_fen,i.deadline,i.files FROM items i WHERE i.group_id=p.group_id
		ORDER BY i.available DESC,i.queue_position,i.id LIMIT 1
	) sample ORDER BY (matched AND $11='') DESC,created_at DESC,group_id DESC`
	var limit *int
	if query.Paged || query.After != "" {
		size := groupPageSize + 1
		limit = &size
	}

	detail := query.ID != "" && query.PreviewFileID == ""
	terminal := pq.Array([]enum.AssignmentStatus{
		enum.AssignmentSettled, enum.AssignmentExpired, enum.AssignmentRevoked, enum.AssignmentNotPayable,
	})
	rows, err := s.DB.QueryContext(ctx, grouped, s.Day(), query.ID, string(tagJSON), query.After == "", after.Matched, after.Created, after.ID, limit, previewAllowed, detail, query.homeUser, enum.AuditTaskVisibility, terminal)
	if err != nil {
		return nil, "", err
	}

	defer rows.Close()

	var groups []DistributionGroup
	var last groupCursor
	for rows.Next() {
		if limit != nil && len(groups) == groupPageSize {
			raw, err := json.Marshal(last)
			return groups, base64.RawURLEncoding.EncodeToString(raw), err
		}

		var group DistributionGroup
		var platforms, media []byte
		var body, deadline string
		var versionPrice decimal.Decimal
		if err := rows.Scan(&group.ID, &group.Title, &group.Project, &platforms, &group.Remaining, &group.Matched, &last.Created, &body, &versionPrice, &deadline, &group.MediaType, &media); err != nil {
			return nil, "", err
		}

		if err := json.Unmarshal(platforms, &group.Platforms); err != nil {
			return nil, "", err
		}

		group.PriceFen = policy.AllocationPrice(versionPrice).String()
		group.Deadline = deadline
		if previewAllowed {
			group.Excerpt = distributionExcerpt(body)
			if detail {
				group.Body = body
			}
		}

		group.Thumbnails, err = s.groupThumbnails(media)
		if err != nil {
			return nil, "", err
		}

		group.ListedAt = last.Created
		last.Matched = group.Matched && query.homeUser == ""
		last.ID = group.ID
		groups = append(groups, group)
	}

	return groups, "", rows.Err()
}

func (s *Service) CreateDistribution(ctx context.Context, actor string, inputs []TaskInput, assignee, key string, choices map[enum.Platform]string) (VersionDTO, error) {
	var members []DistributionRecipient
	if assignee != "" {
		members = []DistributionRecipient{{
			UserID:   assignee,
			Accounts: choices,
		}}
	}

	return s.CreateDistributionForMembers(ctx, actor, inputs, members, key)
}

func (s *Service) CreateDistributionForMembers(ctx context.Context, actor string, inputs []TaskInput, members []DistributionRecipient, key string) (VersionDTO, error) {
	if len(members) > len(inputs) {
		return VersionDTO{}, app.Invalid("指派人数超过素材数量，每位分发员需分配一条素材")
	}

	if len(inputs) == 0 {
		return VersionDTO{}, app.Invalid("请选择素材")
	}

	return app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (VersionDTO, error) {
		group := key
		if group == "" {
			group = app.NewID()
		}

		if err := app.ValidateKey(group); err != nil {
			return VersionDTO{}, err
		}

		if _, err := tx.Operator.Query().Where(operator.IDEQ(actor)).ForUpdate().All(ctx); err != nil {
			return VersionDTO{}, err
		}

		if err := lockRecipients(ctx, tx, members); err != nil {
			return VersionDTO{}, err
		}

		previous, err := tx.Task.Query().Where(task.DistributionGroupEQ(group), task.CreatorIDEQ(actor)).Order(ent.Asc(task.FieldQueuePosition)).All(ctx)
		if err != nil {
			return VersionDTO{}, err
		}

		if len(previous) > 0 {
			if len(previous) != len(inputs) {
				return VersionDTO{}, app.Conflict("本次上传已发布，请刷新查看")
			}

			for i, member := range members {
				prior, err := tx.Assignment.Query().Where(assignment.TaskIDEQ(previous[i].ID), assignment.RequestKeyEQ(recipientRequestOwner(members, i)+":assigned:"+group)).Only(ctx)
				if ent.IsNotFound(err) {
					return VersionDTO{}, app.Conflict("这次发布已完成，指派名单已变化，请刷新")
				}

				if err != nil {
					return VersionDTO{}, err
				}

				if err := ValidatePublishingReplay(ctx, tx, member.UserID, prior.PublishingAccounts, member.Accounts); err != nil {
					return VersionDTO{}, err
				}
			}

			existingCount, err := tx.Assignment.Query().Where(assignment.RequestKeyHasSuffix(":assigned:"+group), assignment.ActorIDEQ(actor)).Count(ctx)
			if err != nil {
				return VersionDTO{}, err
			}

			if existingCount != len(members) {
				return VersionDTO{}, app.Conflict("这次发布已完成，指派人数已变化，请刷新")
			}

			version, err := tx.TaskVersion.Query().Where(taskversion.TaskIDEQ(previous[0].ID), taskversion.NumberEQ(1)).Only(ctx)
			if err != nil {
				return VersionDTO{}, err
			}

			code, err := DisplayCode(previous[0].DisplayNumber, previous[0].ProjectCode)
			return versionDTO(version, code), err
		}

		var first VersionDTO
		for position, input := range inputs {
			if strings.TrimSpace(input.Body) == "" {
				return VersionDTO{}, app.Invalid("请填写每条素材的文案")
			}

			version, err := s.createTask(ctx, tx, actor, input, group, position)
			if err != nil {
				return VersionDTO{}, err
			}

			if position == 0 {
				first = version
			}

			if position < len(members) {
				if _, err := s.allocate(ctx, tx, actor, members[position].UserID, version.TaskID, group, enum.SourceAssigned, members[position].Accounts, "", recipientRequestOwner(members, position)); err != nil {
					return VersionDTO{}, err
				}
			}
		}

		return first, nil
	})
}
