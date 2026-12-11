package invitecode

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/platform/shortcode"
)

func candidate() (string, error) {
	for {
		var seed [8]byte
		if _, err := rand.Read(seed[:]); err != nil {
			return "", err
		}

		encoded, err := shortcode.Encode(binary.BigEndian.Uint64(seed[:]))
		if err != nil {
			return "", err
		}

		// Sqids specifies a minimum length. Reserve exactly four characters in the database.
		code := encoded[:4]
		if strings.ContainsAny(code, "0123456789") &&
			strings.ContainsAny(code, "abcdefghijklmnopqrstuvwxyz") &&
			strings.ContainsAny(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			return code, nil
		}
	}
}

func Ensure(ctx context.Context, db *ent.Client, owner string) (string, error) {
	stored, err := db.UserInviteCode.Get(ctx, owner)
	if err == nil {
		return stored.Code, nil
	}

	if !ent.IsNotFound(err) {
		return "", err
	}

	for range 128 {
		code, err := candidate()
		if err != nil {
			return "", err
		}

		err = db.UserInviteCode.Create().
			SetID(owner).
			SetCode(code).
			OnConflict().
			DoNothing().
			Exec(ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}

		// Both a competing request for this owner and a collision with another owner are possible.
		stored, err := db.UserInviteCode.Get(ctx, owner)
		if err == nil {
			return stored.Code, nil
		}

		if !ent.IsNotFound(err) {
			return "", err
		}
	}

	return "", errors.New("四位邀请码分配失败")
}
