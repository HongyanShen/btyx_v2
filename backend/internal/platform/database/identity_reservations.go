package database

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"errors"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/platform/identitykey"
)

func backfillIdentityReservations(ctx context.Context, client *ent.Client, key string) error {
	decoded, err := hex.DecodeString(key)
	if err != nil {
		return err
	}

	block, err := aes.NewCipher(decoded)
	if err != nil {
		return err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	tx, err := client.Tx(ctx)
	if err != nil {
		return err
	}

	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
SELECT user_id, identity_cipher, true AS verified
FROM user_verifications WHERE verified_at IS NOT NULL AND identity_cipher <> ''
UNION ALL
SELECT user_id, identity_cipher, status = 'approved' AS verified FROM user_enrollments
WHERE is_current AND status IN ('pending','approved') AND identity_checked_at IS NOT NULL AND identity_cipher <> ''
ORDER BY verified DESC, user_id`)
	if err != nil {
		return err
	}

	type reservation struct {
		userID    string
		encrypted string
		verified  bool
	}
	var records []reservation
	for rows.Next() {
		var record reservation
		if err := rows.Scan(&record.userID, &record.encrypted, &record.verified); err != nil {
			rows.Close()
			return err
		}

		records = append(records, record)
	}

	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}

	for _, record := range records {
		data, err := base64.RawStdEncoding.DecodeString(record.encrypted)
		if err != nil || len(data) <= gcm.NonceSize() {
			return errors.New("历史实名资料密文无法核验")
		}

		number, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
		if err != nil {
			return errors.New("历史实名资料解密失败")
		}

		if err := identitykey.Reserve(ctx, tx, key, record.userID, string(number), record.verified); err != nil {
			return err
		}
	}

	return tx.Commit()
}
