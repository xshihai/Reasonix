package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	extension "github.com/xshihai/Reasonix/sdk/go"
)

const (
	pluginName     = "cocos-project"
	pluginVersion  = "0.2.0"
	maxOutputChars = 200_000
)

// app keeps the session workspace so relative project/file arguments resolve
// the way the user sees them in Reasonix.
type app struct {
	mu        sync.RWMutex
	workspace string
}

func (a *app) Initialize(_ context.Context, p extension.InitializeParams) (*extension.InitializeResult, error) {
	a.mu.Lock()
	a.workspace = strings.TrimSpace(p.Session.WorkspaceRoot)
	a.mu.Unlock()
	return &extension.InitializeResult{}, nil
}

func (a *app) workspaceRoot() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.workspace
}

func decode(raw json.RawMessage, v any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("arguments must be a JSON object: %w", err)
	}
	return nil
}

func capText(s string) string {
	s = strings.TrimRight(s, "\r\n")
	runes := []rune(s)
	if len(runes) <= maxOutputChars {
		return s
	}
	return string(runes[:maxOutputChars]) + fmt.Sprintf("\n…[truncated %d chars]", len(runes)-maxOutputChars)
}

func (a *app) resolveProject(input string) string {
	p := strings.TrimSpace(input)
	if p == "" {
		p = a.workspaceRoot()
	}
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(a.workspaceRoot(), p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func (a *app) resolveFile(projectRoot, file string) string {
	f := strings.TrimSpace(file)
	if f == "" {
		return ""
	}
	if !filepath.IsAbs(f) {
		f = filepath.Join(projectRoot, f)
	}
	abs, err := filepath.Abs(f)
	if err != nil {
		return f
	}
	return abs
}

// scriptPath finds worker/cocos-project.mjs beside the installed executable.
func (a *app) scriptPath() string {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "..", "worker", "cocos-project.mjs")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if root := strings.TrimSpace(os.Getenv("REASONIX_PLUGIN_ROOT")); root != "" {
		p := filepath.Join(root, "worker", "cocos-project.mjs")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func (a *app) runCLI(ctx context.Context, args ...string) (string, error) {
	node, err := exec.LookPath("node")
	if err != nil {
		return "", errors.New("找不到 node 可执行文件；Cocos 项目工具需要 Node.js 在 PATH 中")
	}
	script := a.scriptPath()
	if script == "" {
		return "", errors.New("找不到 worker/cocos-project.mjs；插件安装不完整")
	}
	cmd := exec.CommandContext(ctx, node, append([]string{script}, args...)...)
	if dir := a.workspaceRoot(); dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("cocos-project: %s", capText(message))
	}
	return capText(stdout.String()), nil
}

type forwardSpec struct {
	cmd      string
	required []string
	project  bool
	paths    map[string]string
	json     map[string]string
	bools    map[string]string
	scalars  map[string]string
}

func isEmptyRaw(raw json.RawMessage) bool {
	text := strings.TrimSpace(string(raw))
	return text == "" || text == "null" || text == "\"\""
}

// forward maps a JSON tool argument object onto the CLI's --flag vocabulary.
func (a *app) forward(ctx context.Context, raw json.RawMessage, spec forwardSpec) (string, error) {
	var in map[string]json.RawMessage
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	for _, key := range spec.required {
		if isEmptyRaw(in[key]) {
			return "", fmt.Errorf("%s 不能为空", key)
		}
	}
	var projectInput string
	if value, ok := in["projectRoot"]; ok {
		_ = json.Unmarshal(value, &projectInput)
	}
	project := a.resolveProject(projectInput)
	if spec.project && project == "" {
		return "", errors.New("projectRoot 不能为空；请传入 Cocos 项目根目录")
	}
	args := []string{spec.cmd}
	if project != "" {
		args = append(args, "--project", project)
	}
	var temps []string
	defer func() {
		for _, file := range temps {
			os.Remove(file)
		}
	}()
	for key, value := range in {
		if key == "projectRoot" || isEmptyRaw(value) {
			continue
		}
		if flag, ok := spec.paths[key]; ok {
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				continue
			}
			if strings.TrimSpace(text) == "" {
				continue
			}
			args = append(args, "--"+flag, a.resolveFile(project, text))
			continue
		}
		if flag, ok := spec.json[key]; ok {
			file, err := writeTempJSON(value)
			if err != nil {
				return "", err
			}
			temps = append(temps, file)
			args = append(args, "--"+flag+"-file", file)
			continue
		}
		if flag, ok := spec.bools[key]; ok {
			var enabled bool
			if err := json.Unmarshal(value, &enabled); err != nil {
				continue
			}
			if enabled {
				args = append(args, "--"+flag)
			} else {
				args = append(args, "--"+flag, "false")
			}
			continue
		}
		if flag, ok := spec.scalars[key]; ok {
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				text = string(value)
			}
			args = append(args, "--"+flag, text)
		}
	}
	return a.runCLI(ctx, args...)
}

