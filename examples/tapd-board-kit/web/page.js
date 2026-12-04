"use strict";

// A board page. Data comes from the runtime over the broker when the host
// exposes one; until then the page renders a sample so the surface itself can
// be reviewed. Both paths produce the same shape, so swapping the source is
// one function.
const SAMPLE = [
  { id: "1137", title: "登录态过期后跳到空白页", owner: "林可", status: "in_progress", priority: "高", updated: "3 小时前" },
  { id: "1142", title: "看板列宽在窄屏下塌陷", owner: "周野", status: "open", priority: "中", updated: "昨天" },
  { id: "1149", title: "导出 CSV 缺少负责人列", owner: "林可", status: "open", priority: "中", updated: "昨天" },
  { id: "1151", title: "按迭代过滤时不刷新计数", owner: "陈一", status: "resolved", priority: "低", updated: "2 天前" },
  { id: "1156", title: "需求详情页图片懒加载失败", owner: "周野", status: "in_progress", priority: "高", updated: "4 天前" },
];

const COLUMNS = [
  { key: "open", label: "待处理" },
  { key: "in_progress", label: "进行中" },
  { key: "resolved", label: "已完成" },
];

const boardEl = document.getElementById("board");
const metaEl = document.getElementById("meta");
const filterEl = document.getElementById("filter");
const reloadEl = document.getElementById("reload");
const originEl = document.getElementById("origin");

let stories = [];
let source = "sample";

// The broker bridge, when the host injects it. Kept behind one function so the
// page never assumes it exists.
async function load() {
  const rpc = window.reasonix && window.reasonix.rpc;
  if (typeof rpc === "function") {
    const result = await rpc("tapd.stories", { limit: 50 });
    source = "broker";
    return Array.isArray(result) ? result : (result && result.stories) || [];
  }
  source = "sample";
  return SAMPLE;
}

function matches(story, query) {
  if (!query) return true;
  const hay = (story.id + " " + story.title + " " + story.owner).toLowerCase();
  return hay.includes(query.toLowerCase());
}

function card(story) {
  const el = document.createElement("article");
  el.className = "card";
  const title = document.createElement("h3");
  title.textContent = story.title;
  const foot = document.createElement("p");
  foot.className = "card-meta";
  const owner = document.createElement("span");
  owner.className = "owner";
  owner.textContent = story.owner;
  const id = document.createElement("span");
  id.className = "id";
  id.textContent = "#" + story.id;
  const updated = document.createElement("span");
  updated.className = "updated";
  updated.textContent = story.updated;
  foot.append(owner, id, updated);
  el.append(title, foot);
  if (story.priority === "高") el.classList.add("prio-high");
  return el;
}

function render() {
  const query = filterEl.value.trim();
  boardEl.textContent = "";
  let shown = 0;
  for (const column of COLUMNS) {
    const items = stories.filter((s) => s.status === column.key && matches(s, query));
    shown += items.length;
    const section = document.createElement("section");
    section.className = "column";
    const head = document.createElement("header");
    const name = document.createElement("span");
    name.textContent = column.label;
    const count = document.createElement("span");
    count.className = "count";
    count.textContent = String(items.length);
    head.append(name, count);
    section.append(head);
    if (items.length === 0) {
      const empty = document.createElement("p");
      empty.className = "empty";
      empty.textContent = query ? "没有匹配的项" : "暂无";
      section.append(empty);
    }
    for (const story of items) section.append(card(story));
    boardEl.append(section);
  }
  const label = source === "broker" ? "来自 broker" : "示例数据 — 运行时没有应答";
  metaEl.textContent = `${shown} 条 · ${label}`;
}

async function refresh() {
  reloadEl.disabled = true;
  try {
    stories = await load();
    render();
  } catch (err) {
    metaEl.textContent = "加载失败：" + (err && err.message ? err.message : String(err));
  } finally {
    reloadEl.disabled = false;
  }
}

filterEl.addEventListener("input", render);
reloadEl.addEventListener("click", refresh);
originEl.textContent = location.origin;
refresh();
