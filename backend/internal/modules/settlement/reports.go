package settlement

import (
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"strconv"
	"strings"
	"time"
)

type PlaybackEvidence struct {
	ID         string `json:"id"`
	Screenshot string `json:"screenshot"`
}

type Publication struct {
	RowSpan          int
	nickname         string
	Dates            []string
	Account          string
	Project          string
	Code             string
	Title            string
	Kind             string
	Publisher        string
	Platform         string
	Format           string
	URL              string
	Plays            string
	Likes            string
	Comments         string
	Favorites        string
	Source           string
	EngagementReview bool
	PlaybackReview   bool
	Evidence         PlaybackEvidence
}

type PublicationTotals struct {
	Works              int
	Platforms          int
	AwaitingScreenshot int
	Douyin             int64
	Xiaohongshu        int64
	Likes              int64
	Comments           int64
	Favorites          int64
}

type WeeklyReport struct {
	laborEntries []laborEntry
	Publications []Publication     `json:"-"`
	Metrics      PublicationTotals `json:"-"`
	Overview     string            `json:"overview,omitempty"`
	Title        string            `json:"title"`
	Start        string            `json:"start"`
	End          string            `json:"end"`
	Headers      []string          `json:"headers"`
	Rows         [][]string        `json:"rows"`
	Total        string            `json:"total,omitempty"`
}

func reportWeek(date string, now time.Time) (time.Time, time.Time, error) {
	now = app.BeijingTime(now)
	if date != "" {
		day, err := time.ParseInLocation(time.DateOnly, date, now.Location())
		if err != nil {
			return time.Time{}, time.Time{}, app.Invalid("请选择有效的周内日期")
		}

		now = day
	}

	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(int(now.Weekday())+6)%7)
	return start, start.AddDate(0, 0, 7), nil
}

type laborEntry struct {
	member, project, code, name, document, phone, day, kind, posting, work string
	links                                                                  []laborPublication
	amount                                                                 decimal.Decimal
}

type laborPublication struct {
	Day string `json:"day"`
	URL string `json:"url"`
}

const laborQuery = `
WITH fees AS (
 SELECT a.user_id,v.project,t.project_code,a.id AS work,COALESCE(s.published_at,s.created_at) AS published,
 json_build_array(json_build_object('url',s.url,'day',to_char(COALESCE(s.published_at,s.created_at) AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'))) AS links,
 '分发费' AS kind,COALESCE(l.amount_fen,a.price_fen) AS amount,(s.settlement_id <> '') AS credited,s.id
 FROM submissions s JOIN assignments a ON a.id=s.assignment_id JOIN task_versions v ON v.id=a.version_id
 LEFT JOIN tasks t ON t.id=a.task_id AND NOT t.deleted LEFT JOIN settlement_lines l ON l.submission_id=s.id
 WHERE s.settlement_rejection='' AND s.eligible_date >= $1 AND s.eligible_date < $2 AND
 (l.id IS NOT NULL OR (s.status IN ('approved','waived') AND s.screenshot<>'' AND s.visibility IN ('visible','manual_verified')))
 UNION ALL
 SELECT e.user_id,t.project,t.project_code,w.id,
 COALESCE((SELECT min(COALESCE(link.published_at,link.created_at)) FROM creative_links link WHERE link.work_id=w.id),w.created_at),
 (SELECT json_agg(json_build_object('url',url,'day',to_char(COALESCE(published_at,created_at) AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD')) ORDER BY platform)
  FROM creative_links WHERE work_id=w.id),
 CASE WHEN e.likes_reward THEN '点赞奖励' ELSE '创作费' END,e.amount_fen,(e.batch_id<>''),e.id
 FROM creative_earnings e JOIN creative_works w ON w.id=e.work_id JOIN creative_tasks t ON t.id=w.task_id
 WHERE (e.batch_id<>'' OR NOT EXISTS (SELECT 1 FROM creative_links ck WHERE ck.work_id=e.work_id AND ck.visibility IN ('unknown','unavailable'))) AND e.eligible_at >= $3 AND e.eligible_at < $4 AND e.amount_fen>0 AND e.settlement_rejection=''
)
SELECT f.user_id,f.project,COALESCE(f.project_code,''),f.work,f.published,COALESCE(f.links,'[]'::json),f.kind,f.amount,f.credited,
 COALESCE(v.name_cipher,''),COALESCE(v.identity_cipher,''),COALESCE(NULLIF(en.contact_phone_cipher,''),v.contact_phone_cipher,''),COALESCE(en.contact_phone_cipher,'')
FROM fees f LEFT JOIN user_verifications v ON v.user_id=f.user_id AND v.verified_at IS NOT NULL
LEFT JOIN user_enrollments en ON en.user_id=f.user_id AND en.is_current AND en.status='approved'
WHERE ($5='' OR f.project ILIKE '%' || $5 || '%' OR f.project_code ILIKE '%' || $5 || '%')
ORDER BY f.project,f.project_code,f.user_id,f.published,f.kind,f.id`