func (a *app) list(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	project := a.resolveProject(in.ProjectRoot)
	if project == "" {
		return "", errors.New("projectRoot 不能为空；请传入 Cocos 项目根目录")
	}
	return a.runCLI(ctx, "list", "--project", project)
}

func (a *app) summary(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" {
		return "", errors.New("file 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"summary", "--file", file}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) nodes(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
		Depth       int    `json:"depth"`
		Verbose     bool   `json:"verbose"`
		Transform   bool   `json:"transform"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" {
		return "", errors.New("file 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"nodes", "--file", file}
	if in.Depth > 0 {
		args = append(args, "--depth", fmt.Sprint(in.Depth))
	}
	if in.Verbose {
		args = append(args, "--verbose")
	}
	if in.Transform {
		args = append(args, "--transform")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) componentGet(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
		Node        string `json:"node"`
		Component   string `json:"component"`
		Props       string `json:"props"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" {
		return "", errors.New("file 和 node 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"get", "--file", file, "--node", in.Node}
	if strings.TrimSpace(in.Component) != "" {
		args = append(args, "--component", in.Component)
	}
	if strings.TrimSpace(in.Props) != "" {
		args = append(args, "--props", in.Props)
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) componentSet(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string          `json:"projectRoot"`
		File        string          `json:"file"`
		Node        string          `json:"node"`
		Component   string          `json:"component"`
		Prop        string          `json:"prop"`
		Value       json.RawMessage `json:"value"`
		Asset       string          `json:"asset"`
		Apply       bool            `json:"apply"`
		Create      bool            `json:"create"`
		Force       bool            `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" ||
		strings.TrimSpace(in.Component) == "" || strings.TrimSpace(in.Prop) == "" {
		return "", errors.New("file、node、component、prop 不能为空")
	}
	if isEmptyRaw(in.Value) && strings.TrimSpace(in.Asset) == "" {
		return "", errors.New("value 和 asset 至少提供一个")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)

	args := []string{"set", "--file", file, "--node", in.Node, "--component", in.Component, "--prop", in.Prop}
	if !isEmptyRaw(in.Value) {
		valueFile, err := writeTempJSON(in.Value)
		if err != nil {
			return "", err
		}
		defer os.Remove(valueFile)
		args = append(args, "--value-file", valueFile)
	}
	if strings.TrimSpace(in.Asset) != "" {
		args = append(args, "--asset", in.Asset)
	}
	if in.Apply {
		args = append(args, "--apply")
	}
	if in.Create {
		args = append(args, "--create")
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) assetResolve(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		UUID        string `json:"uuid"`
		Path        string `json:"path"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.UUID) == "" && strings.TrimSpace(in.Path) == "" {
		return "", errors.New("uuid 和 path 至少提供一个")
	}
	project := a.resolveProject(in.ProjectRoot)
	if project == "" {
		return "", errors.New("projectRoot 不能为空；请传入 Cocos 项目根目录")
	}
	args := []string{"resolve", "--project", project}
	if strings.TrimSpace(in.UUID) != "" {
		args = append(args, "--uuid", in.UUID)
	}
	if strings.TrimSpace(in.Path) != "" {
		args = append(args, "--path", in.Path)
	}
	return a.runCLI(ctx, args...)
}

// writeTempJSON keeps JSON-valued arguments out of argv, where quoting differs per shell.
func writeTempJSON(raw json.RawMessage) (string, error) {
	f, err := os.CreateTemp("", "cocos-arg-*.json")
	if err != nil {
		return "", fmt.Errorf("创建临时参数文件失败: %w", err)
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", fmt.Errorf("写入临时参数文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("关闭临时参数文件失败: %w", err)
	}
	return f.Name(), nil
}

func (a *app) nodeCreate(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
		Parent      string `json:"parent"`
		Name        string `json:"name"`
		Apply       bool   `json:"apply"`
		Force       bool   `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Name) == "" {
		return "", errors.New("file 和 name 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"node-create", "--file", file, "--name", in.Name}
	if strings.TrimSpace(in.Parent) != "" {
		args = append(args, "--parent", in.Parent)
	}
	if in.Apply {
		args = append(args, "--apply")
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) nodeDelete(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
		Node        string `json:"node"`
		Apply       bool   `json:"apply"`
		Force       bool   `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" {
		return "", errors.New("file 和 node 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"node-delete", "--file", file, "--node", in.Node}
	if in.Apply {
		args = append(args, "--apply")
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) nodeUpdate(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot        string          `json:"projectRoot"`
		File               string          `json:"file"`
		Node               string          `json:"node"`
		Name               string          `json:"name"`
		Active             *bool           `json:"active"`
		Position           json.RawMessage `json:"position"`
		Rotation           json.RawMessage `json:"rotation"`
		Scale              json.RawMessage `json:"scale"`
		Layer              *int            `json:"layer"`
		Mobility           *int            `json:"mobility"`
		Parent             string          `json:"parent"`
		SiblingIndex       *int            `json:"siblingIndex"`
		KeepWorldTransform *bool           `json:"keepWorldTransform"`
		WorldPosition      json.RawMessage `json:"worldPosition"`
		WorldRotation      json.RawMessage `json:"worldRotation"`
		WorldScale         json.RawMessage `json:"worldScale"`
		Apply              bool            `json:"apply"`
		Force              bool            `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" {
		return "", errors.New("file 和 node 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"node-update", "--file", file, "--node", in.Node}
	if strings.TrimSpace(in.Name) != "" {
		args = append(args, "--name", in.Name)
	}
	if in.Active != nil {
		args = append(args, "--active", fmt.Sprint(*in.Active))
	}
	if in.Layer != nil {
		args = append(args, "--layer", fmt.Sprint(*in.Layer))
	}
	if in.Mobility != nil {
		args = append(args, "--mobility", fmt.Sprint(*in.Mobility))
	}
	if strings.TrimSpace(in.Parent) != "" {
		args = append(args, "--parent", in.Parent)
	}
	if in.SiblingIndex != nil {
		args = append(args, "--sibling-index", fmt.Sprint(*in.SiblingIndex))
	}
	if in.KeepWorldTransform != nil {
		args = append(args, "--keep-world-transform", fmt.Sprint(*in.KeepWorldTransform))
	}
	for _, item := range []struct {
		name string
		raw  json.RawMessage
	}{
		{"position", in.Position},
		{"rotation", in.Rotation},
		{"scale", in.Scale},
		{"world-position", in.WorldPosition},
		{"world-rotation", in.WorldRotation},
		{"world-scale", in.WorldScale},
	} {
		if len(item.raw) == 0 {
			continue
		}
		path, err := writeTempJSON(item.raw)
		if err != nil {
			return "", err
		}
		defer os.Remove(path)
		args = append(args, fmt.Sprintf("--%s-file", item.name), path)
	}
	if in.Apply {
		args = append(args, "--apply")
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) componentAdd(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string          `json:"projectRoot"`
		File        string          `json:"file"`
		Node        string          `json:"node"`
		Type        string          `json:"type"`
		Properties  json.RawMessage `json:"properties"`
		Apply       bool            `json:"apply"`
		Force       bool            `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" || strings.TrimSpace(in.Type) == "" {
		return "", errors.New("file、node、type 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"component-add", "--file", file, "--node", in.Node, "--type", in.Type}
	if len(in.Properties) > 0 {
		path, err := writeTempJSON(in.Properties)
		if err != nil {
			return "", err
		}
		defer os.Remove(path)
		args = append(args, "--props-file", path)
	}
	if in.Apply {
		args = append(args, "--apply")
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) componentDelete(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
		Node        string `json:"node"`
		Component   string `json:"component"`
		Apply       bool   `json:"apply"`
		Force       bool   `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" || strings.TrimSpace(in.Component) == "" {
		return "", errors.New("file、node、component 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"component-delete", "--file", file, "--node", in.Node, "--component", in.Component}
	if in.Apply {
		args = append(args, "--apply")
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) prefabCreate(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
		Node        string `json:"node"`
		Out         string `json:"out"`
		Name        string `json:"name"`
		Force       bool   `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" || strings.TrimSpace(in.Out) == "" {
		return "", errors.New("file、node、out 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"prefab-create", "--file", file, "--node", in.Node, "--out", a.resolveFile(project, in.Out)}
	if strings.TrimSpace(in.Name) != "" {
		args = append(args, "--name", in.Name)
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) prefabUnpack(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		ProjectRoot string `json:"projectRoot"`
		File        string `json:"file"`
		Node        string `json:"node"`
		Apply       bool   `json:"apply"`
		Force       bool   `json:"force"`
	}
	if err := decode(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.File) == "" || strings.TrimSpace(in.Node) == "" {
		return "", errors.New("file 和 node 不能为空")
	}
	project := a.resolveProject(in.ProjectRoot)
	file := a.resolveFile(project, in.File)
	args := []string{"prefab-unpack", "--file", file, "--node", in.Node}
	if in.Apply {
		args = append(args, "--apply")
	}
	if in.Force {
		args = append(args, "--force")
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return a.runCLI(ctx, args...)
}

func (a *app) scriptIndex(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "scripts", project: true,
		scalars: map[string]string{"class": "class", "cid": "cid", "path": "path"},
	})
}

func (a *app) assetRefs(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "refs", project: true,
		paths:   map[string]string{"file": "file"},
		scalars: map[string]string{"uuid": "uuid", "path": "path", "scope": "scope"},
	})
}

func (a *app) validate(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "validate", project: true,
		paths: map[string]string{"file": "file"},
		bools: map[string]string{"strict": "strict"},
	})
}

func (a *app) assetGet(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd:     "asset-get",
		paths:   map[string]string{"file": "file"},
		scalars: map[string]string{"prop": "prop"},
	})
}

