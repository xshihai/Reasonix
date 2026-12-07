package main

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	extension "github.com/xshihai/Reasonix/sdk/go"
)

type attachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType,omitempty"`
	Owner       string `json:"owner,omitempty"`
	Created     string `json:"created,omitempty"`
}

type workItem struct {
	Type          string       `json:"type"`
	WorkspaceID   string       `json:"workspaceId,omitempty"`
	WorkspaceName string       `json:"workspaceName,omitempty"`
	Attachments   []attachment `json:"attachments,omitempty"`
	story
}

type workFilter struct {
	Status        string
	PriorityLabel string
}
type workResult struct {
	WorkspaceID   string     `json:"workspaceId,omitempty"`
	WorkspaceName string     `json:"workspaceName,omitempty"`
	Page          int        `json:"page"`
	HasMore       bool       `json:"hasMore"`
	Items         []workItem `json:"items"`
}
type workKind struct{ name, path, key, owner string }

const maxWorkProjects = 30

var kinds = []workKind{{"story", "/stories", "Story", "owner"}, {"bug", "/bugs", "Bug", "current_owner"}, {"task", "/tasks", "Task", "owner"}}

func kindFor(name string) (workKind, error) {
	for _, k := range kinds {
		if k.name == name {
			return k, nil
		}
	}
	return workKind{}, fmt.Errorf("未知工作类型")
}

func (a *app) work(ctx context.Context, page, limit int, workspace string, filter workFilter) (workResult, error) {
	if !a.client.configured() {
		return workResult{}, fmt.Errorf("请配置 TAPD_ACCESS_TOKEN，并重启插件")
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 30
	}
	if limit > 200 {
		limit = 200
	}
	if page > 20000/limit {
		return workResult{}, fmt.Errorf("超过 TAPD 分页上限")
	}
	owner, err := a.client.owner(ctx)
	if err != nil {
		return workResult{}, err
	}
	projects, err := a.client.projects(ctx)
	if err != nil {
		return workResult{}, err
	}
	names := map[string]string{}
	for _, p := range projects {
		names[p.ID] = p.Name
	}
	workspaces := []project{{ID: workspace}}
	if workspace == "" {
		if len(projects) > maxWorkProjects {
			return workResult{}, fmt.Errorf("可访问项目超过 %d 个，请在设置中选择单个项目", maxWorkProjects)
		}
		workspaces = projects
	}
	out := workResult{WorkspaceID: workspace, WorkspaceName: names[workspace], Page: page, Items: []workItem{}}
	for _, p := range workspaces {
		part, err := a.workIn(ctx, owner, page, limit, p.ID, filter)
		if err != nil {
			return workResult{}, err
		}
		out.HasMore = out.HasMore || part.HasMore
		for _, item := range part.Items {
			item.WorkspaceID = p.ID
			item.WorkspaceName = names[p.ID]
			out.Items = append(out.Items, item)
		}
	}
	return out, nil
}

