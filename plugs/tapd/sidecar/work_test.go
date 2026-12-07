package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	extension "github.com/xshihai/Reasonix/sdk/go"
)

const workProjects = `{"status":1,"data":[{"Workspace":{"id":"123","name":"演示项目","category":"product","status":"normal"}},{"Workspace":{"id":"999","name":"组织","category":"organization","status":"normal"}}],"info":"success"}`

func workApp(t *testing.T, base string) *app {
	t.Helper()
	t.Setenv(secretToken, "token")
	a := newApp()
	a.client.base = base
	return a
}

func projectAPI(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/users/info":
		fmt.Fprint(w, tapdUserInfo)
		return true
	case "/workspaces/user_participant_projects":
		fmt.Fprint(w, workProjects)
		return true
	}
	return false
}

func TestWorkAndDetail(t *testing.T) {
	userCalls, projectCalls, listCalls := 0, 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer token" {
			t.Errorf("authorization = %q", got)
		}
		switch r.URL.Path {
		case "/users/info":
			userCalls++
			fmt.Fprint(w, tapdUserInfo)
			return
		case "/workspaces/user_participant_projects":
			projectCalls++
			fmt.Fprint(w, workProjects)
			return
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/stories", "/bugs", "/tasks":
			listCalls++
		case "/attachments":
			fmt.Fprint(w, `{"status":1,"data":[{"Attachment":{"id":"a1","filename":"规格说明.pdf","content_type":"application/pdf","owner":"alice","created":"2026-12-07 10:00:00"}}],"info":"success"}`)
			return
		default:
			t.Error("unexpected path")
			return
		}
		if q.Get("workspace_id") != "123" {
			t.Error("missing workspace")
		}
		var key, owner, title string
		switch r.URL.Path {
		case "/stories":
			key, owner, title = "Story", "owner", "name"
		case "/bugs":
			key, owner, title = "Bug", "current_owner", "title"
		case "/tasks":
			key, owner, title = "Task", "owner", "name"
		}
		if r.URL.Path == "/stories" && q.Get("include_leaf_stories") != "1" {
			t.Error("substories must be included")
		}
		if q.Get("id") == "" {
			if q.Get(owner) != "USER_OR<alice>" || q.Get("page") != "1" || q.Get("limit") != "1" {
				t.Errorf("bad list query: %v", q)
			}
		} else if q.Get("id") != "1234" {
			t.Error("bad detail id")
		}
		if q.Get("id") == "" && strings.Contains(q.Get("fields"), "description") {
			t.Error("list should not fetch long descriptions")
		}
		if !strings.Contains(q.Get("fields"), owner) {
			t.Error("missing selected fields")
		}
		fmt.Fprintf(w, `{"status":1,"data":[{"%s":{"id":"1234","%s":"Title %s","%s":"alice;bob;","description":"<b>内容</b>","status":"open"}}],"info":"success"}`, key, title, key, owner)
	}))
	defer server.Close()
	a := workApp(t, server.URL)
	list, err := a.work(context.Background(), 1, 1, "", workFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if userCalls != 1 || projectCalls != 1 || listCalls != 3 || len(list.Items) != 3 || !list.HasMore {
		t.Fatalf("list: %+v users=%d projects=%d lists=%d", list, userCalls, projectCalls, listCalls)
	}
	if list.WorkspaceName != "" {
		t.Fatalf("aggregate result names one workspace: %q", list.WorkspaceName)
	}
	for _, item := range list.Items {
		if item.Title == "" || item.Owner != "alice;bob" || item.WorkspaceID != "123" || item.WorkspaceName != "演示项目" {
			t.Fatalf("item: %+v", item)
		}
	}
	encoded, _ := json.Marshal(list)
	if !strings.Contains(string(encoded), `"title":"Title Bug"`) || !strings.Contains(string(encoded), `"type":"bug"`) {
		t.Fatalf("JSON: %s", encoded)
	}
	for _, typ := range []string{"story", "bug", "task"} {
		item, err := a.item(context.Background(), typ, "1234", "")
		if err != nil || item.Description != "内容" || item.Type != typ || item.WorkspaceID != "123" {
			t.Fatalf("detail: %+v %v", item, err)
		}
		if len(item.Attachments) != 1 || item.Attachments[0].Filename != "规格说明.pdf" {
			t.Fatalf("attachments = %+v", item.Attachments)
		}
	}
	if userCalls != 1 || projectCalls != 1 {
		t.Fatalf("token identity looked up %d/%d times", userCalls, projectCalls)
	}
	var prompt string
	a.session = submitFunc(func(_ context.Context, text string, mode extension.PromptSubmitMode) (string, error) {
		prompt = text
		if mode != "plan" {
			t.Error("mode lost")
		}
		return "", nil
	})
	answer, err := a.sendWork(context.Background(), "bug", "1234", "", "plan")
	if err != nil || answer["queued"] != true || !strings.Contains(prompt, "TAPD 缺陷") || !strings.Contains(prompt, "演示项目") {
		t.Fatalf("send: %v %v %s", answer, err, prompt)
	}
	if _, err := a.item(context.Background(), "bad", "1234", ""); err == nil {
		t.Fatal("unknown type accepted")
	}
}