func (s *Service) LaborReport(ctx context.Context, date, filter string, includePrivate bool) (WeeklyReport, error) {
	start, end, err := reportWeek(date, s.Now())
	if err != nil {
		return WeeklyReport{}, err
	}

	rows, err := s.DB.QueryContext(ctx, laborQuery, start.Format(time.DateOnly), end.Format(time.DateOnly), start, end, strings.TrimSpace(filter))
	if err != nil {
		return WeeklyReport{}, err
	}

	defer rows.Close()
	var fees []laborEntry
	for rows.Next() {
		var fee laborEntry
		var published time.Time
		var credited bool
		var name, document, phone, enrollmentPhone string
		var links []byte
		if err := rows.Scan(&fee.member, &fee.project, &fee.code, &fee.work, &published, &links, &fee.kind, &fee.amount, &credited, &name, &document, &phone, &enrollmentPhone); err != nil {
			return WeeklyReport{}, err
		}

		if err := json.Unmarshal(links, &fee.links); err != nil {
			return WeeklyReport{}, err
		}

		fee.day = app.BusinessDay(published)
		fee.name = s.Decrypt(name)
		fee.document = s.Decrypt(document)
		fee.phone = s.Decrypt(phone)
		if !includePrivate {
			fee.phone = s.Decrypt(enrollmentPhone)
		}

		fee.posting = "待入账"
		if credited {
			fee.posting = "已入账"
		}

		fees = append(fees, fee)
	}

	if err := rows.Err(); err != nil {
		return WeeklyReport{}, err
	}

	return laborTable(fees, start.Format(time.DateOnly), end.AddDate(0, 0, -1).Format(time.DateOnly)), nil
}

