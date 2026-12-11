package rewards

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creatorfulfillment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"time"
)

type Delivery struct {
	ID          string
	Mode        string
	UserID      string
	Nickname    string
	Prize       incentive.Prize
	FulfilledAt *time.Time
	OperatorID  string
}

func Deliveries(ctx context.Context, db *ent.Client, month string) ([]Delivery, error) {
	rows, err := db.CreatorFulfillment.Query().Where(creatorfulfillment.MonthEQ(month)).
		Order(ent.Asc(creatorfulfillment.FieldMode, creatorfulfillment.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]Delivery, 0, len(rows))
	for _, row := range rows {
		result = append(result, Delivery{
			ID:          row.ID,
			Mode:        row.Mode,
			UserID:      row.UserID,
			Nickname:    row.Nickname,
			Prize:       row.Prize,
			FulfilledAt: row.FulfilledAt,
			OperatorID:  row.OperatorID,
		})
	}

	return result, nil
}

func Fulfill(ctx context.Context, runtime *app.Runtime, actor, month, id string) error {
	_, err := app.Transaction(ctx, runtime, func(tx *ent.Tx) (bool, error) {
		row, err := tx.CreatorFulfillment.Query().Where(creatorfulfillment.IDEQ(id), creatorfulfillment.MonthEQ(month)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if row.FulfilledAt != nil {
			return true, nil
		}

		err = tx.CreatorFulfillment.UpdateOne(row).SetOperatorID(actor).SetFulfilledAt(runtime.Now()).Exec(ctx)
		if err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditCreatorFulfill, id, row.Month+" "+row.Mode+" "+row.Prize.Label())
	})

	return err
}
