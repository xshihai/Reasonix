package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	extension "github.com/xshihai/Reasonix/sdk/go"
)

// TAPD's own answer shape, as its "获取需求" document prints it.
const tapdStories = `{
  "status": 1,
  "data": [
    {"Story": {"id": "1110104801855935679", "name": "官网登录页改造", "status": "developing", "owner": "anyechen;", "priority": "4", "iteration_id": "1010104801000708781", "modified": "2019-09-17 11:15:38", "description": "<div><b>作为</b>新用户&nbsp;我要登录</div>"}},
    {"Story": {"id": "1110104801855935680", "name": "导出缺列", "status": "planning", "owner": "zhouye", "iteration_id": "0", "description": null}}
  ],
  "info": {"total": 2, "current_page": 1, "page_size": 30, "total_page": 1}
}`

// The client asks for stories the way the document does: a GET on /stories
// with the workspace and the filters in the query and the API account in a
// Basic header, and reads data[].Story out of the answer.
func TestStoriesAreRequestedTheWayTAPDDocumentsThem(t *testing.T) {
	var got *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(tapdStories))
	}))
	t.Cleanup(server.Close)
	t.Setenv(secretUser, "api_user")
	t.Setenv(secretPassword, "api:password")
	t.Setenv(secretWorkspace, "62428315")
	a := newApp()
	a.client.base = server.URL

	out, err := a.list(context.Background(), listArgs{Status: "developing", Keyword: "登录", Limit: 500})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got.Method != http.MethodGet || got.URL.Path != "/stories" {
		t.Fatalf("%s %s, want GET /stories", got.Method, got.URL.Path)
	}
	user, password, ok := got.BasicAuth()
	if !ok || user != "api_user" || password != "api:password" {
		t.Fatalf("basic auth = %q %q %v", user, password, ok)
	}
	query := got.URL.Query()
	if query.Get("workspace_id") != "62428315" || query.Get("status") != "developing" || query.Get("name") != "登录" {
		t.Fatalf("query = %s", query.Encode())
	}
	if query.Get("limit") != "200" || query.Get("page") != "1" {
		t.Fatalf("limit/page = %s/%s, want the documented bounds", query.Get("limit"), query.Get("page"))
	}
	if out.Source != "tapd" || out.WorkspaceID != "62428315" || out.Total != 2 || len(out.Stories) != 2 {
		t.Fatalf("out = %+v", out)
	}
	first := out.Stories[0]
	if first.ID != "1110104801855935679" || first.Owner != "anyechen" || first.IterationID != "1010104801000708781" {
		t.Fatalf("first = %+v", first)
	}
	if first.Description != "作为 新用户 我要登录" || first.Summary != first.Description {
		t.Fatalf("description = %q, summary = %q; want plain text", first.Description, first.Summary)
	}
	if out.Stories[1].IterationID != "" || out.Stories[1].Description != "" {
		t.Fatalf("second = %+v; want an empty iteration and description", out.Stories[1])
	}
}

// A refused or broken answer is an error the model reads, never an empty list
// that looks like "nothing to do".
func TestAnAPIFailureIsAnErrorNotAnEmptyList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":0,"info":"auth fail"}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv(secretUser, "api_user")
	t.Setenv(secretPassword, "wrong")
	t.Setenv(secretWorkspace, "62428315")
	a := newApp()
	a.client.base = server.URL

	if _, err := a.list(context.Background(), listArgs{}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v, want the 401 to reach the caller", err)
	}
	tool := a.tools()["tapd_query_stories"]
	if _, err := tool(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("the tool turned a refused request into a result")
	}
}

// An install with no credentials is not a broken install: the page and the
// tools answer with the sample, labelled as such, and the page's filters work.
func TestWithoutCredentialsTheAnswerIsTheLabelledSample(t *testing.T) {
	t.Setenv(secretUser, "")
	t.Setenv(secretPassword, "")
	t.Setenv(secretWorkspace, "")
	a := newApp()

	out, err := a.list(context.Background(), listArgs{Status: "developing"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if out.Source != "sample" || out.Total != 2 || len(out.Stories) != 2 || out.WorkspaceID != "" {
		t.Fatalf("out = %+v", out)
	}
	if out.Stories[0].ID != "1137" || out.Stories[0].StatusLabel == "" {
		t.Fatalf("first = %+v", out.Stories[0])
	}
	if got := sampleList(listArgs{Keyword: "CSV"}); got.Total != 1 || got.Stories[0].ID != "1149" {
		t.Fatalf("keyword filter = %+v", got)
	}
	config := a.rpc()["tapd.config"]
	answer, err := config(context.Background(), nil)
	if err != nil || answer.(map[string]any)["source"] != "sample" {
		t.Fatalf("config = %v, %v", answer, err)
	}
}

// "Send to session" is one prompt that carries the story the user clicked.
func TestSendHandsTheModelTheStoryTheUserClicked(t *testing.T) {
	t.Setenv(secretUser, "")
	t.Setenv(secretPassword, "")
	t.Setenv(secretWorkspace, "")
	var prompt string
	a := newApp()
	a.session = submitFunc(func(_ context.Context, text string, _ extension.PromptSubmitMode) (string, error) {
		prompt = text
		return "", nil
	})

	answer, err := a.send(context.Background(), "1142", "", "")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if answer["queued"] != true || answer["refused"] != "" {
		t.Fatalf("answer = %v", answer)
	}
	for _, want := range []string{"#1142", "看板列宽在窄屏下塌陷", "状态：规划中", "处理人：周野"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if !strings.HasSuffix(prompt, "先查阅代码定位相关实现，再给出处理方案。") {
		t.Fatalf("prompt = %q", prompt)
	}
	if _, err := a.send(context.Background(), "9999", "", ""); err == nil {
		t.Fatal("a story that does not exist was sent")
	}
}

// A host that declines the prompt is reported as its reason, not as success.
func TestSendReportsTheHostsRefusal(t *testing.T) {
	a := newApp()
	a.session = submitFunc(func(context.Context, string, extension.PromptSubmitMode) (string, error) {
		return "submit_per_turn", nil
	})
	answer, err := a.send(context.Background(), "", "just this", "")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if answer["queued"] != false || answer["refused"] != "submit_per_turn" {
		t.Fatalf("answer = %v", answer)
	}
	a.session = submitFunc(func(context.Context, string, extension.PromptSubmitMode) (string, error) {
		return "", errors.New("runtime is down")
	})
	if _, err := a.send(context.Background(), "", "just this", ""); err == nil {
		t.Fatal("a failed submit reported success")
	}
}

type submitFunc func(ctx context.Context, text string, mode extension.PromptSubmitMode) (string, error)

func (f submitFunc) SubmitWithMode(ctx context.Context, text string, mode extension.PromptSubmitMode) (string, error) {
	return f(ctx, text, mode)
}
