package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Secrets the host folds into the environment at launch; the page and the
// model never see them.
const (
	secretUser      = "REASONIX_SECRET_TAPD_API_USER"
	secretPassword  = "REASONIX_SECRET_TAPD_API_PASSWORD"
	secretWorkspace = "REASONIX_SECRET_TAPD_WORKSPACE_ID"
)

const (
	defaultBase = "https://api.tapd.cn"
	maxLimit    = 200
)

// story is one TAPD story as the page and the model both see it.
type story struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	StatusLabel string `json:"statusLabel,omitempty"`
	Owner       string `json:"owner,omitempty"`
	Priority    string `json:"priority,omitempty"`
	IterationID string `json:"iterationId,omitempty"`
	Modified    string `json:"modified,omitempty"`
	Summary     string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
}

// listArgs is what tapd_query_stories and tapd.stories accept.
type listArgs struct {
	Keyword     string `json:"keyword"`
	Status      string `json:"status"`
	Owner       string `json:"owner"`
	IterationID string `json:"iterationId"`
	Limit       int    `json:"limit"`
	Page        int    `json:"page"`
}

type listResult struct {
	Source      string  `json:"source"`
	WorkspaceID string  `json:"workspaceId,omitempty"`
	Total       int     `json:"total"`
	Page        int     `json:"page"`
	Stories     []story `json:"stories"`
}

// client is a read-only TAPD client: every call is a GET with the workspace
// attached and the API account in a Basic header.
type client struct {
	base, workspace, user, password string
	http                            *http.Client
}

func clientFromEnv() *client {
	user, password, workspace := os.Getenv(secretUser), os.Getenv(secretPassword), os.Getenv(secretWorkspace)
	if user == "" || password == "" || workspace == "" {
		return nil
	}
	return &client{base: defaultBase, workspace: workspace, user: user, password: password, http: &http.Client{Timeout: 20 * time.Second}}
}

func (c *client) configured() bool { return c != nil }

func (c *client) get(ctx context.Context, path string, params url.Values, out any, info any) error {
	query := url.Values{"workspace_id": {c.workspace}}
	for key, values := range params {
		query[key] = values
	}
	address := c.base + path + "?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.user, c.password)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body := readBody(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tapd: %s answered %d: %s", path, resp.StatusCode, truncate(strings.TrimSpace(body), 200))
	}
	var envelope struct {
		Status int
		Info   json.RawMessage
		Data   json.RawMessage
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		return fmt.Errorf("tapd: %s returned a body that is not JSON: %s", path, truncate(strings.TrimSpace(body), 200))
	}
	if envelope.Status != 1 {
		return fmt.Errorf("tapd: %s refused the request: %s", path, strings.Trim(string(envelope.Info), `"`))
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("tapd: %s returned rows in an unexpected shape: %w", path, err)
		}
	}
	if info != nil {
		_ = json.Unmarshal(envelope.Info, info)
	}
	return nil
}

func (c *client) stories(ctx context.Context, in listArgs) (listResult, error) {
	params := url.Values{"limit": {strconv.Itoa(in.limit())}, "page": {strconv.Itoa(in.page())}, "with_v_status": {"1"}}
	for key, value := range map[string]string{
		"name": in.Keyword, "status": in.Status, "owner": in.Owner, "iteration_id": in.IterationID,
	} {
		if value != "" {
			params.Set(key, value)
		}
	}
	var rows []struct {
		Story map[string]string
	}
	info := struct{ Total int }{}
	if err := c.get(ctx, "/stories", params, &rows, &info); err != nil {
		return listResult{}, err
	}
	out := listResult{Source: "tapd", WorkspaceID: c.workspace, Total: max(info.Total, len(rows)), Page: in.page(), Stories: make([]story, 0, len(rows))}
	for _, row := range rows {
		out.Stories = append(out.Stories, normalize(row.Story))
	}
	return out, nil
}

func (c *client) story(ctx context.Context, id string) (story, error) {
	var rows []struct {
		Story map[string]string
	}
	if err := c.get(ctx, "/stories", url.Values{"id": {id}}, &rows, nil); err != nil {
		return story{}, err
	}
	if len(rows) == 0 {
		return story{}, fmt.Errorf("tapd: story %s is not in workspace %s", id, c.workspace)
	}
	return normalize(rows[0].Story), nil
}

func readBody(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, 4<<20))
	return string(raw)
}

func truncate(text string, max int) string {
	if len(text) <= max {
		return text
	}
	return text[:max] + "…"
}

func (in listArgs) limit() int {
	if in.Limit <= 0 {
		return 30
	}
	return min(in.Limit, maxLimit)
}

func (in listArgs) page() int { return max(in.Page, 1) }

var tagPattern = regexp.MustCompile(`<[^>]*>`)

