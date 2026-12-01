package identity

import (
	"context"
	"errors"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/identitykey"
)

func ReserveDocument(ctx context.Context, tx *ent.Tx, runtime *app.Runtime, userID string, document Document, verified bool) error {
	number := runtime.Decrypt(document.IdentityCipher)
	if number == "" {
		return app.Invalid("无法核对实名资料，请重新提交")
	}

	err := identitykey.Reserve(ctx, tx, runtime.Config.EncryptionKey, userID, number, verified)
	if errors.Is(err, identitykey.ErrPending) || errors.Is(err, identitykey.ErrVerified) {
		return app.Conflict(err.Error())
	}

	return err
}
