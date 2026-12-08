package main

import (
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestImageBatchKeepsFilesCaptionsAndOrder(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		counts   []string
		captions []string
		valid    bool
	}{
		{"统一文案", []string{"2", "1"}, nil, true},
		{"独立文案", []string{"2", "1"}, []string{"第一条", "第二条"}, true},
		{"空图文位", []string{"3", "0"}, nil, false},
		{"附件多于图文位", []string{"1", "1"}, nil, false},
		{"附件少于图文位", []string{"1", "3"}, nil, false},
		{"每条最多九张", []string{"10"}, nil, false},
		{"文案缺失", []string{"2", "1"}, []string{"第一条", ""}, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			form := url.Values{
				"kind":        {"images"},
				"platform":    {"both"},
				"body":        {"统一文案"},
				"topics":      {"#同批次"},
				"files":       {"图一", "图二", "图三"},
				"image_count": scenario.counts,
			}
			if scenario.captions != nil {
				form.Set("caption_mode", "each")
				form["image_caption"] = scenario.captions
			}

			if scenario.name == "每条最多九张" {
				form["files"] = strings.Fields("1 2 3 4 5 6 7 8 9 10")
			}

			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest("POST", "/tasks/new", strings.NewReader(form.Encode()))
			ctx.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			input, err := marketingFormInput(ctx)
			if err != nil {
				t.Fatal(err)
			}

			items, err := marketingImageItems(ctx, input)
			if !scenario.valid {
				if err == nil {
					t.Fatal("无效图文位未被拒绝")
				}

				return
			}

			if err != nil || len(items) != 2 {
				t.Fatalf("图文拆分失败：%v", err)
			}

			if !slices.Equal(items[0].Files, []string{"图一", "图二"}) || !slices.Equal(items[1].Files, []string{"图三"}) {
				t.Fatal("附件顺序被改变")
			}

			for i, item := range items {
				want := "统一文案"
				if scenario.captions != nil {
					want = scenario.captions[i]
				}

				body := splitMarketingBody(item.Body)
				if body.Text != want || body.Tags != "#同批次" {
					t.Fatalf("第 %d 条图文的文案或 TAG 丢失：%+v", i+1, body)
				}
			}
		})
	}
}
