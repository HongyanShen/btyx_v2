package task

import (
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

type TaskInput struct {
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Project   string          `json:"project"`
	ContentID string          `json:"content_id"`
	Files     []string        `json:"files"`
	PriceFen  string          `json:"price_fen"`
	Platforms []enum.Platform `json:"platforms"`
	Tags      []string        `json:"tags"`
	Deadline  string          `json:"deadline"`
}

type VersionDTO struct {
	DistributionGroup string               `json:"distribution_group,omitempty"`
	QueuePosition     int                  `json:"queue_position"`
	TaskCode          string               `json:"task_code"`
	ID                string               `json:"id"`
	TaskID            string               `json:"task_id"`
	Number            int64                `json:"number"`
	CreatorID         string               `json:"creator_id"`
	CreatedAt         time.Time            `json:"created_at"`
	UploadedAt        *time.Time           `json:"uploaded_at,omitempty"`
	MediaTypes        []enum.FileMediaType `json:"media_types,omitempty"`
	Online            bool                 `json:"online"`
	Allocation        *PoolAllocationDTO   `json:"allocation,omitempty"`
	LastExpiry        *PoolExpiryDTO       `json:"last_expiry,omitempty"`
	TaskInput
}

type PoolAllocationDTO struct {
	ID        string                `json:"id"`
	UserID    string                `json:"user_id"`
	Source    enum.AssignmentSource `json:"source"`
	HasLink   bool                  `json:"has_link"`
	Steps     []enum.TaskStep       `json:"steps,omitempty"`
	LinksDone bool                  `json:"links_done"`
	Reviewed  bool                  `json:"reviewed"`
	Settled   bool                  `json:"settled"`
	ExpiresAt *time.Time            `json:"expires_at,omitempty"`
}

type PoolExpiryDTO struct {
	UserID    string                `json:"user_id"`
	Source    enum.AssignmentSource `json:"source"`
	ExpiredAt *time.Time            `json:"expired_at,omitempty"`
}

type TodayAvailabilityDTO struct {
	HomeGroups             []DistributionGroup `json:"home_groups,omitempty"`
	HomeCursor             string              `json:"home_cursor,omitempty"`
	ClaimUnavailableReason string              `json:"claim_unavailable_reason,omitempty"`
	RecommendedGroupID     string              `json:"recommended_group_id,omitempty"`
	RecommendedTitle       string              `json:"recommended_title,omitempty"`
	RecommendedPriceFen    string              `json:"recommended_price_fen,omitempty"`
	NextGroupCursor        string              `json:"next_group_cursor,omitempty"`
	Groups                 []DistributionGroup `json:"groups"`
	NextPlatforms          []enum.Platform     `json:"next_platforms,omitempty"`
	AccountLimit           int                 `json:"account_limit"`
	AccountOptions         []PublishingOption  `json:"account_options,omitempty"`
	AllowMixedClaims       bool                `json:"allow_mixed_claims"`
	ClaimedCreativeToday   bool                `json:"claimed_creative_today"`
	DailyLimit             int                 `json:"daily_limit"`
	CreativeLimit          int                 `json:"creative_limit"`
	CreativeOnline         bool                `json:"creative_online"`
	Used                   int                 `json:"used"`

	HasContent      bool   `json:"has_content"`
	PriceFen        string `json:"price_fen"`
	SettlementLabel string `json:"settlement_label"`
}

type StepDTO struct {
	Key   enum.TaskStep `json:"key"`
	Label string        `json:"label"`
	Done  bool          `json:"done"`
}

type DistributorTaskDTO struct {
	ID          string                `json:"id"`
	Title       string                `json:"title"`
	Status      enum.AssignmentStatus `json:"status"`
	Source      enum.AssignmentSource `json:"source"`
	Unpublished bool                  `json:"unpublished"`
}

type AssignmentDTO struct {
	MemberCancelled        bool                     `json:"member_cancelled,omitempty"`
	AppealDays             int                      `json:"appeal_days,omitempty"`
	SettlementExceptionTip string                   `json:"settlement_exception_tip"`
	PublishingHandles      map[enum.Platform]string `json:"publishing_handles,omitempty"`
	CancelRemaining        *int                     `json:"cancel_remaining,omitempty"`
	CancelWarning          string                   `json:"cancel_warning,omitempty"`
	CanCancel              bool                     `json:"can_cancel"`
	TaskCode               string                   `json:"task_code,omitempty"`
	ID                     string                   `json:"id"`
	UserID                 string                   `json:"user_id"`
	TaskID                 string                   `json:"task_id"`
	VersionID              string                   `json:"version_id"`
	PriceFen               string                   `json:"price_fen"`
	Title                  string                   `json:"title"`
	Body                   string                   `json:"body"`
	Files                  []string                 `json:"files"`
	Platforms              []enum.Platform          `json:"platforms"`
	Status                 enum.AssignmentStatus    `json:"status"`
	Source                 enum.AssignmentSource    `json:"source"`
	SourceID               string                   `json:"source_id"`
	Date                   string                   `json:"date"`
	DueDate                string                   `json:"due_date"`
	ExpiresAt              *time.Time               `json:"expires_at,omitempty"`
	PlaybackDeadline       *time.Time               `json:"playback_deadline,omitempty"`
	PlaybackSettlementAt   *time.Time               `json:"playback_settlement_at,omitempty"`
	SettlementFrequency    enum.SettlementFrequency `json:"settlement_frequency,omitempty"`
	Steps                  []StepDTO                `json:"steps"`
	Submissions            []SubmissionDTO          `json:"submissions"`
}

type SubmissionDTO struct {
	SettlementRejection  string                `json:"settlement_rejection,omitempty"`
	ExceptionAt          *time.Time            `json:"exception_at,omitempty"`
	ViolationFlagged     bool                  `json:"violation_flagged"`
	TrafficLimited       bool                  `json:"traffic_limited"`
	ID                   string                `json:"id"`
	Platform             enum.Platform         `json:"platform"`
	URL                  string                `json:"url"`
	ShareText            string                `json:"share_text,omitempty"`
	Screenshot           string                `json:"screenshot"`
	Status               enum.SubmissionStatus `json:"status"`
	Reason               string                `json:"reason"`
	Revision             int64                 `json:"revision"`
	Settled              bool                  `json:"settled"`
	Visibility           enum.Visibility       `json:"visibility"`
	PublishedOn          string                `json:"published_on,omitempty"`
	SubmittedAt          *time.Time            `json:"submitted_at,omitempty"`
	SettlementEligibleAt *time.Time            `json:"settlement_eligible_at,omitempty"`
}
