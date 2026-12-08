package main

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

type platformAccount struct {
	Text string
	URL  string
}

var barePlatformHost = regexp.MustCompile(`(?i)^(?:[\w-]+\.)+[a-z]+/`)
var platformAddress = regexp.MustCompile(`(?i)https?://[^\s<>"'，。！？、）】》]+`)

func playerAccount(value string, platform enum.Platform) platformAccount {
	account := platformAccount{Text: label(value, "—")}
	keyword := strings.TrimPrefix(strings.TrimSpace(value), "@")
	if keyword == "" {
		return account
	}

	if barePlatformHost.MatchString(keyword) {
		keyword = "https://" + keyword
	}

	if shared := okdata.SharedProfileURL(platform, keyword); shared != "" {
		account.URL = shared
		return account
	}

	if input, err := okdata.InputAccount(platform, keyword); err == nil {
		if !strings.HasPrefix(input.ID, okdata.InputAccountPrefix) {
			account.URL = profileURL(platform, input.ID)
		} else {
			account.URL = "/platform-accounts/" + string(platform) + "/home?handle=" + url.QueryEscape(keyword)
		}
	}

	return account
}

func profileURL(platform enum.Platform, id string) string {
	if platform == enum.PlatformXiaohongshu {
		return "https://www.xiaohongshu.com/user/profile/" + url.PathEscape(id)
	}

	return "https://www.douyin.com/user/" + url.PathEscape(id)
}

func storedProfileURL(platform enum.Platform, id string) string {
	input, err := okdata.InputAccount(platform, id)
	if err != nil || input.ID != id || strings.HasPrefix(input.ID, okdata.InputAccountPrefix) {
		return ""
	}

	return profileURL(platform, id)
}

func platformSearchURL(platform enum.Platform, handle string) string {
	if platform == enum.PlatformDouyin {
		return "https://www.douyin.com/search/" + url.PathEscape(handle) + "?type=user"
	}

	return "https://www.xiaohongshu.com/search_result?keyword=" + url.QueryEscape(handle)
}

func (admin *admin) accountHome(ctx *gin.Context) {
	operator := currentOperator(ctx)
	if !(canViewPage(operator, enrollmentsRoute) && canCall(operator, enrollmentsRoute.Endpoint) || canViewPage(operator, distributorsRoute) && canCall(operator, distributorsRoute.Endpoint)) {
		admin.failure(ctx, http.StatusForbidden, "无权查看分发账号")
		return
	}

	platform := enum.Platform(ctx.Param("platform"))
	handle := ctx.Query("handle")
	if !platform.Valid() || !okdata.ValidHandle(handle) {
		admin.failure(ctx, 400, "账号无效")
		return
	}

	row, err := admin.services.Client.DistributionAccount.Query().Where(distributionaccount.PlatformEQ(platform), distributionaccount.HandleEqualFold(handle)).First(ctx.Request.Context())
	if err != nil && !ent.IsNotFound(err) {
		admin.failure(ctx, 500, "读取账号失败")
		return
	}

	destination := ""
	if row != nil {
		destination = storedProfileURL(platform, row.AccountID)
	}

	if destination == "" {
		info, err := admin.services.Accounts.Reader.Account(ctx.Request.Context(), platform, handle)
		if err == nil && info.ID != "" {
			destination = profileURL(platform, info.ID)
		} else {
			destination = platformSearchURL(platform, handle)
		}
	}

	ctx.Header("Referrer-Policy", "no-referrer")
	ctx.Redirect(http.StatusFound, destination)
}

func platformLinks(values []string, fallback string, platform enum.Platform) []platformAccount {
	if len(values) == 0 && fallback != "" {
		values = []string{fallback}
	}

	var links []platformAccount
	for _, value := range values {
		links = append(links, playerAccount(value, platform))
	}

	return links
}
