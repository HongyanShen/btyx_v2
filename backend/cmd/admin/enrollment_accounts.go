package main

import (
	"context"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
)

func (admin *admin) distributionAccountsByUser(ctx context.Context, users []identity.UserDTO) (map[string][]*ent.DistributionAccount, error) {
	if len(users) == 0 {
		return nil, nil
	}

	userIDs := make([]string, 0, len(users))
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
	}

	accounts, err := admin.services.Client.DistributionAccount.Query().
		Where(distributionaccount.UserIDIn(userIDs...)).
		Order(ent.Asc(distributionaccount.FieldCreatedAt, distributionaccount.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	byUser := make(map[string][]*ent.DistributionAccount)
	for _, account := range accounts {
		byUser[account.UserID] = append(byUser[account.UserID], account)
	}

	return byUser, nil
}

func (row *enrollmentView) setAccountGroups(accounts []*ent.DistributionAccount, names map[string]string, includeAdded bool) {
	var selected []*ent.DistributionAccount
	for _, account := range accounts {
		added := includeAdded && row.Status == enum.EnrollmentApproved && account.EnrollmentID == ""
		if account.EnrollmentID == row.EnrollmentID || added {
			selected = append(selected, account)
		}
	}

	row.buildPlatformAccounts(selected, names, true)
}

func (row *distributorView) setPlatformAccounts(accounts []*ent.DistributionAccount, names map[string]string) {
	row.buildPlatformAccounts(accounts, names, false)
}

func (row *distributorView) buildPlatformAccounts(accounts []*ent.DistributionAccount, names map[string]string, historical bool) {
	row.AccountGroups = nil
	row.UnassignedTagLabels = nil
	assigned := make(map[string]bool)
	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		group := applicantAccountGroup{Platform: platform}
		fallback := row.UserDTO.Douyin
		if platform == enum.PlatformXiaohongshu {
			fallback = row.UserDTO.XHS
		}

		snapshots := platformLinks(row.PlatformAccounts[platform], fallback, platform)
		linked := 0
		seen := make(map[string]bool)
		for _, account := range accounts {
			if account.Platform != platform {
				continue
			}

			if account.EnrollmentID == row.EnrollmentID {
				linked++
			}

			link := playerAccount(label(account.Handle, account.Nickname), platform)
			for _, snapshot := range snapshots {
				if strings.EqualFold(snapshot.Text, account.Handle) || snapshot.URL == profileURL(platform, account.AccountID) {
					link = snapshot
					seen[snapshot.Text] = true
				}
			}

			if direct := storedProfileURL(platform, account.AccountID); direct != "" && !strings.HasPrefix(link.URL, "https://") {
				link.URL = direct
			}

			item := applicantAccount{
				ID:      account.ID,
				Link:    link,
				TagKeys: account.Tags,
			}
			for _, key := range account.Tags {
				item.TagLabels = append(item.TagLabels, label(names[key], key))
				assigned[key] = true
			}

			group.Rows = append(group.Rows, item)
		}

		if historical && linked < len(snapshots) {
			for _, snapshot := range snapshots {
				if !seen[snapshot.Text] {
					group.Rows = append(group.Rows, applicantAccount{Link: snapshot})
				}
			}
		}

		row.AccountGroups = append(row.AccountGroups, group)
	}

	for _, key := range row.Tags {
		if !assigned[key] {
			row.UnassignedTagLabels = append(row.UnassignedTagLabels, label(names[key], key))
		}
	}
}
