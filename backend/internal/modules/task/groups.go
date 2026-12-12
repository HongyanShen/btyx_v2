package task

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/operator"
	"baituber.cn/yanxuan/v2/ent/task"
	"baituber.cn/yanxuan/v2/ent/taskversion"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"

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
	BatchID           string             `json:"batch_id,omitempty"`
	UnavailableReason string             `json:"unavailable_reason,omitempty"`
	TaskCode          string             `json:"task_code,omitempty"`
	ListedAt          time.Time          `json:"listed_at"`
	MediaType         enum.FileMediaType `json:"media_type,omitempty"`
	Redacted          bool               `json:"redacted,omitempty"`
	Body              string             `json:"body,omitempty"`
	PriceFen          string             `json:"price_fen,omitempty"`
	Deadline          string             `json:"deadline,omitempty"`
	Excerpt           string             `json:"excerpt,omitempty"`
	Thumbnails        []GroupThumbnail   `json:"thumbnails,omitempty"`
	ID                string             `json:"id"`
	Title             string             `json:"title"`
	Project           string             `json:"project"`
	Platforms         []enum.Platform    `json:"platforms"`
	Remaining         int                `json:"remaining"`
	Matched           bool               `json:"matched"`
}

const groupPageSize = 10

type GroupQuery struct {
	BatchCards    bool
	BatchID       string
	IncludeHome   bool
	HomeAfter     string
	home          bool
	claimableOnly bool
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

func (s *Service) distributionGroups(ctx context.Context, options []PublishingOption, query GroupQuery, previewAllowed bool, policy MarketingPolicy, cancelled map[string][]publishingUse) ([]DistributionGroup, string, error) {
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

	availablePlatforms := func(rows []PublishingOption) []enum.Platform {
		platforms := make([]enum.Platform, 0, 2)
		for _, option := range rows {
			if option.Remaining > 0 && !slices.Contains(platforms, option.Platform) {
				platforms = append(platforms, option.Platform)
			}
		}

		return platforms
	}

	exceptions := make(map[string][]enum.Platform)
	if query.claimableOnly || query.BatchCards {
		for id, previous := range cancelled {
			exceptions[id] = availablePlatforms(usableOptions(options, previous, nil))
		}
	}

	platformJSON, err := json.Marshal(availablePlatforms(options))
	if err != nil {
		return nil, "", err
	}

	exceptionJSON, err := json.Marshal(exceptions)
	if err != nil {
		return nil, "", err
	}

	const listing = `WITH items AS (
        SELECT coalesce(nullif(t.distribution_group,''),t.id) AS batch, t.id, t.display_number, t.project_code, v.title, v.project, v.platforms, v.tags, v.body, v.files, v.price_fen, v.deadline,
            CASE WHEN $11 THEN greatest(t.created_at,(SELECT max(e.created_at) FROM audit_events e
                WHERE e.reference_id=t.id AND e.action=$12)) ELSE t.created_at END AS created_at,
            NOT EXISTS (SELECT 1 FROM assignments a WHERE a.allocation_key=t.id) AS available,
            EXISTS (SELECT 1 FROM jsonb_each($3::jsonb) account WHERE v.platforms ? account.key
                AND v.tags ?| ARRAY(SELECT jsonb_array_elements_text(account.value))) AS matched
        FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
        WHERE NOT t.deleted AND t.online AND (v.deadline='' OR v.deadline >= $1) AND ($2='' OR t.id=$2) AND ($17='' OR t.distribution_group=$17)
    ), eligibility AS (
        SELECT *, platforms <@ coalesce($15::jsonb -> id,$14::jsonb) AS accounts_ok,
            CASE WHEN $16 THEN batch ELSE id END AS card_id FROM items
    ), cards AS (
        SELECT *, count(*) OVER card AS members, count(*) FILTER (WHERE available) OVER card AS remaining,
            max(created_at) OVER card AS listed_at,
            row_number() OVER (PARTITION BY card_id ORDER BY (available AND accounts_ok) DESC,available DESC,CASE WHEN $16 THEN display_number END ASC,matched DESC,created_at DESC,id DESC) AS representative
        FROM eligibility WINDOW card AS (PARTITION BY card_id)
    ), paged AS (
        SELECT * FROM cards WHERE representative=1 AND ($4 OR ((matched AND NOT $11),listed_at,id) < ($5,$6,$7))
            AND (NOT $13 OR (available AND accounts_ok))
        ORDER BY (matched AND NOT $11) DESC,listed_at DESC,id DESC LIMIT $8
    )
    SELECT id,display_number,coalesce(project_code,''),title,project,platforms,remaining,matched,listed_at,CASE WHEN $16 AND (members>1 OR (batch<>id AND EXISTS(SELECT FROM tasks sibling WHERE sibling.distribution_group=p.batch AND sibling.id<>p.id))) THEN batch ELSE '' END,accounts_ok,
        CASE WHEN NOT $9 THEN '' WHEN $10 THEN body ELSE left(body,1000) END,price_fen,deadline,
        coalesce((SELECT fo.media_type FROM file_objects fo
            WHERE fo.id=p.files->>0 AND fo.status='ready' AND NOT fo.identity_private),''),
        coalesce((SELECT jsonb_agg(to_jsonb(f) ORDER BY f.pos) FROM (
            SELECT fo.id,fo.media_type,fo.bucket,fo.object_key,fo.version_id,fo.storage,asset.pos
            FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(p.files)='array' THEN p.files ELSE '[]'::jsonb END)
                WITH ORDINALITY AS asset(id,pos)
            JOIN file_objects fo ON fo.id=asset.id AND fo.status='ready' AND NOT fo.identity_private
            WHERE $9 ORDER BY asset.pos LIMIT 3
        ) f),'[]'::jsonb)
    FROM paged p ORDER BY (matched AND NOT $11) DESC,listed_at DESC,id DESC`
	var limit *int
	if query.Paged || query.After != "" {
		size := groupPageSize + 1
		limit = &size
	}

	detail := query.ID != "" && query.PreviewFileID == ""
	filterID := query.ID
	collapse := query.BatchCards && (query.home || query.BatchID != "")
	if collapse && query.BatchID != "" {
		filterID = ""
	}

	rows, err := s.DB.QueryContext(ctx, listing, s.Day(), filterID, string(tagJSON), query.After == "", after.Matched, after.Created, after.ID, limit, previewAllowed, detail, query.home, enum.AuditTaskVisibility, query.claimableOnly, string(platformJSON), string(exceptionJSON), collapse, query.BatchID)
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
		var accountsOK bool
		var number int64
		var projectCode string
		var platforms, media []byte
		var body, deadline string
		var versionPrice decimal.Decimal
		if err := rows.Scan(&group.ID, &number, &projectCode, &group.Title, &group.Project, &platforms, &group.Remaining, &group.Matched, &last.Created, &group.BatchID, &accountsOK, &body, &versionPrice, &deadline, &group.MediaType, &media); err != nil {
			return nil, "", err
		}

		if err := json.Unmarshal(platforms, &group.Platforms); err != nil {
			return nil, "", err
		}

		if query.BatchCards && previewAllowed && !accountsOK && coversPlatforms(group.Platforms, options) {
			group.UnavailableReason = "该发布账号不能重领已放弃的素材"
		}

		group.TaskCode, err = DisplayCode(number, projectCode)
		if err != nil {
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
		last.Matched = group.Matched && !query.home
		last.ID = group.ID
		groups = append(groups, group)
	}

	return groups, "", rows.Err()
}

func (s *Service) CreateDistribution(ctx context.Context, actor string, inputs []TaskInput, assignee, key string, choices map[enum.Platform]string) (VersionDTO, error) {
	var members []DistributionRecipient
	if assignee != "" {
		members = []DistributionRecipient{{
			MaterialNumber: 1,
			UserID:         assignee,
			Accounts:       choices,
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

	recipients := make(map[int]int, len(members))
	for i, member := range members {
		if member.MaterialNumber < 1 || member.MaterialNumber > len(inputs) {
			return VersionDTO{}, app.Invalid("请选择本批次中的素材序号")
		}

		if _, exists := recipients[member.MaterialNumber]; exists {
			return VersionDTO{}, app.Invalid("一条素材只能指派给一位分发员")
		}

		recipients[member.MaterialNumber] = i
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
				prior, err := tx.Assignment.Query().Where(assignment.TaskIDEQ(previous[member.MaterialNumber-1].ID), assignment.RequestKeyEQ(recipientRequestOwner(members, i)+":assigned:"+group)).Only(ctx)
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

			if memberIndex, assigned := recipients[position+1]; assigned {
				if _, err := s.allocate(ctx, tx, actor, members[memberIndex].UserID, version.TaskID, group, enum.SourceAssigned, members[memberIndex].Accounts, recipientRequestOwner(members, memberIndex), ""); err != nil {
					return VersionDTO{}, err
				}
			}
		}

		return first, nil
	})
}