// plainText turns a TAPD rich-text field into something a model can read.
func plainText(markup string) string {
	text := tagPattern.ReplaceAllString(markup, " ")
	text = html.UnescapeString(text)
	return strings.Join(strings.Fields(text), " ")
}

var statusLabels = map[string]string{
	"planning":   "规划中",
	"developing": "开发中",
	"tested":     "已测试",
	"released":   "已发布",
	"rejected":   "已拒绝",
	"closed":     "已关闭",
}

func normalize(row map[string]string) story {
	s := story{
		ID: row["id"], Title: row["name"], Status: row["status"], Owner: strings.Trim(row["owner"], ";"),
		Priority: row["priority"], IterationID: row["iteration_id"], Modified: row["modified"],
	}
	s.StatusLabel = strings.TrimSpace(row["v_status"])
	if s.StatusLabel == "" {
		s.StatusLabel = statusLabels[s.Status]
	}
	s.Description = plainText(row["description"])
	s.Summary = truncate(s.Description, 200)
	if s.IterationID == "0" {
		s.IterationID = ""
	}
	return s
}

func encode(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return `{"error":"the result could not be encoded"}`
	}
	return string(raw)
}

// promptFor is what "send to session" puts in front of the model.
func promptFor(s story) string {
	lines := []string{
		fmt.Sprintf("请处理这条 TAPD 需求：#%s %s", s.ID, s.Title),
	}
	meta := []string{}
	for _, pair := range [][2]string{{"状态", s.StatusLabel}, {"处理人", s.Owner}, {"优先级", s.Priority}, {"迭代", s.IterationID}} {
		if pair[1] != "" {
			meta = append(meta, pair[0]+"："+pair[1])
		}
	}
	if len(meta) > 0 {
		lines = append(lines, strings.Join(meta, "  "))
	}
	if s.Description != "" {
		lines = append(lines, "描述：", truncate(s.Description, 2000))
	}
	lines = append(lines, "先查阅代码定位相关实现，再给出处理方案。")
	return strings.Join(lines, "\n")
}

// sampleList is the sample, filtered the way the page filters it.
func sampleList(in listArgs) listResult {
	out := listResult{Source: "sample", Page: 1, Stories: []story{}}
	keyword := strings.ToLower(strings.TrimSpace(in.Keyword))
	for _, s := range sampleStories() {
		if in.Status != "" && in.Status != s.Status {
			continue
		}
		if in.IterationID != "" && in.IterationID != s.IterationID {
			continue
		}
		if in.Owner != "" && !strings.Contains(strings.ToLower(s.Owner), strings.ToLower(in.Owner)) {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(s.ID+" "+s.Title+" "+s.Summary), keyword) {
			continue
		}
		out.Stories = append(out.Stories, s)
	}
	out.Total = len(out.Stories)
	return out
}

// sampleStories is what an install without TAPD credentials shows: the same
// shape as a real answer, labelled as a sample so nobody mistakes it for live data.
func sampleStories() []story {
	return []story{
		{ID: "1137", Title: "登录态过期后跳到空白页", Status: "developing", StatusLabel: "开发中", Owner: "林可", Priority: "High", Modified: "2026-12-04 10:20:11", Summary: "token 过期后路由守卫没有回到登录页，而是停在空白布局。", Description: "token 过期后路由守卫没有回到登录页，而是停在空白布局。"},
		{ID: "1142", Title: "看板列宽在窄屏下塌陷", Status: "planning", StatusLabel: "规划中", Owner: "周野", Priority: "Middle", Modified: "2026-12-03 18:02:40", Summary: "宽度小于 900px 时第三列被压成 40px。", Description: "宽度小于 900px 时第三列被压成 40px。"},
		{ID: "1149", Title: "导出 CSV 缺少负责人列", Status: "planning", StatusLabel: "规划中", Owner: "林可", Priority: "Middle", Modified: "2026-12-03 09:41:05", Summary: "导出的表头有“负责人”，但数据行该列为空。", Description: "导出的表头有“负责人”，但数据行该列为空。"},
		{ID: "1151", Title: "按迭代过滤时不刷新计数", Status: "tested", StatusLabel: "已测试", Owner: "陈一", Priority: "Low", Modified: "2026-12-02 16:12:33", Summary: "切换迭代后列表更新了，角标仍是上一个迭代的数字。", Description: "切换迭代后列表更新了，角标仍是上一个迭代的数字。"},
		{ID: "1156", Title: "需求详情页图片懒加载失败", Status: "developing", StatusLabel: "开发中", Owner: "周野", Priority: "High", Modified: "2026-12-01 11:55:00", Summary: "IntersectionObserver 回调里 this 指向丢失。", Description: "IntersectionObserver 回调里 this 指向丢失。"},
	}
}