func (a *app) assetSet(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd:     "asset-set",
		paths:   map[string]string{"file": "file"},
		json:    map[string]string{"value": "value"},
		scalars: map[string]string{"prop": "prop"},
		bools:   map[string]string{"create": "create", "apply": "apply", "force": "force"},
	})
}

func (a *app) assetReplace(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "asset-replace", project: true,
		scalars: map[string]string{"from": "from", "to": "to", "scope": "scope"},
		bools:   map[string]string{"apply": "apply", "force": "force"},
	})
}

func (a *app) batch(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "batch", project: true,
		json:    map[string]string{"ops": "ops"},
		scalars: map[string]string{"maxChanges": "max-changes"},
		bools:   map[string]string{"apply": "apply", "force": "force", "stopOnError": "stop-on-error"},
	})
}

func (a *app) diff(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd:     "diff",
		paths:   map[string]string{"fileA": "file-a", "fileB": "file-b"},
		scalars: map[string]string{"maxChanges": "max-changes"},
	})
}

func (a *app) sceneCreate(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "scene-create", project: true,
		paths:   map[string]string{"out": "out"},
		scalars: map[string]string{"name": "name", "layer": "layer"},
		bools:   map[string]string{"force": "force"},
	})
}

func (a *app) sceneCopy(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "scene-copy", project: true,
		paths:   map[string]string{"from": "from", "to": "to"},
		scalars: map[string]string{"name": "name"},
		bools:   map[string]string{"force": "force"},
	})
}

