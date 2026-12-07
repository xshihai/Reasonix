package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	extension "github.com/xshihai/Reasonix/sdk/go"
)

const tapdStories = `{
  "status": 1,
  "data": [
    {"Story": {"id": "1110104801855935679", "name": "官网登录页改造", "status": "developing", "owner": "anyechen;", "priority": "4", "iteration_id": "1010104801000708781", "modified": "2019-09-17 11:15:38", "description": "<div><b>作为</b>新用户&nbsp;我要登录</div>"}},
    {"Story": {"id": "1110104801855935680", "name": "导出缺列", "status": "planning", "owner": "zhouye", "iteration_id": "0", "description": null}}
  ],
  "info": {"total": 2, "current_page": 1, "page_size": 30, "total_page": 1}
}`

const tapdUserInfo = `{"status":1,"data":{"id":"6081","nick":"alice","name":"测试用户"},"info":"success"}`

const tapdProjects = `{"status":1,"data":[{"Workspace":{"id":"62428315","name":"演示项目","category":"product","status":"normal"}},{"Workspace":{"id":"999","name":"组织","category":"organization","status":"normal"}}],"info":"success"}`

// commonAPI answers the two calls the token needs before any work query:
// who the token belongs to, and which projects it can reach.
func commonAPI(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/users/info":
		fmt.Fprint(w, tapdUserInfo)
		return true
	case "/workspaces/user_participant_projects":
		fmt.Fprint(w, tapdProjects)
		return true
	}
	return false
}

