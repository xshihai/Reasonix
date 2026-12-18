"use strict";
const $ = (id) => document.getElementById(id);
const labels = { story: "需求", bug: "缺陷", task: "任务" };
const statusLabels = {
  planning: "规划中", developing: "开发中", tested: "已测试", released: "已发布",
  rejected: "已拒绝", closed: "已关闭", resolved: "已实现", verified: "已验证",
  new: "新", reopened: "重新打开", in_progress: "接受处理",
  open: "未开始", progressing: "进行中", done: "已完成",
};
let page = 1, current = null, request = 0, projectRequest = 0, pending = 0;
const statusOptions = new Map(), priorityOptions = new Map(), statusToneByName = new Map();
function busy(on) { pending = Math.max(0, pending + (on ? 1 : -1)); $("loading").hidden = pending === 0; }
function statusText(item) {
  const raw = item && item.status ? item.status : "";
  if (item && item.statusLabel) return item.statusLabel;
  if (statusLabels[raw]) return statusLabels[raw];
  const custom = /^status_(\d+)$/.exec(raw);
  return custom ? "状态 " + custom[1] : "未知状态";
}
function statusTone(item) {
  const label = statusText(item);
  if (!statusToneByName.has(label)) {
    const used = new Set(statusToneByName.values());
    let hash = 0;
    for (const char of label) hash = (hash * 31 + char.codePointAt(0)) >>> 0;
    let tone = (hash % 10) + 1;
    while (used.has(tone)) tone = (tone % 10) + 1;
    statusToneByName.set(label, tone);
  }
  return "tone-" + statusToneByName.get(label);
}
const statusSelected = new Set();
const filterKey = "reasonix.tapd.filters.v1";
let savedWorkspace = "", savedPriority = "";
function readFilters() {
  try {
    const raw = window.localStorage && window.localStorage.getItem(filterKey);
    const data = raw ? JSON.parse(raw) : null;
    return data && typeof data === "object" ? data : null;
  } catch { return null; }
}
function writeFilters() {
  try {
    if (!window.localStorage) return;
    window.localStorage.setItem(filterKey, JSON.stringify({
      workspaceId: $("project").value,
      statuses: Array.from(statusSelected),
      priorityLabel: $("priority-filter").value,
    }));
  } catch {}
}
function restoreFilters() {
  const saved = readFilters();
  if (!saved) return;
  if (Array.isArray(saved.statuses)) {
    for (const value of saved.statuses) if (typeof value === "string" && value) statusSelected.add(value);
  }
  if (typeof saved.priorityLabel === "string") {
    savedPriority = saved.priorityLabel;
    $("priority-filter").value = savedPriority;
  }
  if (typeof saved.workspaceId === "string") savedWorkspace = saved.workspaceId;
  updateStatusToggle();
}
const priorityRanks = {
  "紧急": 8, "最高": 8, "urgent": 8, "高": 7, "high": 7, "较高": 6,
  "中": 5, "medium": 5, "middle": 5, "较低": 4,
  "低": 3, "low": 3, "最低": 2, "nice": 2,
};
function priorityRank(value) {
  const text = String(value || "").trim();
  if (!text) return 1;
  const number = Number(text);
  if (Number.isInteger(number) && number >= 1) return Math.min(8, Math.max(1, 9 - number));
  return priorityRanks[text.toLowerCase()] || priorityRanks[text] || 5;
}
function rpc(method, args) {
  if (!window.reasonix || typeof window.reasonix.rpc !== "function") return Promise.reject(new Error("请从 Reasonix 工作台打开此页面"));
  return window.reasonix.rpc(method, args);
}
function node(tag, className, text) { const e = document.createElement(tag); e.className = className; e.textContent = text; return e; }
function notice(text) { $("notice").textContent = text; $("notice").hidden = !text; }
function errorText(err) { return err && err.message ? err.message : "请求失败，请检查网络、配置和权限"; }
function openLink(raw) {
  const url = String(raw || "").trim();
  if (!/^https?:\/\//i.test(url)) return;
  if (!window.reasonix || typeof window.reasonix.openBrowser !== "function") return;
  Promise.resolve(window.reasonix.openBrowser(url)).catch(err => notice("打开链接失败：" + errorText(err)));
}
function escapeHtml(text) {
  return String(text).replace(/[&<>"']/g, char => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[char]);
}
function filterValues() {
  return {
    workspaceId: $("project").value,
    status: Array.from(statusSelected).join("|"),
    priorityLabel: $("priority-filter").value,
  };
}
function fillSelect(select, options, allLabel) {
  const keep = select.value;
  select.textContent = "";
  select.append(node("option", "", allLabel));
  select.firstChild.value = "";
  for (const [value, label] of options) {
    const option = node("option", "", label); option.value = value; select.append(option);
  }
  select.value = options.has(keep) ? keep : "";
}
function updateStatusToggle() {
  const names = Array.from(statusSelected, value => statusOptions.get(value) || value);
  $("status-toggle").textContent = names.length ? names.join("、") : "全部状态";
}
function fillStatusMenu(options) {
  const menu = $("status-menu"), boxes = [];
  menu.textContent = "";
  // Checked state is a draft while the menu is open: nothing is applied or
  // fetched until 确定, so multi-selecting never fires a request per tick.
  const draft = new Set(statusSelected);
  const all = document.createElement("label");
  all.className = "multiselect-option";
  const allBox = document.createElement("input");
  allBox.type = "checkbox";
  allBox.checked = draft.size === 0;
  all.append(allBox);
  all.append(node("span", "", "全部状态"));
  menu.append(all);
  allBox.addEventListener("change", () => {
    if (!allBox.checked) return;
    draft.clear();
    for (const box of boxes) box.checked = false;
  });
  const entries = new Map(options);
  for (const value of draft) if (!entries.has(value)) entries.set(value, value);
  for (const [value, label] of entries) {
    const row = document.createElement("label");
    row.className = "multiselect-option";
    const box = document.createElement("input");
    box.type = "checkbox"; box.value = value; box.checked = draft.has(value);
    row.append(box); row.append(node("span", "", label)); menu.append(row);
    box.addEventListener("change", () => {
      if (box.checked) { draft.add(value); allBox.checked = false; }
      else draft.delete(value);
      if (!boxes.some(entry => entry.checked)) allBox.checked = true;
    });
    boxes.push(box);
  }
  const foot = document.createElement("div");
  foot.className = "multiselect-foot";
  const apply = document.createElement("button");
  apply.type = "button"; apply.className = "multiselect-apply primary"; apply.textContent = "确定";
  apply.addEventListener("click", () => {
    statusSelected.clear();
    for (const value of draft) statusSelected.add(value);
    updateStatusToggle(); writeFilters();
    menu.hidden = true;
    $("status-toggle").setAttribute("aria-expanded", "false");
    $("detail").hidden = true; $("list-view").hidden = false; load(1);
  });
  foot.append(apply); menu.append(foot);
  updateStatusToggle();
}
function rememberOptions(items) {
  for (const item of items) {
    if (item.status) statusOptions.set(item.status, statusText(item));
    if (item.priority) priorityOptions.set(item.priority, item.priority);
  }
  fillStatusMenu(statusOptions);
  if (savedPriority && !priorityOptions.has(savedPriority)) priorityOptions.set(savedPriority, savedPriority);
  fillSelect($("priority-filter"), priorityOptions, "全部优先级");
  if (savedPriority && priorityOptions.has(savedPriority)) $("priority-filter").value = savedPriority;
  savedPriority = "";
}
async function loadProjects() {
  const seq = ++projectRequest;
  busy(true);
  $("project-reload").disabled = true;
  try {
    const data = await rpc("tapd.projects", {});
    if (seq !== projectRequest) return;
    const projects = Array.isArray(data.projects) ? data.projects : [];
    const select = $("project"), keep = savedWorkspace || select.value;
    select.textContent = "";
    select.append(node("option", "", "全部项目"));
    select.firstChild.value = "";
    for (const p of projects) {
      const option = node("option", "", p.name || p.id); option.value = p.id; select.append(option);
    }
    select.value = projects.some(p => p.id === keep) ? keep : "";
    savedWorkspace = "";
  } catch (err) {
    if (seq === projectRequest) notice("项目列表加载失败：" + errorText(err));
  } finally { busy(false); if (seq === projectRequest) $("project-reload").disabled = false; }
}
async function load(target) {
  const seq = ++request;
  busy(true);
  const filters = filterValues();
  $("list").textContent = "";
  $("reload").disabled = $("prev").disabled = $("next").disabled = true;
  notice(""); $("meta").textContent = "正在加载…";
  try {
    const data = await rpc("tapd.work", {page: target, limit: 30, ...filters});
    if (seq !== request) return;
    page = target; $("list").textContent = "";
    const items = Array.isArray(data.items) ? data.items : [];
    rememberOptions(items);
    for (const item of items) {
      const card = node("article", "story", "");
      const header = node("div", "story-head", "");
      header.append(node("span", "badge", labels[item.type] || "工作"));
      if (item.priority) header.append(node("span", "badge priority-" + priorityRank(item.priority), item.priority));
      header.append(node("span", "story-title", item.title || "（无标题）"));
      header.append(node("span", "badge " + statusTone(item), statusText(item))); card.append(header);
      card.setAttribute("role", "button");
      card.setAttribute("tabindex", "0");
      card.addEventListener("click", () => openItem(item));
      card.addEventListener("keydown", (event) => {
        if (event.key === "Enter" || event.key === " ") { event.preventDefault(); openItem(item); }
      });
      card.append(node("p", "story-meta", item.modified || ""));
      if (item.summary) card.append(node("p", "story-summary", item.summary)); $("list").append(card);
    }
    if (!items.length) $("list").append(node("p", "empty", "本页没有符合条件的工作"));
    const scope = data.workspaceName || (filters.workspaceId ? "项目 " + filters.workspaceId : "全部项目");
    $("meta").textContent = "TAPD · " + scope + " · 本页 " + items.length + " 条（各类型分别分页）";
    $("page").textContent = "第 " + page + " 页"; $("prev").disabled = page <= 1; $("next").disabled = !data.hasMore;
  } catch (err) {
    if (seq !== request) return;
    $("list").textContent = ""; $("meta").textContent = "加载失败"; notice(errorText(err));
    $("prev").disabled = page <= 1; $("next").disabled = true;
  } finally { busy(false); if (seq === request) $("reload").disabled = false; }
}
function renderAttachments(items) {
  const section = $("detail-attachments"), list = $("attachment-list");
  list.textContent = "";
  const files = Array.isArray(items) ? items : [];
  for (const file of files) {
    const card = node("div", "attachment-card", "");
    card.append(node("span", "attachment-name", file.filename || "未命名附件"));
    const meta = node("div", "attachment-meta", [file.owner && "提交人 " + file.owner, file.created].filter(Boolean).join(" · "));
    const button = node("button", "attachment-download", "下载");
    button.type = "button";
    button.addEventListener("click", () => downloadAttachment(file, button));
    meta.append(button); card.append(meta); list.append(card);
  }
  section.hidden = files.length === 0;
}
async function downloadAttachment(file, button) {
  if (!window.reasonix || typeof window.reasonix.download !== "function") {
    notice("当前客户端不支持附件下载，请更新 Reasonix"); return;
  }
  button.disabled = true;
  try {
    const answer = await rpc("tapd.attachment_url", { workspaceId: current && current.workspaceId, id: file.id });
    const saved = await window.reasonix.download(answer.url, answer.filename || file.filename);
    notice(saved ? "已保存：" + saved : "已取消保存");
  } catch (err) { notice("下载失败：" + errorText(err)); }
  finally { button.disabled = false; }
}
async function openItem(item) {
  const seq = ++request; notice(""); busy(true);
  try {
    const detail = await rpc("tapd.item", {type:item.type, id:item.id, workspaceId:item.workspaceId || ""}); if (seq !== request) return;
    current = detail; $("detail-title").textContent = (labels[detail.type] || "工作") + " " + detail.title;
    const badges = $("detail-badges"); badges.textContent = "";
    if (detail.priority) badges.append(node("span", "badge priority-" + priorityRank(detail.priority), detail.priority));
    badges.append(node("span", "badge " + statusTone(detail), statusText(detail)));
    $("detail-meta").textContent = [detail.workspaceName && "项目 " + detail.workspaceName, detail.owner && "处理人 " + detail.owner, detail.modified].filter(Boolean).join(" · ");
    $("detail-body").innerHTML = detail.descriptionHtml || escapeHtml(detail.description || "（没有描述）");
    renderAttachments(detail.attachments);
    $("list-view").hidden = true; $("detail").hidden = false;
  } catch (err) { if (seq === request) notice("加载详情失败：" + errorText(err)); }
  finally { busy(false); }
}
async function send(mode) {
  if (!current) return; $("send").disabled = $("plan-send").disabled = true; notice("");
  try { const result = await rpc("tapd.send", {type:current.type, id:current.id, workspaceId:current.workspaceId || "", mode}); notice(result.queued ? "已发给当前会话" : "未发送：" + (result.refused || "宿主未接收")); }
  catch (err) { notice("发送失败：" + errorText(err)); }
  finally { $("send").disabled = $("plan-send").disabled = false; }
}
$("back").addEventListener("click", () => { ++request; $("detail").hidden = true; $("list-view").hidden = false; notice(""); });
$("reload").addEventListener("click", () => { $("detail").hidden = true; $("list-view").hidden = false; load(page); });
$("project-reload").addEventListener("click", () => loadProjects());
$("status-toggle").addEventListener("click", () => {
  const menu = $("status-menu");
  menu.hidden = !menu.hidden;
  $("status-toggle").setAttribute("aria-expanded", String(!menu.hidden));
});
document.addEventListener("click", (event) => {
  const target = event.target;
  if (target && typeof target.closest === "function" && target.closest("#status-filter")) return;
  const menu = $("status-menu");
  if (!menu.hidden) {
    menu.hidden = true;
    $("status-toggle").setAttribute("aria-expanded", "false");
  }
});
$("detail-body").addEventListener("click", (event) => {
  const target = event.target;
  const link = target && typeof target.closest === "function" ? target.closest("a[href]") : null;
  if (!link) return;
  event.preventDefault();
  openLink(link.getAttribute ? link.getAttribute("href") : link.href);
});
for (const id of ["project", "priority-filter"]) {
  $(id).addEventListener("change", () => { $("detail").hidden = true; $("list-view").hidden = false; writeFilters(); load(1); });
}
$("prev").addEventListener("click", () => load(page - 1)); $("next").addEventListener("click", () => load(page + 1));
$("help").addEventListener("click", () => { if (typeof $("config").showModal === "function") $("config").showModal(); else $("config").open = true; });
$("config-close").addEventListener("click", () => { if (typeof $("config").close === "function") $("config").close(); else $("config").open = false; });
$("send").addEventListener("click", () => send("")); $("plan-send").addEventListener("click", () => send("plan"));
const configFields = { token: "TAPD_ACCESS_TOKEN" };
let configuredKeys = new Set();
function secretBridge() {
  const bridge = window.reasonix && window.reasonix.secrets;
  if (!bridge || typeof bridge.status !== "function" || typeof bridge.save !== "function") throw new Error("当前 Reasonix 版本不支持页面配置，请更新客户端后重试。");
  return bridge;
}
function showConfigStatus(data) {
  configuredKeys = new Set(data.keys || []);
  for (const [id, key] of Object.entries(configFields)) {
    const configured = configuredKeys.has(key);
    $(id + "-state").textContent = configured ? "已配置（留空保留）" : "未配置";
    $(id).required = !configured;
  }
}
async function initialize() {
  try {
    restoreFilters();
    showConfigStatus(await secretBridge().status());
    if (Object.values(configFields).every(key => configuredKeys.has(key))) {
      await loadProjects(); await load(1); writeFilters();
    } else { $("meta").textContent = "请点击「设置」填写个人访问令牌"; $("prev").disabled = $("next").disabled = true; }
  } catch (err) {
    $("meta").textContent = "配置通道不可用"; $("config-status").textContent = errorText(err);
    $("config-save").disabled = true; $("prev").disabled = $("next").disabled = true;
  }
}
$("config-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!$("config-form").reportValidity()) return;
  const token = $("token").value.trim();
  if (!token) { $("config-status").textContent = "没有需要保存的修改"; return; }
  let values = { TAPD_ACCESS_TOKEN: token };
  $("config-save").disabled = true; $("config-status").textContent = "正在保存…";
  try {
    const saved = await secretBridge().save(values);
    showConfigStatus(saved); $("token").value = "";
    if (saved.restartRequired) { $("config-status").textContent = "令牌已保存。请重启 Reasonix，插件启动后会自动读取项目列表。"; return; }
    $("config-status").textContent = "令牌已保存，正在读取项目…";
    if (typeof $("config").close === "function") $("config").close(); else $("config").open = false;
    notice("令牌已保存，正在读取项目…");
    await loadProjects(); $("detail").hidden = true; $("list-view").hidden = false; await load(1); writeFilters();
    $("config-status").textContent = "令牌已保存。若列表为空，请检查令牌的项目权限。";
  } catch { $("config-status").textContent = "保存失败，请检查宿主版本、插件权限或稍后重试。"; }
  finally { values = null; $("config-save").disabled = false; }
});
initialize();