func (a *app) sceneRename(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "scene-rename", project: true,
		paths:   map[string]string{"from": "from", "to": "to"},
		scalars: map[string]string{"name": "name"},
		bools:   map[string]string{"force": "force"},
	})
}

func (a *app) backups(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "backups", project: true,
		paths:   map[string]string{"file": "file"},
		scalars: map[string]string{"action": "action", "backup": "backup"},
	})
}

func (a *app) prefabInstantiate(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "prefab-instantiate", project: true,
		paths:   map[string]string{"file": "file", "prefab": "prefab"},
		scalars: map[string]string{"parent": "parent", "name": "name"},
		bools:   map[string]string{"unpacked": "unpacked", "apply": "apply", "force": "force"},
	})
}

func (a *app) prefabApply(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "prefab-apply", project: true,
		paths:   map[string]string{"file": "file", "prefab": "prefab"},
		scalars: map[string]string{"node": "node"},
		bools:   map[string]string{"apply": "apply", "force": "force"},
	})
}

func (a *app) prefabRevert(ctx context.Context, raw json.RawMessage) (string, error) {
	return a.forward(ctx, raw, forwardSpec{
		cmd: "prefab-revert", project: true,
		paths:   map[string]string{"file": "file", "prefab": "prefab"},
		scalars: map[string]string{"node": "node"},
		bools:   map[string]string{"apply": "apply", "force": "force"},
	})
}

