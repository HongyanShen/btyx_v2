package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"context"
)

func creatorIdentity(user identity.UserDTO) string {
	return label(user.CreatorName, "—") + " · " + label(user.CreatorPhone, "—")
}

func (admin *admin) creatorIdentities(ctx context.Context, ids []string) (map[string]string, error) {
	result := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return result, nil
	}

	users, err := admin.services.UsersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for _, u := range users {
		result[u.ID] = creatorIdentity(u)
	}

	return result, nil
}