func (a *app) workIn(ctx context.Context, owner string, page, limit int, workspace string, filter workFilter) (workResult, error) {
	out := workResult{WorkspaceID: workspace, Page: page, Items: []workItem{}}
	for _, k := range kinds {
		params := url.Values{"page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(limit)}, k.owner: {"USER_OR<" + owner + ">"}, "order": {"id desc"}, "fields": {workFields(k, false)}, "with_v_status": {"1"}}
		if k.name == "story" {
			params.Set("include_leaf_stories", "1")
		}
		if filter.Status != "" {
			params.Set("status", filter.Status)
		}
		if filter.PriorityLabel != "" {
			params.Set("priority_label", filter.PriorityLabel)
		}
		var rows []map[string]stringMap
		if err := a.client.get(ctx, workspace, k.path, params, &rows, nil); err != nil {
			return workResult{}, err
		}
		if len(rows) == limit {
			out.HasMore = true
		}
		for _, wrapped := range rows {
			row, ok := wrapped[k.key]
			if !ok {
				return workResult{}, fmt.Errorf("TAPD %s 返回了无法识别的数据", k.path)
			}
			// Guard against fuzzy matching and match complete semicolon-delimited names.
			if !hasOwner(row[k.owner], owner) {
				continue
			}
			item := normalizeWork(k, row)
			item.StatusLabel = a.client.statusLabel(ctx, workspace, k.name, item.Status, item.StatusLabel)
			out.Items = append(out.Items, item)
		}
	}
	return out, nil
}

func hasOwner(value, owner string) bool {
	for _, s := range strings.Split(value, ";") {
		if strings.TrimSpace(s) == owner {
			return true
		}
	}
	return false
}
func normalizeWork(k workKind, row stringMap) workItem {
	s := normalize(row)
	if row["priority_label"] != "" {
		s.Priority = row["priority_label"]
	}
	if k.name == "bug" {
		s.Title = row["title"]
		s.Owner = strings.Trim(row["current_owner"], ";")
		if s.Description == "" {
			s.Description = plainText(row["description"])
			s.Summary = truncate(s.Description, 200)
		}
	}
	return workItem{Type: k.name, story: s}
}
func workFields(k workKind, detail bool) string {
	fields := "id,name,status,v_status,owner,priority,priority_label,iteration_id,modified"
	if k.name == "bug" {
		fields = "id,title,status,v_status,current_owner,priority,priority_label,iteration_id,modified"
	}
	if detail {
		fields += ",description"
	}
	return fields
}

func (a *app) item(ctx context.Context, typ, id, workspace string) (workItem, error) {
	if !a.client.configured() {
		return workItem{}, fmt.Errorf("请配置 TAPD 凭据并重启插件")
	}
	k, err := kindFor(typ)
	if err != nil {
		return workItem{}, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return workItem{}, fmt.Errorf("缺少工作项 ID")
	}
	if workspace != "" {
		return a.itemIn(ctx, k, id, workspace)
	}
	projects, err := a.client.projects(ctx)
	if err != nil {
		return workItem{}, err
	}
	for _, p := range projects {
		if item, err := a.itemIn(ctx, k, id, p.ID); err == nil {
			item.WorkspaceID = p.ID
			item.WorkspaceName = p.Name
			return item, nil
		}
	}
	return workItem{}, fmt.Errorf("工作项不存在或无权限访问")
}

func (a *app) itemIn(ctx context.Context, k workKind, id, workspace string) (workItem, error) {
	var rows []map[string]stringMap
	params := url.Values{"id": {id}, "fields": {workFields(k, true)}, "with_v_status": {"1"}}
	if k.name == "story" {
		params.Set("include_leaf_stories", "1")
	}
	if err := a.client.get(ctx, workspace, k.path, params, &rows, nil); err != nil {
		return workItem{}, err
	}
	if len(rows) == 0 {
		return workItem{}, fmt.Errorf("工作项不存在或无权限访问")
	}
	row, ok := rows[0][k.key]
	if !ok || row["id"] != id {
		return workItem{}, fmt.Errorf("TAPD 返回了无法识别的工作项")
	}
	item := normalizeWork(k, row)
	item.StatusLabel = a.client.statusLabel(ctx, workspace, k.name, item.Status, item.StatusLabel)
	item.WorkspaceID = workspace
	item.Attachments = a.attachments(ctx, workspace, id)
	return item, nil
}

func (a *app) attachments(ctx context.Context, workspace, id string) []attachment {
	var rows []struct {
		Attachment stringMap
	}
	if err := a.client.get(ctx, workspace, "/attachments", url.Values{"entry_id": {id}}, &rows, nil); err != nil {
		return nil
	}
	out := make([]attachment, 0, len(rows))
	for _, row := range rows {
		out = append(out, attachment{
			ID:          row.Attachment["id"],
			Filename:    row.Attachment["filename"],
			ContentType: row.Attachment["content_type"],
			Owner:       row.Attachment["owner"],
			Created:     row.Attachment["created"],
		})
	}
	return out
}

func (c *client) attachmentURL(ctx context.Context, workspace, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if workspace == "" || id == "" {
		return nil, fmt.Errorf("缺少附件所在项目或附件 ID")
	}
	var data struct {
		Attachment stringMap
	}
	if err := c.get(ctx, workspace, "/attachments/down", url.Values{"id": {id}}, &data, nil); err != nil {
		return nil, err
	}
	link := strings.TrimSpace(data.Attachment["download_url"])
	if !richURL(link) {
		return nil, fmt.Errorf("TAPD 未返回有效的附件下载链接")
	}
	return map[string]any{"url": link, "filename": data.Attachment["filename"]}, nil
}

func (a *app) sendWork(ctx context.Context, typ, id, workspace, mode string) (map[string]any, error) {
	item, err := a.item(ctx, typ, id, workspace)
	if err != nil {
		return nil, err
	}
	label := map[string]string{"story": "需求", "bug": "缺陷", "task": "任务"}[typ]
	prompt := strings.Replace(promptFor(item.story), "TAPD 需求", "TAPD "+label, 1)
	if item.WorkspaceName != "" {
		prompt = strings.Replace(prompt, "请处理这条 TAPD", "请处理这条来自项目「"+item.WorkspaceName+"」的 TAPD", 1)
	}
	refused, err := a.session.SubmitWithMode(ctx, prompt, extension.PromptSubmitMode(mode))
	if err != nil {
		return nil, err
	}
	return map[string]any{"queued": refused == "", "refused": refused}, nil
}