func main() {
	a := &app{}
	tools := map[string]extension.ToolFunc{
		"cocos_list":               a.list,
		"cocos_summary":            a.summary,
		"cocos_nodes":              a.nodes,
		"cocos_component_get":      a.componentGet,
		"cocos_component_set":      a.componentSet,
		"cocos_asset_resolve":      a.assetResolve,
		"cocos_node_create":        a.nodeCreate,
		"cocos_node_delete":        a.nodeDelete,
		"cocos_node_update":        a.nodeUpdate,
		"cocos_component_add":      a.componentAdd,
		"cocos_component_delete":   a.componentDelete,
		"cocos_prefab_create":      a.prefabCreate,
		"cocos_prefab_unpack":      a.prefabUnpack,
		"cocos_script_index":       a.scriptIndex,
		"cocos_asset_refs":         a.assetRefs,
		"cocos_validate":           a.validate,
		"cocos_asset_get":          a.assetGet,
		"cocos_asset_set":          a.assetSet,
		"cocos_asset_replace":      a.assetReplace,
		"cocos_batch":              a.batch,
		"cocos_diff":               a.diff,
		"cocos_scene_create":       a.sceneCreate,
		"cocos_scene_copy":         a.sceneCopy,
		"cocos_scene_rename":       a.sceneRename,
		"cocos_backups":            a.backups,
		"cocos_prefab_instantiate": a.prefabInstantiate,
		"cocos_prefab_apply":       a.prefabApply,
		"cocos_prefab_revert":      a.prefabRevert,
	}
	if err := extension.Serve(context.Background(), a, extension.Options{
		Name:    pluginName,
		Version: pluginVersion,
		Tools:   tools,
		Logger:  log.New(os.Stderr, "cocos-project: ", log.LstdFlags),
	}); err != nil {
		log.Printf("cocos-project: serve: %v", err)
		os.Exit(1)
	}
}
