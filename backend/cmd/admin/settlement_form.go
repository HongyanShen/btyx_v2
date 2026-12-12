package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"net/http"
	"net/url"
)

func settlementFormAmount(raw string) (string, error) {
	if !marketingAmount.MatchString(raw) {
		return "", app.Invalid("金额需以元填写，最多保留两位小数")
	}

	value, err := decimal.NewFromString(raw)
	if err != nil || !value.IsPositive() {
		return "", app.Invalid("金额必须大于零")
	}

	return value.Shift(2).String(), nil
}

func settlementFormDecisions(ctx *gin.Context) ([]settlement.LineDecision, error) {
	decisions := []settlement.LineDecision{}
	for _, id := range ctx.PostFormArray("row") {
		reject := ctx.PostForm("action."+id) == "reject"
		if !reject && ctx.PostForm("credit."+id) != "on" {
			continue
		}

		amount := ""
		if !reject {
			var err error
			amount, err = settlementFormAmount(ctx.PostForm("amount." + id))
			if err != nil {
				return nil, err
			}
		}

		decisions = append(decisions, settlement.LineDecision{
			ID:        id,
			Reject:    reject,
			AmountFen: amount,
			Reason:    ctx.PostForm("reason." + id),
		})
	}

	return decisions, nil
}

func (admin *admin) addManualSettlement(ctx *gin.Context) {
	if !admin.allowPageAction(ctx, settlementsRoute, "GET /users") {
		return
	}

	amount, err := settlementFormAmount(ctx.PostForm("amount"))
	if err == nil {
		err = admin.services.AddManualEntry(ctx.Request.Context(), currentOperator(ctx).ID, settlement.ManualEntry{
			UserID:    ctx.PostForm("user_id"),
			Through:   ctx.PostForm("through"),
			AmountFen: amount,
			Reason:    ctx.PostForm("reason"),
			Key:       ctx.PostForm("key"),
		})
	}

	if err != nil {
		status, message := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, message)
		return
	}

	target := settlementsRoute.Path + "?month=" + url.QueryEscape(ctx.PostForm("through")[:7])
	if partialRequest(ctx) {
		ctx.Header("HX-Redirect", target)
		ctx.Status(http.StatusOK)
		return
	}

	redirect(ctx, target)
}
