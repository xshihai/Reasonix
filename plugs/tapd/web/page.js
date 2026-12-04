"use strict";

// The TAPD workbench page. Data comes from the runtime over window.reasonix.rpc,
// which the host injects; the page holds no credentials. "发给当前会话" asks the
// runtime to queue one prompt for the story the user clicked.

const listEl = document.getElementById("list");
const metaEl = document.getElementById("meta");
const filterEl = document.getElementById("filter");
const statusEl = document.getElementById("status");
const reloadEl = document.getElementById("reload");
const noticeEl = document.getElementById("notice");
const detailEl = document.getElementById("detail");

let result = { source: "", workspaceId: "", total: 0, stories: [] };
let current = null;

const REFUSALS = {
  submit_per_turn: "当前这一轮已经有插件发过内容了，下一轮再试。",
  submit_bytes: "内容超出单次长度限制。",
  no_session: "当前没有会话可以接收，先打开或新建一个会话。",
};

function rpc(method, args) {
  const bridge = window.reasonix && window.reasonix.rpc;
  if (typeof bridge !== "function") {
    return Promise.reject(new Error("这个页面不是从 Reasonix 工作台打开的，没有数据通道。"));
  }
  return bridge(method, args || {});
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function notice(text) {
  noticeEl.textContent = text;
  noticeEl.hidden = !text;
}

function statusOptions() {
  const seen = new Map();
  for (const story of result.stories) {
    if (story.status && !seen.has(story.status)) seen.set(story.status, story.statusLabel || story.status);
  }
  const chosen = statusEl.value;
  statusEl.textContent = "";
  statusEl.append(el("option", "", "全部状态"));
  statusEl.firstChild.value = "";
  for (const [value, label] of seen) {
    const option = el("option", "", label);
    option.value = value;
    statusEl.append(option);
  }
  statusEl.value = seen.has(chosen) ? chosen : "";
}

function row(story) {
  const item = el("article", "story");
  const head = el("div", "story-head");
  head.append(el("span", "story-id", "#" + story.id));
  const title = el("button", "story-title", story.title);
  title.type = "button";
  title.addEventListener("click", () => openDetail(story.id));
  head.append(title);
  head.append(el("span", "badge badge-" + story.status, story.statusLabel || story.status || "未知"));
  const meta = el("p", "story-meta");
  meta.append(document.createTextNode([story.owner, story.priority && "优先级 " + story.priority, story.iterationId && "迭代 " + story.iterationId, story.modified].filter(Boolean).join(" · ") || "—"));
  const send = el("button", "send", "发给当前会话");
  send.type = "button";
  send.addEventListener("click", () => sendStory(story.id, send));
  item.append(head, meta);
  if (story.summary) item.append(el("p", "story-summary", story.summary));
  const foot = el("div", "story-foot");
  const planSend = el("button", "plan-send", "用 Plan 模式发送");
  planSend.type = "button";
  planSend.addEventListener("click", () => sendStory(story.id, planSend, "plan"));
  foot.append(planSend, send);
  item.append(foot);
  return item;
}

function render() {
  const keyword = filterEl.value.trim().toLowerCase();
  listEl.textContent = "";
  const shown = result.stories.filter((story) => {
    if (statusEl.value && story.status !== statusEl.value) return false;
    return !keyword || (story.id + " " + story.title + " " + (story.summary || "")).toLowerCase().includes(keyword);
  });
  for (const story of shown) listEl.append(row(story));
  if (shown.length === 0) {
    listEl.append(el("p", "empty", result.stories.length === 0 ? "没有需求" : "没有匹配的需求"));
  }
  const origin = result.source === "tapd" ? "TAPD · 项目 " + (result.workspaceId || "?") : "示例数据 · 配置 TAPD 凭据后显示真实需求";
  metaEl.textContent = shown.length + " / " + result.total + " 条 · " + origin;
}

async function load() {
  const stories = await rpc("tapd.stories", { limit: 200 });
  result = {
    source: stories.source || "",
    workspaceId: stories.workspaceId || "",
    total: stories.total || 0,
    stories: Array.isArray(stories.stories) ? stories.stories : [],
  };
  statusOptions();
  render();
}

async function sendStory(id, button, mode) {
  const label = button ? button.textContent : "";
  if (button) {
    button.disabled = true;
    button.textContent = "发送中…";
  }
  notice("");
  try {
    const answer = await rpc("tapd.send", mode ? { id, mode } : { id });
    if (answer && answer.queued) {
      notice("已发给当前会话：#" + id);
    } else {
      notice("没有发出去：" + (REFUSALS[answer && answer.refused] || (answer && answer.refused) || "宿主未接收"));
    }
  } catch (err) {
    notice("发送失败：" + (err && err.message ? err.message : String(err)));
  } finally {
    if (button) {
      button.disabled = false;
      button.textContent = label;
    }
  }
}

async function openDetail(id) {
  try {
    const story = await rpc("tapd.story", { id });
    current = story;
    document.getElementById("detail-title").textContent = "#" + story.id + " " + story.title;
    document.getElementById("detail-meta").textContent = [
      "状态 " + (story.statusLabel || story.status || "—"),
      story.owner && "处理人 " + story.owner,
      story.priority && "优先级 " + story.priority,
      story.iterationId && "迭代 " + story.iterationId,
      story.modified && "更新于 " + story.modified,
    ].filter(Boolean).join(" · ");
    document.getElementById("detail-body").textContent = story.description || "（没有描述）";
    notice("");
    detailEl.showModal();
  } catch (err) {
    notice("打不开需求：" + (err && err.message ? err.message : String(err)));
  }
}

document.getElementById("detail-close").addEventListener("click", () => detailEl.close());
document.getElementById("detail-send").addEventListener("click", () => {
  if (!current) return;
  const id = current.id;
  detailEl.close();
  sendStory(id);
});
document.getElementById("detail-plan-send").addEventListener("click", () => {
  if (!current) return;
  const id = current.id;
  detailEl.close();
  sendStory(id, null, "plan");
});
detailEl.addEventListener("click", (event) => {
  if (event.target === detailEl) detailEl.close();
});

filterEl.addEventListener("input", render);
statusEl.addEventListener("change", render);
reloadEl.addEventListener("click", refresh);

async function refresh() {
  reloadEl.disabled = true;
  notice("");
  try {
    await load();
  } catch (err) {
    metaEl.textContent = "加载失败";
    listEl.textContent = "";
    listEl.append(el("p", "empty", err && err.message ? err.message : String(err)));
  } finally {
    reloadEl.disabled = false;
  }
}

refresh();
