package creative

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"time"
)

type Tier struct {
	UpperLikes int    `json:"upper_likes,omitempty"`
	Likes      int    `json:"likes"`
	RewardFen  string `json:"reward_fen"`
}

type TaskInput struct {
	Project          string                  `json:"project"`
	ClaimLimit       int                     `json:"claim_limit"`
	MaterialURL      string                  `json:"material_url,omitempty"`
	MaterialPassword string                  `json:"material_password,omitempty"`
	RewardMode       enum.CreativeRewardMode `json:"reward_mode,omitempty"`
	Difficulty       enum.CreativeDifficulty `json:"difficulty,omitempty"`
	Ideas            string                  `json:"ideas,omitempty"`
	Restrictions     string                  `json:"restrictions,omitempty"`
	MaterialNote     string                  `json:"material_note,omitempty"`
	RewardUntil      *time.Time              `json:"reward_until,omitempty"`
	Title            string                  `json:"title"`
	Requirements     string                  `json:"requirements"`
	CopyText         string                  `json:"copy_text"`
	Topics           string                  `json:"topics"`
	Files            []string                `json:"files"`
	Platforms        []enum.Platform         `json:"platforms"`
	MediaType        enum.FileMediaType      `json:"media_type"`
	CreationFen      string                  `json:"creation_fen"`
	CombinedLikes    bool                    `json:"combined_likes"`
	PublishDays      int                     `json:"publish_days"`
	StartsAt         time.Time               `json:"starts_at"`
	EndsAt           time.Time               `json:"ends_at"`
	RewardAt         time.Time               `json:"reward_at"`
	Tiers            []Tier                  `json:"tiers"`
}

type TaskDTO struct {
	ListedAt       time.Time               `json:"listed_at"`
	AccountOptions []task.PublishingOption `json:"account_options,omitempty"`
	Redacted       bool                    `json:"redacted,omitempty"`
	Claimed        int                     `json:"claimed"`
	TaskInput
	TaskCode   string `json:"task_code"`
	ID         string `json:"id"`
	Online     bool   `json:"online"`
	PublishFen string `json:"publish_fen"`
}

type PublishedLink struct {
	Revision int           `json:"revision,omitempty"`
	Platform enum.Platform `json:"platform"`
	URL      string        `json:"url"`
}

type Link struct {
	ReviewStatus    enum.SubmissionStatus `json:"review_status"`
	ReviewReason    string                `json:"review_reason,omitempty"`
	CheckedAt       *time.Time            `json:"checked_at,omitempty"`
	Handle          string                `json:"handle,omitempty"`
	ID              string                `json:"id"`
	Visibility      enum.Visibility       `json:"visibility"`
	ExceptionAt     *time.Time            `json:"exception_at,omitempty"`
	AuthorAccountID string                `json:"author_account_id,omitempty"`
	PublishedLink
	Likes *int `json:"likes"`
}

type PlatformLikes struct {
	Platform enum.Platform `json:"platform"`
	Likes    *int          `json:"likes"`
}

type AwardInput struct {
	Links []PlatformLikes `json:"links"`
}

type Earning struct {
	Rejection   string    `json:"settlement_rejection,omitempty"`
	LikesReward bool      `json:"likes_reward"`
	AmountFen   string    `json:"amount_fen"`
	EligibleAt  time.Time `json:"eligible_at"`
	BatchID     string    `json:"batch_id"`
}

type WorkDTO struct {
	publishingAccounts map[enum.Platform]string
	PublishingHandles  map[enum.Platform]string `json:"publishing_handles,omitempty"`
	CancelRemaining    *int                     `json:"cancel_remaining,omitempty"`
	CancelWarning      string                   `json:"cancel_warning,omitempty"`
	CanCancel          bool                     `json:"can_cancel"`
	ID                 string                   `json:"id"`
	UserID             string                   `json:"user_id"`
	Task               TaskDTO                  `json:"task"`
	Status             enum.CreativeWorkStatus  `json:"status"`
	Revision           int                      `json:"revision"`
	CopyText           string                   `json:"copy_text"`
	Files              []string                 `json:"files"`
	Reason             string                   `json:"reason"`
	Links              []Link                   `json:"links"`
	Earnings           []Earning                `json:"earnings"`
	BusinessDate       string                   `json:"business_date"`
}

type SubmitInput struct {
	Revision int      `json:"revision"`
	CopyText string   `json:"copy_text"`
	Files    []string `json:"files"`
}

type ReviewInput struct {
	Platform enum.Platform `json:"platform,omitempty"`
	Revision int           `json:"revision"`
	Approve  bool          `json:"approve"`
	Reason   string        `json:"reason"`
}

type LinksInput struct {
	Links []PublishedLink `json:"links"`
}

type Catalog struct {
	AccountOptions           []task.PublishingOption `json:"account_options"`
	AppealDays               int                     `json:"appeal_days"`
	SettlementExceptionTip   string                  `json:"settlement_exception_tip"`
	AllowMixedClaims         bool                    `json:"allow_mixed_claims"`
	ClaimedDistributionToday bool                    `json:"claimed_distribution_today"`
	Tasks                    []TaskDTO               `json:"tasks"`
	Mine                     []WorkDTO               `json:"mine"`
	Online                   bool                    `json:"online"`
	Limit                    int                     `json:"limit"`
	Used                     int                     `json:"used"`
}
