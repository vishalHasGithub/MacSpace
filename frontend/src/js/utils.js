// Safe DOM & formatting helpers. Never use innerHTML with untrusted filesystem strings.

export function el(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") {
      node.className = v;
    } else if (k === "text") {
      node.textContent = String(v);
    } else if (k.startsWith("on") && typeof v === "function") {
      node.addEventListener(k.slice(2).toLowerCase(), v);
    } else if (k === "checked" || k === "disabled" || k === "selected") {
      node[k] = Boolean(v);
    } else {
      node.setAttribute(k, String(v));
    }
  }
  const list = Array.isArray(children) ? children : [children];
  for (const c of list) {
    if (c === null || c === undefined || c === false) continue;
    node.appendChild(typeof c === "string" || typeof c === "number" ? document.createTextNode(String(c)) : c);
  }
  return node;
}

export function clear(node) {
  while (node.firstChild) node.removeChild(node.firstChild);
}

export function fmtBytes(bytes) {
  const b = Number(bytes) || 0;
  if (b <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let idx = 0;
  let val = b;
  // Use decimal GB/MB matching macOS Finder display convention.
  while (val >= 1000 && idx < units.length - 1) {
    val /= 1000;
    idx++;
  }
  const digits = idx === 0 ? 0 : val >= 100 ? 0 : val >= 10 ? 1 : 2;
  return `${val.toFixed(digits)} ${units[idx]}`;
}

export function fmtDate(iso) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 1971) return "—";
  return d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

export function fmtNum(n) {
  return (Number(n) || 0).toLocaleString();
}

export function riskBadge(risk) {
  switch (risk) {
    case "LOW_RISK":
      return el("span", { class: "badge badge-low", text: "Low Risk" });
    case "REVIEW_REQUIRED":
      return el("span", { class: "badge badge-review", text: "Review Required" });
    case "PROTECTED":
      return el("span", { class: "badge badge-protected", text: "Protected" });
    default:
      return el("span", { class: "badge badge-neutral", text: "Unknown" });
  }
}

export const CATEGORY_COLORS = {
  applications: "#0071e3",
  documents: "#2b90d9",
  ebooks: "#30b0c7",
  images: "#34c759",
  videos: "#af52de",
  audio: "#ff2d55",
  design_creative: "#ff6482",
  models_3d: "#bf5af2",
  fonts: "#8e8e93",
  games: "#ff375f",
  backups: "#5ac8fa",
  ai_models: "#5e5ce6",
  databases_data: "#409cff",
  mail_messages: "#0a84ff",
  downloads: "#5856d6",
  archives: "#a2845e",
  installers: "#ff9500",
  application_caches: "#ff9f0a",
  application_support: "#64d2ff",
  developer_tools: "#00c7be",
  virtual_machines: "#ff3b30",
  containers: "#8e8e93",
  logs: "#ffcc00",
  temporary_files: "#ffd60a",
  trash: "#636366",
  cloud_managed: "#32ade6",
  system_files: "#48484a",
  unknown: "#aeaeb2",
};

const dynamicColors = {};

export function registerCategoryColors(categories) {
  for (const c of categories || []) {
    if (c && c.id && c.color) {
      dynamicColors[c.id] = c.color;
    }
  }
}

export function catColor(cat) {
  return dynamicColors[cat] || CATEGORY_COLORS[cat] || "#aeaeb2";
}

export function toast(message, kind = "ok") {
  const region = document.getElementById("toast-region");
  if (!region) return;
  const node = el("div", { class: `toast ${kind}`, text: message });
  region.appendChild(node);
  setTimeout(() => node.remove(), 4200);
}