// The client asks for stories the way the document does: a GET on /stories
// with the workspace and the filters in the query and the personal access
// token in a Bearer header, and reads data[].Story out of the answer.
func TestStoriesAreRequestedTheWayTAPDDocumentsThem(t *testing.T) {
	var got *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if commonAPI(w, r) {
			return
		}
		got = r
		_, _ = w.Write([]byte(tapdStories))
	}))
	t.Cleanup(server.Close)
	t.Setenv(secretToken, "personal-token")
	a := newApp()
	a.client.base = server.URL

	out, err := a.list(context.Background(), listArgs{Status: "developing", Keyword: "登录", Limit: 500})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got == nil || got.Method != http.MethodGet || got.URL.Path != "/stories" {
		t.Fatalf("request = %v", got)
	}
	if header := got.Header.Get("Authorization"); header != "Bearer personal-token" {
		t.Fatalf("authorization = %q", header)
	}
	query := got.URL.Query()
	if query.Get("workspace_id") != "62428315" || query.Get("status") != "developing" || query.Get("name") != "登录" {
		t.Fatalf("query = %s", query.Encode())
	}
	if query.Get("limit") != "200" || query.Get("page") != "1" {
		t.Fatalf("limit/page = %s/%s, want the documented bounds", query.Get("limit"), query.Get("page"))
	}
	if out.Source != "tapd" || out.Total == nil || *out.Total != 2 || len(out.Stories) != 2 {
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

// TAPD sends some fields as numbers and some as strings; a row is still a row.
func TestStoriesAcceptNumericFieldsAndStringTotals(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if commonAPI(w, r) {
			return
		}
		_, _ = w.Write([]byte(`{"status":1,"data":[{"Story":{"id":123,"name":"数字编号","status":"developing","owner":789,"priority":4,"description":null}}],"info":{"total":"1"}}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv(secretToken, "token")
	a := newApp()
	a.client.base = server.URL

	out, err := a.list(context.Background(), listArgs{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(out.Stories) != 1 || out.Total == nil || *out.Total != 1 {
		t.Fatalf("out = %+v", out)
	}
	got := out.Stories[0]
	if got.ID != "123" || got.Owner != "789" || got.Priority != "4" || got.Description != "" {
		t.Fatalf("story = %+v; want numeric fields read as text", got)
	}
}

// A refused or broken answer is an error the model reads, never an empty list
// that looks like "nothing to do".
func TestAnAPIFailureIsAnErrorNotAnEmptyList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if commonAPI(w, r) {
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":0,"info":"auth fail"}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv(secretToken, "wrong-token")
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

// A live runtime reads the host's secret file on every call, and a changed
// token invalidates the identity cached for the previous one.
func TestTokenIsReloadedFromTheHostFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		fmt.Fprintf(w, `{"status":1,"data":{"nick":"%s"},"info":"success"}`, token+"-user")
	}))
	t.Cleanup(server.Close)
	path := filepath.Join(t.TempDir(), "tapd.json")
	write := func(token string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(`{"keys":{"TAPD_ACCESS_TOKEN":"`+token+`"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	t.Setenv(secretToken, "")
	t.Setenv(secretsFile, path)
	a := newApp()
	a.client.base = server.URL
	if !a.client.configured() || a.client.tokenNow() != "first" {
		t.Fatal("the host file was not read")
	}
	first, err := a.client.owner(context.Background())
	if err != nil || first != "first-user" {
		t.Fatalf("owner = %q, %v", first, err)
	}
	write("second")
	second, err := a.client.owner(context.Background())
	if err != nil || second != "second-user" {
		t.Fatalf("cached identity survived a changed token: %q, %v", second, err)
	}
}

// Missing credentials must not be mistaken for real data.
func TestWithoutCredentialsReturnsAnError(t *testing.T) {
	t.Setenv(secretToken, "")
	a := newApp()
	if _, err := a.list(context.Background(), listArgs{}); err == nil {
		t.Fatal("missing credentials must fail")
	}
	if _, err := a.work(context.Background(), 1, 30, "", workFilter{}); err == nil {
		t.Fatal("missing credentials must fail")
	}
	answer, err := a.rpc()["tapd.config"](context.Background(), nil)
	if err != nil || answer.(map[string]any)["source"] != "unconfigured" {
		t.Fatalf("config = %v, %v", answer, err)
	}
}

// "Send to session" is one prompt that carries the story the user clicked.
func TestSendHandsTheModelTheStoryTheUserClicked(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if commonAPI(w, r) {
			return
		}
		_, _ = w.Write([]byte(`{"status":1,"data":[{"Story":{"id":"1142","name":"看板列宽在窄屏下塌陷","status":"planning","owner":"周野"}}]}`))
	}))
	defer server.Close()
	t.Setenv(secretToken, "token")
	var prompt string
	a := newApp()
	a.client.base = server.URL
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
	if _, err := a.send(context.Background(), "", "", ""); err == nil {
		t.Fatal("a missing story id was sent")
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

// A page's call that fails upstream must reach the page as the runtime's own
// refusal, carrying its words — not as the SDK's frozen "internal" reason.
func TestAPageRefusalCarriesTheRuntimesOwnWords(t *testing.T) {
	t.Setenv(secretToken, "")
	a := newApp()
	_, err := a.rpc()["tapd.work"](context.Background(), json.RawMessage(`{}`))
	var protocolErr *extension.ProtocolError
	if !errors.As(err, &protocolErr) || protocolErr.Reason != extension.ErrRpcUpstream {
		t.Fatalf("err = %v, want an rpc.upstream protocol error", err)
	}
	if !strings.Contains(protocolErr.Message, "请配置 TAPD_ACCESS_TOKEN") {
		t.Fatalf("message = %q, want the configure-TAPD prompt", protocolErr.Message)
	}
}

// A missing handler (unknown type, a bad id) is the runtime's refusal too, so
// it travels with its own reason rather than the SDK's internal fallback.
func TestAHandlerRefusalAlsoKeepsItsReason(t *testing.T) {
	t.Setenv(secretToken, "token")
	a := newApp()
	_, err := a.rpc()["tapd.item"](context.Background(), json.RawMessage(`{"type":"nope","id":"1"}`))
	var protocolErr *extension.ProtocolError
	if !errors.As(err, &protocolErr) || protocolErr.Reason != extension.ErrRpcUpstream {
		t.Fatalf("err = %v, want an rpc.upstream protocol error", err)
	}
}

// A call whose arguments do not fit the method is a malformed frame, not an
// upstream failure: it keeps invalid_params so the page can tell them apart.
func TestBadArgumentsKeepTheirOwnReason(t *testing.T) {
	a := newApp()
	_, err := a.rpc()["tapd.item"](context.Background(), json.RawMessage(`"not an object"`))
	var protocolErr *extension.ProtocolError
	if !errors.As(err, &protocolErr) || protocolErr.Reason != extension.ErrInvalidParams {
		t.Fatalf("err = %v, want an invalid_params protocol error", err)
	}
}

type submitFunc func(ctx context.Context, text string, mode extension.PromptSubmitMode) (string, error)

func (f submitFunc) SubmitWithMode(ctx context.Context, text string, mode extension.PromptSubmitMode) (string, error) {
	return f(ctx, text, mode)
}