func TestWorkPassesStatusAndPriorityFiltersToEveryKind(t *testing.T) {
	seen := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if projectAPI(w, r) {
			return
		}
		q := r.URL.Query()
		if q.Get("status") != "status_5|developing" || q.Get("priority_label") != "高" {
			t.Errorf("%s query = %s", r.URL.Path, q.Encode())
		}
		seen[r.URL.Path]++
		fmt.Fprint(w, `{"status":1,"data":[],"info":"success"}`)
	}))
	defer server.Close()
	a := workApp(t, server.URL)
	if _, err := a.work(context.Background(), 1, 30, "", workFilter{Status: "status_5|developing", PriorityLabel: "高"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/stories", "/bugs", "/tasks"} {
		if seen[path] != 1 {
			t.Fatalf("%s called %d times", path, seen[path])
		}
	}
}

func TestWorkResolvesCustomStatusLabels(t *testing.T) {
	statusCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if projectAPI(w, r) {
			return
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/workflows/status_map":
			statusCalls++
			if system := q.Get("system"); system != "story" && system != "bug" {
				t.Errorf("status_map system = %q", system)
			}
			fmt.Fprint(w, `{"status":1,"data":{"status_5":"待评审","status_4":"已评审"},"info":"success"}`)
			return
		case "/stories", "/bugs", "/tasks":
			if q.Get("with_v_status") != "1" || !strings.Contains(q.Get("fields"), "v_status") {
				t.Errorf("%s did not request Chinese statuses: %s", r.URL.Path, q.Encode())
			}
			key, owner, title := "Story", "owner", "name"
			status := "status_5"
			switch r.URL.Path {
			case "/bugs":
				key, owner, title, status = "Bug", "current_owner", "title", "status_4"
			case "/tasks":
				key, owner, status = "Task", "owner", "open"
			}
			fmt.Fprintf(w, `{"status":1,"data":[{"%s":{"id":"1","%s":"标题","%s":"alice","status":"%s"}}],"info":"success"}`, key, title, owner, status)
			return
		case "/attachments":
			fmt.Fprint(w, `{"status":1,"data":[],"info":"success"}`)
			return
		default:
			t.Error("unexpected path " + r.URL.Path)
		}
	}))
	defer server.Close()
	a := workApp(t, server.URL)
	list, err := a.work(context.Background(), 1, 30, "123", workFilter{})
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, item := range list.Items {
		labels[item.Type] = item.StatusLabel
	}
	if labels["story"] != "待评审" || labels["bug"] != "已评审" || labels["task"] != "未开始" {
		t.Fatalf("status labels = %v", labels)
	}
	detail, err := a.item(context.Background(), "story", "1", "123")
	if err != nil || detail.StatusLabel != "待评审" {
		t.Fatalf("detail label = %q, %v", detail.StatusLabel, err)
	}
	if statusCalls != 2 {
		t.Fatalf("status maps fetched %d times, want one per system", statusCalls)
	}
}

func TestAttachmentDownloadURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/attachments/down" || r.URL.Query().Get("id") != "a1" || r.URL.Query().Get("workspace_id") != "123" {
			t.Errorf("bad request %s %s", r.URL.Path, r.URL.RawQuery)
		}
		fmt.Fprint(w, `{"status":1,"data":{"Attachment":{"id":"a1","filename":"规格.pdf","download_url":"https://file.tapd.cn/tmp/x"}},"info":"success"}`)
	}))
	defer server.Close()
	a := workApp(t, server.URL)
	answer, err := a.rpc()["tapd.attachment_url"](context.Background(), json.RawMessage(`{"workspaceId":"123","id":"a1"}`))
	if err != nil {
		t.Fatal(err)
	}
	got := answer.(map[string]any)
	if got["url"] != "https://file.tapd.cn/tmp/x" || got["filename"] != "规格.pdf" {
		t.Fatalf("download answer = %v", got)
	}
}

func TestPlainTextKeepsParagraphs(t *testing.T) {
	got := plainText(`<div>第一段 <b>加粗</b></div><p>第二段<br>换行</p><ul><li>项目 A</li><li>项目 B</li></ul>`)
	want := "第一段 加粗\n第二段\n换行\n项目 A\n项目 B"
	if got != want {
		t.Fatalf("plainText = %q, want %q", got, want)
	}
}

func TestProjectsExcludeOrganizationRows(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !projectAPI(w, r) {
			t.Error("unexpected path")
		}
	}))
	defer server.Close()
	a := workApp(t, server.URL)
	answer, err := a.rpc()["tapd.projects"](context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	projects := answer.(map[string]any)["projects"].([]project)
	if len(projects) != 1 || projects[0].ID != "123" || projects[0].Name != "演示项目" {
		t.Fatalf("projects = %+v", projects)
	}
}

func TestOwnerAndPagination(t *testing.T) {
	if hasOwner("alice2;bob", "alice") || !hasOwner("bob; alice;", "alice") {
		t.Fatal("owner match is not exact")
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"status":1,"data":{},"info":"success"}`)
	}))
	defer empty.Close()
	a := workApp(t, empty.URL)
	if _, err := a.work(context.Background(), 1, 30, "", workFilter{}); err == nil || !strings.Contains(err.Error(), "当前用户") {
		t.Fatalf("missing current user: %v", err)
	}

	active := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("a page past the limit must not query TAPD")
		fmt.Fprint(w, tapdUserInfo)
	}))
	defer active.Close()
	b := workApp(t, active.URL)
	if _, err := b.work(context.Background(), 668, 30, "", workFilter{}); err == nil || !strings.Contains(err.Error(), "分页上限") {
		t.Fatalf("deep page: %v", err)
	}
}

func TestSensitiveHTTPErrorIsRedacted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, "secret-token")
	}))
	defer server.Close()
	t.Setenv(secretToken, "secret-token")
	a := newApp()
	a.client.base = server.URL
	_, err := a.item(context.Background(), "bug", "1", "")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error: %v", err)
	}
}