func laborTable(entries []laborEntry, startDate, endDate string) WeeklyReport {
	if entries == nil {
		entries = []laborEntry{}
	}

	report := WeeklyReport{
		laborEntries: entries,
		Start:        startDate,
		End:          endDate,
		Title:        "每周应付劳务报表",
		Headers:      []string{"项目", "艺人", "任务编号", "姓名", "身份证号", "联系电话", "分发费（元）", "创作费（元）", "点赞奖励（元）", "任务条数", "应付合计（元）"},
		Rows:         [][]string{},
	}
	type group struct {
		entries []laborEntry
		amounts map[string]decimal.Decimal
		works   map[string]bool
	}
	groups := map[[2]string]*group{}
	var order [][2]string
	maxEntries := 0
	total := decimal.Zero
	for _, fee := range entries {
		key := [2]string{fee.member, fee.code}
		g := groups[key]
		if g == nil {
			g = &group{
				amounts: map[string]decimal.Decimal{},
				works:   map[string]bool{},
			}
			groups[key] = g
			order = append(order, key)
		}

		g.entries = append(g.entries, fee)
		g.works[fee.work] = true
		g.amounts[fee.kind] = g.amounts[fee.kind].Add(fee.amount)
		total = total.Add(fee.amount)
		maxEntries = max(maxEntries, len(g.entries))
	}

	for i := 1; i <= maxEntries; i++ {
		suffix := strconv.Itoa(i)
		for _, col := range []string{"时间", "链接", "费用类型", "金额（元）", "入账状态"} {
			report.Headers = append(report.Headers, col+suffix)
		}
	}

	for _, key := range order {
		g := groups[key]
		f := g.entries[0]
		d, c, l := g.amounts["分发费"], g.amounts["创作费"], g.amounts["点赞奖励"]
		row := []string{f.project, f.project, f.code, f.name, f.document, f.phone, d.Shift(-2).StringFixed(2), c.Shift(-2).StringFixed(2), l.Shift(-2).StringFixed(2), strconv.Itoa(len(g.works)), d.Add(c).Add(l).Shift(-2).StringFixed(2)}
		for _, entry := range g.entries {
			var urls []string
			for _, link := range entry.links {
				urls = append(urls, link.URL)
			}

			row = append(row, entry.day, strings.Join(urls, "\n"), entry.kind, entry.amount.Shift(-2).StringFixed(2), entry.posting)
		}

		report.Rows = append(report.Rows, row)
	}

	report.Total = total.Shift(-2).StringFixed(2)
	return report
}

const statisticsQuery = `
WITH posts AS (
 SELECT COALESCE(NULLIF(v.project,''),'未填写项目') AS project,t.project_code,t.display_number,a.task_id,v.title,'分发任务' AS kind, s.platform,s.url,s.observed_likes,s.observed_comments,s.observed_favorites,
 s.playback_count,COALESCE(s.published_at,s.created_at) AS published,s.author_account_id,s.screenshot,s.id,a.id AS work, u.nickname, a.user_id, fo.media_type, a.publishing_handles->>s.platform AS account_handle
 FROM submissions s JOIN assignments a ON a.id=s.assignment_id JOIN task_versions v ON v.id=a.version_id
 JOIN users u ON u.id=a.user_id LEFT JOIN file_objects fo ON fo.id=(v.files->>0)
 LEFT JOIN tasks t ON t.id=a.task_id AND NOT t.deleted WHERE NOT a.member_cancelled
 UNION ALL
 SELECT COALESCE(NULLIF(t.project,''),'未填写项目'),t.project_code,t.display_number,t.id,t.title,'创作任务',l.platform,l.url,l.observed_likes,l.observed_comments,l.observed_favorites,
 l.playback_count,COALESCE(l.published_at,l.created_at),l.author_account_id,l.screenshot,l.id,w.id,u.nickname,w.user_id,t.media_type,w.publishing_handles->>l.platform
 FROM creative_links l JOIN creative_works w ON w.id=l.work_id JOIN creative_tasks t ON t.id=w.task_id JOIN users u ON u.id=w.user_id WHERE w.status<>'cancelled'
)
SELECT project,COALESCE(project_code,''),COALESCE(display_number,0),title,kind,platform,url,observed_likes,observed_comments,observed_favorites,playback_count,published,
 COALESCE(author_account_id,'')<>'',screenshot,posts.id,work,posts.nickname,COALESCE(media_type,''),COALESCE(v.name_cipher,''),COALESCE(NULLIF(account_handle,''),'—'),COALESCE(en.contact_phone_cipher,''),
 COALESCE((SELECT m.state='review' FROM publication_metric_calls m WHERE m.publication_id=posts.id AND NOT m.views
 AND m.link_digest=encode(sha256(convert_to(posts.url,'UTF8')),'hex') ORDER BY m.created_at DESC LIMIT 1),false),
 COALESCE((SELECT m.state='review' FROM publication_metric_calls m WHERE m.publication_id=posts.id AND m.views
 AND m.link_digest=encode(sha256(convert_to(posts.url,'UTF8')),'hex') ORDER BY m.created_at DESC LIMIT 1),false)
FROM posts LEFT JOIN user_verifications v ON v.user_id=posts.user_id
 AND (v.verified_at IS NOT NULL OR EXISTS (SELECT 1 FROM user_enrollments e WHERE e.user_id=posts.user_id AND e.is_current AND e.status='approved'))
LEFT JOIN user_enrollments en ON en.user_id=posts.user_id AND en.is_current
WHERE published >= $1 AND published < $2 AND ($3='' OR project=$3 OR project_code=$3)
AND ($4='' OR project=$4) AND ($5='' OR COALESCE(NULLIF(project_code,''),task_id)=$5)
ORDER BY project, min(published) OVER (PARTITION BY kind,work), kind,work,published,platform,posts.id`

