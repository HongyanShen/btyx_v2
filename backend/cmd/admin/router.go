package main

import (
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"embed"
	"github.com/shopspring/decimal"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/cmd/admin/operations"
	"baituber.cn/yanxuan/v2/internal/business"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
)

//go:embed templates/*/*.html
var pagesFS embed.FS

//go:embed static
var staticFS embed.FS

type admin struct {
	services      *business.Service
	templates     *template.Template
	catalog       operations.OperatorCatalog
	secureCookies bool
	origin        http.CrossOriginProtection
}

func newAdminRouter(services *business.Service, secureCookies bool) (*gin.Engine, error) {
	assets, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}

	templates, err := template.New("admin").Funcs(template.FuncMap{
		"inc":        func(i int) int { return i + 1 },
		"rewardYuan": rewardYuan,
		"monthRanks": func(b incentive.Board, r incentive.Rules) []struct {
			Title string
			Rows  []incentive.Rank
		} {
			return []struct {
				Title string
				Rows  []incentive.Rank
			}{
				{r.HotName, b.Hot},
				{r.VolumeName, b.Volume},
				{r.QualityName, b.Quality},
			}
		},
		"previousPage":         func(page int) int { return page - 1 },
		"nextPage":             func(page int) int { return page + 1 },
		"creativeDay":          func(t time.Time) string { return t.In(beijing).Format("01-02") },
		"creativeReviewTime":   func(t time.Time) string { return t.In(beijing).Format("01-02 15:04") },
		"creativeTime":         func(t time.Time) string { return t.In(beijing).Format("2006-01-02 15:04") },
		"creativeStatus":       creativeStatus,
		"creativePlatform":     func(p enum.Platform) string { return platformNames[p] },
		"reminderKey":          business.NewID,
		"creativeFen":          func(fen string) string { v, _ := decimal.NewFromString(fen); return v.Shift(-2).StringFixed(2) },
		"distributorLink":      distributorLink,
		"enrollmentLink":       enrollmentLink,
		"reviewLink":           reviewLink,
		"businessLink":         businessLink,
		"laborLinks":           laborLinks,
		"queryEscape":          url.QueryEscape,
		"pageWatermark":        pageWatermark,
		"settlementLink":       settlementLink,
		"marketingOfflineLink": marketingOfflineLink,
		"marketingLink":        marketingLink,
		"textBoundary":         func() template.HTML { return "<!---->" },
		"shortUploadDate":      func(date string) string { return strings.ReplaceAll(date[5:], "-", "/") },
	}).ParseFS(pagesFS, "templates/*/*.html")
	if err != nil {
		return nil, err
	}

	admin := &admin{
		services:      services,
		templates:     templates,
		secureCookies: secureCookies,
	}
	router := httpapi.NewRouter(services.Runtime, enum.AuditPlatformAdmin)
	router.RedirectTrailingSlash = false
	router.Use(admin.securityHeaders())
	router.StaticFS("/assets", http.FS(assets))
	admin.catalog = operations.Register(router, services, admin.apiAuth(), assignablePages(workspacePages))
	router.POST("/api/v1/task-projects", admin.apiAuth(), httpx.JSON(admin.addTaskProject))
	router.GET("/api/v1/navigation/pending", admin.apiAuth(), httpx.Adapt(admin.navigationPending))

	router.GET("/login", admin.loginPage)
	router.POST("/login", admin.login)
	protected := router.Group("", admin.requireSession)
	protected.GET("/", admin.home)
	protected.GET("/profile", admin.profilePage)
	protected.POST("/profile/password", admin.changeProfilePassword)
	protected.POST("/logout", admin.logout)
	protected.GET("/feedback/:id/reply", admin.feedbackDetail)
	protected.POST("/feedback/:id/reply", admin.feedbackReply)
	protected.POST("/ledger/:id/adjust", admin.ledgerAdjust)
	protected.POST("/agreements", admin.agreementPublish)
	protected.POST("/operators", admin.saveOperator)
	protected.POST("/operators/:id", admin.saveOperator)
	protected.POST("/contents", admin.saveContent)
	protected.POST("/contents/:id/tags", admin.saveContent)
	protected.POST("/users/manage/:id/block", admin.saveDistributorBlock)
	protected.POST("/users/manage/:id/accounts", admin.saveDistributorAccount)
	protected.POST("/users/:id/review", admin.saveEnrollment)
	protected.GET("/platform-accounts/:platform/home", admin.accountHome)
	protected.POST("/users/tags", admin.updateEnrollmentTag)
	protected.POST("/users/tags/:id/:action", admin.updateEnrollmentTag)
	protected.POST("/reports/statistics/:id/playback", admin.recordPlayback)
	protected.POST("/creative/appeals/:id/review", admin.decideCreativeAppeal)
	protected.POST("/traffic-appeals/:id/review", admin.decideAppeal)
	protected.POST("/reviews/:id/:action", admin.saveReview)
	protected.POST("/settlements", admin.confirmSettlement)
	protected.POST(distributionSettingsPath+"/rewards", admin.saveRewardPolicy)
	protected.POST(creatorRewardsPath+"/publish", admin.publishCreatorMonth)
	protected.POST(creatorRewardsPath+"/fulfill", admin.fulfillCreatorPrize)
	protected.POST(distributionSettingsPath+"/marketing", admin.saveDispatchControls)
	protected.POST(distributionSettingsPath, admin.saveDistributionSettings)
	protected.POST("/tasks", admin.saveMarketingTask)
	protected.POST("/tasks/:id/:action", admin.saveMarketingTask)
	protected.POST("/tasks/settings", admin.saveMarketingSettings)

	for _, page := range workspacePages {
		protected.GET(page.Path, admin.page(page))
	}

	router.NoRoute(func(ctx *gin.Context) {
		data := adminError{
			Status:  http.StatusNotFound,
			Message: "页面不存在",
		}
		if token := sessionToken(ctx); token != "" {
			principal, err := admin.services.Authenticate(ctx.Request.Context(), token)
			if err == nil && principal.Role == enum.RoleAdmin {
				data.User = principal.Operator.Username
			}
		}

		admin.render(ctx, http.StatusNotFound, "error-document", data)
	})

	return router, nil
}

func (admin *admin) securityHeaders() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Referrer-Policy", "no-referrer")
		ctx.Header("X-Frame-Options", "DENY")
		ctx.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; media-src 'self' blob: https:; connect-src 'self' https:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
		ctx.Header("Cache-Control", "private, no-store")
		ctx.Writer.Header().Add("Vary", "HX-Request, HX-History-Restore-Request, HX-Target")
		ctx.Next()
	}
}

func (admin *admin) apiAuth() gin.HandlerFunc {
	authenticate := httpapi.AuthenticateWithToken(admin.services.IdentityService, enum.RoleAdmin, sessionToken)

	return func(ctx *gin.Context) {
		if !admin.allowAPIRequest(ctx) {
			return
		}

		authenticate(ctx)
	}
}
