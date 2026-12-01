package identitykey

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/identityreservation"
)

var ErrPending = errors.New("该身份证已有待审核中的记录")
var ErrVerified = errors.New("该身份证已完成实名")

func Reserve(ctx context.Context, tx *ent.Tx, key, userID, number string, verified bool) error {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("btyx:identity:" + strings.ToUpper(strings.TrimSpace(number))))
	digest := hex.EncodeToString(mac.Sum(nil))
	err := tx.IdentityReservation.Create().SetUserID(userID).SetDocumentKey(digest).SetVerified(verified).
		OnConflictColumns(identityreservation.FieldDocumentKey).Ignore().Exec(ctx)
	if err != nil {
		return err
	}

	row, err := tx.IdentityReservation.Query().Where(identityreservation.DocumentKeyEQ(digest)).ForUpdate().Only(ctx)
	if err != nil {
		return err
	}

	if row.UserID != userID {
		if row.Verified {
			return ErrVerified
		}

		return ErrPending
	}

	if verified && !row.Verified {
		return tx.IdentityReservation.UpdateOne(row).SetVerified(true).Exec(ctx)
	}

	return nil
}