func (s *Service) StatisticsReport(ctx context.Context, date, filter string) (WeeklyReport, error) {
	start, end, err := reportWeek(date, s.Now())
	if err != nil {
		return WeeklyReport{}, err
	}

	return s.statisticsBetween(ctx, start, end, StatisticsFilter{Legacy: filter})
}

type StatisticsFilter struct {
	Project string
	Task    string
	Legacy  string
}

func (s *Service) StatisticsRange(ctx context.Context, startDate, endDate string, filter StatisticsFilter) (WeeklyReport, error) {
	if endDate == "" {
		start, end, err := reportWeek(startDate, s.Now())
		if err != nil {
			return WeeklyReport{}, err
		}

		return s.statisticsBetween(ctx, start, end, filter)
	}

	location := app.BeijingTime(s.Now()).Location()
	start, err := time.ParseInLocation(time.DateOnly, startDate, location)
	if err != nil {
		return WeeklyReport{}, app.Invalid("请选择有效的开始日期")
	}

	end, err := time.ParseInLocation(time.DateOnly, endDate, location)
	if err != nil || end.Before(start) {
		return WeeklyReport{}, app.Invalid("结束日期须等于或晚于开始日期")
	}

	return s.statisticsBetween(ctx, start, end.AddDate(0, 0, 1), filter)
}

type StatisticsOption struct {
	Project string
	Code    string
	Value   string
	Title   string
}

func (s *Service) StatisticsOptions(ctx context.Context) ([]StatisticsOption, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT ON (project, task_id) project, task_id, code, display_number, title FROM (
        SELECT COALESCE(NULLIF(v.project,''),'未填写项目') AS project, t.id AS task_id,
               COALESCE(t.project_code,'') AS code, t.display_number, v.title, v.number AS version
        FROM task_versions v JOIN tasks t ON t.id=v.task_id WHERE NOT t.deleted
        UNION ALL SELECT COALESCE(NULLIF(project,''),'未填写项目'), id, COALESCE(project_code,''), display_number, title, 1 FROM creative_tasks
    ) options ORDER BY project, task_id, version DESC`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()
	var options []StatisticsOption
	for rows.Next() {
		var option StatisticsOption
		var number int64
		if err := rows.Scan(&option.Project, &option.Value, &option.Code, &number, &option.Title); err != nil {
			return nil, err
		}

		if option.Code != "" {
			option.Value = option.Code
		} else {
			option.Code, err = task.DisplayCode(number, "")
			if err != nil {
				return nil, err
			}
		}

		options = append(options, option)
	}

	return options, rows.Err()
}

func (s *Service) statisticsBetween(ctx context.Context, start, end time.Time, filter StatisticsFilter) (WeeklyReport, error) {
	rows, err := s.DB.QueryContext(ctx, statisticsQuery, start, end, filter.Legacy, filter.Project, filter.Task)
	if err != nil {
		return WeeklyReport{}, err
	}

	defer rows.Close()
	report := WeeklyReport{
		Title:   "数据统计",
		Start:   start.Format(time.DateOnly),
		End:     end.AddDate(0, 0, -1).Format(time.DateOnly),
		Headers: []string{"项目 / 艺人", "任务编号", "任务", "任务类型", "发布人", "发布平台", "发布形式", "发布日期", "作品链接", "点赞", "评论", "收藏", "播放量", "公开数据来源", "播放量来源"},
		Rows:    [][]string{},
	}
	var previousWork, previousKind string
	groupStart := 0
	totals := &report.Metrics
	for rows.Next() {
		var project, code, title, kind, platform, link string
		var number int64
		var likes, comments, favorites, plays sql.NullInt64
		var published time.Time
		var verified, engagementReview, playbackReview bool
		var shot, id, work, nickname, media, nameCipher, account, phoneCipher string
		if err := rows.Scan(&project, &code, &number, &title, &kind, &platform, &link, &likes, &comments, &favorites, &plays, &published, &verified, &shot, &id, &work, &nickname, &media, &nameCipher, &account, &phoneCipher, &engagementReview, &playbackReview); err != nil {
			return WeeklyReport{}, err
		}

		if code == "" && number > 0 {
			code, err = task.DisplayCode(number, "")
			if err != nil {
				return WeeklyReport{}, err
			}
		}

		name := map[string]string{
			"dy":  "抖音",
			"xhs": "小红书",
		}[platform]
		source := "历史提交"
		if verified || likes.Valid || comments.Valid || favorites.Valid {
			source = "OKData"
		}

		playSource := "—"
		if plays.Valid {
			playSource = "OKData"
		}

		form := "—"
		if strings.HasPrefix(media, "image/") {
			form = "图文"
		} else if strings.HasPrefix(media, "video/") {
			form = "视频"
		}

		if work != previousWork || kind != previousKind {
			groupStart = len(report.Publications)
			previousWork = work
			previousKind = kind
			totals.Works++
		}

		publisher := cmp.Or(s.Decrypt(nameCipher), "—") + " · " + cmp.Or(s.Decrypt(phoneCipher), "—")

		totals.Likes += likes.Int64
		totals.Comments += comments.Int64
		totals.Favorites += favorites.Int64

		if platform == "xhs" {
			plays = sql.NullInt64{}
		}

		if platform == "dy" {
			totals.Douyin += plays.Int64
		} else {
			totals.Xiaohongshu += plays.Int64
		}

		evidence := PlaybackEvidence{Screenshot: shot}
		if kind == "分发任务" {
			evidence.ID = id
		}

		if shot == "" && !plays.Valid {
			totals.AwaitingScreenshot++
		}

		report.Publications = append(report.Publications, Publication{
			Account:          account,
			Project:          project,
			Code:             code,
			Title:            title,
			Kind:             kind,
			Publisher:        publisher,
			nickname:         nickname,
			Platform:         name,
			Format:           form,
			URL:              link,
			Plays:            countText(plays),
			Likes:            countText(likes),
			Comments:         countText(comments),
			Favorites:        countText(favorites),
			Source:           playSource,
			Evidence:         evidence,
			EngagementReview: engagementReview,
			PlaybackReview:   playbackReview,
		})
		group := &report.Publications[groupStart]
		group.RowSpan++
		date := app.BusinessDay(published)
		if len(group.Dates) == 0 || group.Dates[len(group.Dates)-1] != date {
			group.Dates = append(group.Dates, date)
		}

		report.Rows = append(report.Rows, []string{project, code, title, kind, publisher, name, form, date, link, countText(likes), countText(comments), countText(favorites), countText(plays), source, playSource})
	}

	totals.Platforms = len(report.Rows)
	report.Overview = fmt.Sprintf("发布 %d 条 · 平台记录 %d 条 · 抖音播放 %d · 小红书浏览 — · 点赞 %d · 评论 %d · 收藏 %d", totals.Works, len(report.Rows), totals.Douyin, totals.Likes, totals.Comments, totals.Favorites)
	return report, rows.Err()
}

func countText(n sql.NullInt64) string {
	if !n.Valid {
		return "—"
	}

	return strconv.FormatInt(n.Int64, 10)
}
