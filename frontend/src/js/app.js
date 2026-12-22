import { Events } from "/wails/runtime.js";
import * as API from "../../bindings/github.com/preemynence/macspace/macspaceservice.js";
import { setSVG } from "./icons.js";
import { el, clear, fmtBytes, fmtDate, fmtNum, riskBadge, catColor, registerCategoryColors, toast } from "./utils.js";
import { animateValue, createDonutChart, createArcGauge, createTreemap, createTrendChart } from "./charts.js";

const state = {
  page: "overview",
  navSeq: 0,
  loadingText: "",
  loadingSub: "",
  meta: null,
  config: null,
  volume: null,
  volumes: [],
  scan: null,
  scanning: false,
  recs: null,
  storyChapter: 0,
  storyPlaying: false,
  storyTimer: null,
  selectedRecs: new Set(),
  selectedLarge: new Set(),
  selectedDownloads: new Set(),
  selectedDups: new Set(),
  dupResult: null,
  dupCandidateMap: {},
  dupScanning: false,
  apps: [],
  devTools: null,
  trash: null,
  scanHistory: [],
  cleanupHistory: [],
  catConfig: null,
  extFilterQuery: "",
  newExt: "",
  newExtCat: "documents",
  newCatLabel: "",
  newCatColor: "#0a84ff",
  largeFilter: { minBytes: 100 * 1000 * 1000, sort: "size", cat: "all", query: "" },
  downloadFilter: { kind: "all", minAge: 0, query: "", onlyDupes: false },
  expandedCleanupId: null,
  appQuery: "",
  explorerQuery: "",
};

const PAGE_META = {
  overview: ["Overview", "Your Mac storage at a glance"],
  "smart-scan": ["Smart Scan", "Categorized cleanup recommendations with risk levels"],
  explorer: ["Storage Explorer", "Directory breakdown, logical vs allocated size, and scan coverage"],
  "large-files": ["Large Files", "Find and review large files manually (never auto-selected)"],
  duplicates: ["Duplicate Files", "Exact byte-verified duplicates (keeps at least one copy)"],
  applications: ["Applications", "Installed macOS apps, bundle size, and recognized data"],
  downloads: ["Downloads", "Review installers, archives, and old downloads"],
  trash: ["Trash", "Read-only view of items waiting in macOS Trash"],
  "dev-tools": ["Developer Tools", "Detected SDKs, NDK dependencies, caches, and local models"],
  history: ["Cleanup History", "Local scan trends and cleanup audit records"],
  settings: ["Settings", "Preferences, exclusions, privacy, and local storage"],
};

async function init() {
  // Hydrate static local SVG icons.
  setSVG(document.getElementById("brand-icon"), "brand");
  document.querySelectorAll("[data-icon]").forEach((node) => setSVG(node, node.getAttribute("data-icon")));

  // Wire navigation & topbar actions.
  document.querySelectorAll(".nav-item").forEach((btn) => {
    btn.addEventListener("click", () => navigate(btn.getAttribute("data-page")));
  });
  document.getElementById("btn-theme-toggle").addEventListener("click", cycleTheme);
  document.getElementById("btn-quick-scan").addEventListener("click", () => runScan("quick"));
  document.getElementById("btn-deep-scan").addEventListener("click", () => runScan("deep"));
  document.getElementById("btn-custom-scan").addEventListener("click", runCustomScan);
  document.getElementById("btn-cancel-scan").addEventListener("click", () => API.CancelScan());
  document.getElementById("modal-close").addEventListener("click", closeModal);
  document.getElementById("modal-backdrop").addEventListener("click", (e) => {
    if (e.target === e.currentTarget) closeModal();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeModal();
  });

  // Subscribe to throttled live scan progress from Go.
  Events.On("macspace:scan-progress", (ev) => {
    const p = ev?.data ?? ev;
    if (!p) return;
    const banner = document.getElementById("scan-banner");
    if (p.done) {
      banner.classList.add("hidden");
      return;
    }
    banner.classList.remove("hidden");
    document.getElementById("scan-phase").textContent = p.phase || "Scanning…";
    document.getElementById("scan-stats").textContent =
      `${fmtNum(p.filesScanned)} files · ${fmtNum(p.dirsScanned)} folders · ${fmtBytes(p.allocatedBytes)}${p.permissionErrors ? ` · ${p.permissionErrors} restricted` : ""}`;
    document.getElementById("scan-current-path").textContent = p.currentPath || "";
  });

  // Initial local data load.
  try {
    const [meta, cfg, vol, vols, scanH, cleanH, catCfg] = await Promise.all([
      API.GetMeta(),
      API.GetConfig(),
      API.GetPrimaryVolume(),
      API.GetVolumes(),
      API.GetScanHistory(),
      API.GetCleanupHistory(),
      API.GetCategoryConfig(),
    ]);
    state.meta = meta;
    state.config = cfg;
    state.volume = vol;
    state.volumes = vols || [];
    state.scanHistory = scanH || [];
    state.cleanupHistory = cleanH || [];
    state.catConfig = catCfg;
    registerCategoryColors(catCfg?.categories);
    applyTheme(cfg.theme || "system");
    updateDevToolsVisibility();
  } catch (err) {
    toast("Failed to load initial system state: " + (err?.message || err), "err");
  }

  render();
}

function updateDevToolsVisibility() {
  const nav = document.getElementById("nav-dev-tools");
  const show = Boolean(state.config?.showDeveloperTools || state.meta?.hasDevTools);
  nav.classList.toggle("hidden", !show);
}

function applyTheme(theme) {
  document.documentElement.setAttribute("data-theme", theme || "system");
  const btn = document.getElementById("btn-theme-toggle");
  const icon = theme === "light" ? "sun" : theme === "dark" ? "moon" : "monitor";
  setSVG(btn, icon);
  btn.title = `Theme: ${theme || "system"} (click to cycle)`;
}

async function cycleTheme() {
  const order = ["system", "light", "dark"];
  const cur = state.config?.theme || "system";
  const next = order[(order.indexOf(cur) + 1) % order.length];
  if (!state.config) return;
  state.config.theme = next;
  applyTheme(next);
  try {
    state.config = await API.SaveConfig(state.config);
  } catch { /* ignore transient save error */ }
}

function renderScopedLoader(title, sub) {
  return el("div", { class: "tab-loader", role: "status", "aria-live": "polite" }, [
    el("div", { class: "tab-loader-ring", "aria-hidden": "true" }),
    el("div", { class: "tab-loader-title", text: title || "Updating view…" }),
    sub ? el("div", { class: "tab-loader-sub", text: sub }) : null,
    el("div", { class: "skeleton-grid", "aria-hidden": "true" }, [0, 1, 2].map(() =>
      el("div", { class: "skeleton-card" }, [
        el("div", { class: "skeleton-bar", style: "width:48%" }),
        el("div", { class: "skeleton-bar", style: "width:78%;height:18px" }),
        el("div", { class: "skeleton-bar", style: "width:62%;height:9px" }),
      ])
    )),
    el("div", { class: "skeleton-list", "aria-hidden": "true" }, [88, 72, 81].map((w) =>
      el("div", { class: "skeleton-card" }, [
        el("div", { class: "skeleton-bar", style: `width:${w}%` }),
        el("div", { class: "skeleton-bar", style: `width:${Math.max(40, w - 24)}%;height:9px` }),
      ])
    )),
  ]);
}

function showLoaderInContent(title, sub) {
  const root = document.getElementById("content");
  if (!root) return;
  clear(root);
  root.appendChild(renderScopedLoader(title, sub));
}

async function navigate(page) {
  const seq = ++state.navSeq;
  state.page = page;
  document.querySelectorAll(".nav-item").forEach((b) => {
    const active = b.getAttribute("data-page") === page;
    b.classList.toggle("active", active);
    b.setAttribute("aria-selected", String(active));
  });
  const [title, sub] = PAGE_META[page] || ["MacSpace", ""];
  document.getElementById("page-title").textContent = title;
  document.getElementById("page-subtitle").textContent = sub;

  // Determine whether this tab needs an async backend refresh before rendering.
  const loaderMap = {
    "smart-scan": !state.recs ? ["Evaluating Smart Scan rules…", "Checking recognized app caches and running processes."] : null,
    applications: state.apps.length === 0 ? ["Loading installed applications…", "Inspecting app bundles, versions, architectures, and cache sizes."] : null,
    "dev-tools": !state.devTools ? ["Detecting developer tools…", "Analyzing SDKs, NDK dependencies, caches, and local models."] : null,
    trash: ["Inspecting macOS Trash…", "Reading items waiting in ~/.Trash without modifying anything."],
    history: ["Loading local history…", "Reading scan trends and cleanup audit records from SQLite."],
    settings: ["Loading settings & categories…", "Reading preferences and custom extension mappings."],
  };

  const pending = loaderMap[page];
  if (pending) {
    showLoaderInContent(pending[0], pending[1]);
    try {
      if (page === "smart-scan") await loadRecommendations();
      if (page === "applications") await loadApplications();
      if (page === "dev-tools") await loadDevTools();
      if (page === "trash") await loadTrash();
      if (page === "history") await loadHistory();
      if (page === "settings") {
        state.catConfig = await API.GetCategoryConfig();
        registerCategoryColors(state.catConfig?.categories);
      }
    } catch { /* individual loaders already show toast */ }
    // Ignore stale response if user switched to another tab while loading.
    if (seq !== state.navSeq) return;
  }
  render();
}

async function runScan(mode, customRoot = "") {
  if (state.scanning) return;
  state.scanning = true;
  setScanButtonsDisabled(true);
  document.getElementById("scan-banner").classList.remove("hidden");
  document.getElementById("scan-phase").textContent = mode === "deep" ? "Deep scanning…" : "Quick scanning…";

  try {
    const summary = await API.StartScan(mode, customRoot);
    state.scan = summary;
    state.volume = await API.GetPrimaryVolume();
    state.scanHistory = (await API.GetScanHistory()) || [];
    // Refresh smart recommendations after scan too.
    await loadRecommendations();
    if (summary.cancelled) {
      toast("Scan cancelled. Showing partial results.", "err");
    } else {
      toast(`Scanned ${fmtNum(summary.totalFiles)} files in ${(summary.durationMs / 1000).toFixed(1)}s.`);
    }
  } catch (err) {
    toast("Scan error: " + (err?.message || err), "err");
  } finally {
    state.scanning = false;
    setScanButtonsDisabled(false);
    document.getElementById("scan-banner").classList.add("hidden");
    render();
  }
}

async function runCustomScan() {
  try {
    const dir = await API.SelectDirectory("Select Folder to Scan");
    if (!dir) return;
    await runScan("custom", dir);
  } catch (err) {
    toast("Could not open folder picker: " + (err?.message || err), "err");
  }
}

function setScanButtonsDisabled(disabled) {
  ["btn-quick-scan", "btn-deep-scan", "btn-custom-scan"].forEach((id) => {
    const b = document.getElementById(id);
    if (b) b.disabled = disabled;
  });
}

async function loadRecommendations() {
  try {
    state.recs = await API.GetRecommendations();
    state.selectedRecs.clear();
    // Only auto-select explicitly autoSelectable LOW_RISK items that are not blocked.
    for (const c of state.recs?.candidates || []) {
      if (c.autoSelectable && c.risk === "LOW_RISK" && !c.blockedReason) {
        state.selectedRecs.add(c.id);
      }
    }
  } catch (err) {
    toast("Failed to evaluate rules: " + (err?.message || err), "err");
  }
}

async function loadApplications() {
  try {
    state.apps = (await API.GetApplications()) || [];
  } catch (err) {
    toast("Failed to list applications: " + (err?.message || err), "err");
  }
}

async function loadDevTools() {
  try {
    state.devTools = await API.GetDeveloperTools();
    if (state.meta) state.meta.hasDevTools = (state.devTools.tools || []).length > 0;
    updateDevToolsVisibility();
  } catch (err) {
    toast("Failed to detect developer tools: " + (err?.message || err), "err");
  }
}

async function loadTrash() {
  try {
    state.trash = await API.GetTrashInfo();
  } catch (err) {
    toast("Failed to inspect Trash: " + (err?.message || err), "err");
  }
}

async function loadHistory() {
  try {
    const [sh, ch] = await Promise.all([API.GetScanHistory(), API.GetCleanupHistory()]);
    state.scanHistory = sh || [];
    state.cleanupHistory = ch || [];
  } catch (err) {
    toast("Failed to load history: " + (err?.message || err), "err");
  }
}

async function openCleanupReview(ids, sourceLabel) {
  if (!ids || ids.length === 0) {
    toast("Select at least one item first.", "err");
    return;
  }
  let dryRun = true;
  let permanent = false;
  let permConfirm = false;

  const rebuildModal = async () => {
    let plan;
    try {
      plan = await API.CreateCleanupPlan(ids, dryRun, permanent);
    } catch (err) {
      toast(err?.message || String(err), "err");
      return;
    }

    const body = el("div", { class: "stack" }, [
      el("div", { class: "callout callout-info" }, [
        el("strong", { text: `${plan.items.length} item(s) · Est. ${fmtBytes(plan.estimatedBytes)} · ${sourceLabel}. ` }),
        plan.reclaimableNotice,
      ]),
      el("div", { class: "row" }, [
        el("label", { class: "row" }, [
          el("input", {
            type: "checkbox",
            checked: dryRun,
            onchange: (e) => {
              dryRun = e.target.checked;
              if (dryRun) { permanent = false; permConfirm = false; }
              rebuildModal();
            },
          }),
          el("span", { text: "Dry run only (validate without moving any files)" }),
        ]),
      ]),
      el("div", { class: "row" }, [
        el("label", { class: "row" }, [
          el("input", {
            type: "checkbox",
            checked: permanent,
            disabled: dryRun,
            onchange: (e) => {
              permanent = e.target.checked;
              permConfirm = false;
              rebuildModal();
            },
          }),
          el("span", { class: permanent ? "" : "muted", text: "Permanently delete instead of moving to Trash (disabled by default)" }),
        ]),
      ]),
      permanent && !dryRun ? el("div", { class: "callout callout-danger" }, [
        el("label", { class: "row" }, [
          el("input", {
            type: "checkbox",
            checked: permConfirm,
            onchange: (e) => { permConfirm = e.target.checked; execBtn.disabled = !permConfirm; },
          }),
          el("strong", { text: "I understand permanent deletion bypasses Trash and cannot be undone." }),
        ]),
      ]) : null,
      el("div", { class: "table-wrap", style: "max-height:240px;overflow-y:auto;border:1px solid var(--border);border-radius:8px;" }, [
        el("table", {}, [
          el("thead", {}, el("tr", {}, [el("th", { text: "Item" }), el("th", { text: "Risk" }), el("th", { class: "num", text: "Est. Size" })])),
          el("tbody", {}, plan.items.map((it) =>
            el("tr", {}, [
              el("td", {}, [el("div", { text: it.displayName }), el("div", { class: "tiny mono", text: it.path })]),
              el("td", {}, riskBadge(it.risk)),
              el("td", { class: "num", text: fmtBytes(it.allocatedSize) }),
            ])
          )),
        ]),
      ]),
    ]);

    const execBtn = el("button", {
      class: permanent && !dryRun ? "btn btn-danger" : "btn btn-primary",
      disabled: permanent && !dryRun && !permConfirm,
      text: dryRun ? "Run Dry Run" : permanent ? "Permanently Delete" : "Move to Trash",
      onclick: async () => {
        execBtn.disabled = true;
        execBtn.textContent = "Working…";
        try {
          const res = await API.ExecuteCleanupPlan(plan.planId, true, permConfirm);
          if (res.volumeAfter) state.volume = res.volumeAfter;
          state.cleanupHistory = (await API.GetCleanupHistory()) || [];
          showCleanupOutcome(res);
          await loadRecommendations();
          render();
        } catch (err) {
          toast("Cleanup failed: " + (err?.message || err), "err");
          closeModal();
        }
      },
    });

    openModal("Review Immutable Cleanup Plan", body, [
      el("button", { class: "btn btn-secondary", text: "Cancel", onclick: closeModal }),
      execBtn,
    ]);
  };

  await rebuildModal();
}

function showCleanupOutcome(res) {
  const body = el("div", { class: "stack" }, [
    el("div", { class: res.failedCount > 0 ? "callout callout-warn" : "callout callout-info" }, [
      el("strong", { text: `${res.dryRun ? "Dry run complete" : "Cleanup complete"}: ` }),
      `${res.succeededCount} succeeded, ${res.failedCount} failed, ${res.skippedCount} skipped. ${res.notice || ""}`,
    ]),
    el("div", { class: "table-wrap", style: "max-height:260px;overflow-y:auto;" }, [
      el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Item" }), el("th", { text: "Status" }), el("th", { text: "Detail" })])),
        el("tbody", {}, (res.outcomes || []).map((o) =>
          el("tr", {}, [
            el("td", { text: o.displayName }),
            el("td", {}, el("span", {
              class: o.status === "succeeded" || o.status === "dry_run_ok" ? "badge badge-low" : o.status === "skipped" ? "badge badge-review" : "badge badge-protected",
              text: o.status,
            })),
            el("td", { class: "muted", text: o.message || "" }),
          ])
        )),
      ]),
    ]),
  ]);
  openModal("Cleanup Summary", body, [el("button", { class: "btn btn-primary", text: "Done", onclick: closeModal })]);
}

function openModal(title, bodyNode, footerButtons) {
  document.getElementById("modal-title").textContent = title;
  const mb = document.getElementById("modal-body");
  const mf = document.getElementById("modal-footer");
  clear(mb);
  clear(mf);
  mb.appendChild(bodyNode);
  footerButtons.forEach((b) => mf.appendChild(b));
  document.getElementById("modal-backdrop").classList.remove("hidden");
}

function closeModal() {
  document.getElementById("modal-backdrop").classList.add("hidden");
}

async function reveal(path) {
  try {
    await API.RevealInFinder(path);
  } catch (err) {
    toast("Reveal in Finder failed: " + (err?.message || err), "err");
  }
}

function render() {
  const root = document.getElementById("content");
  clear(root);
  if (state.page !== "overview" && state.storyTimer) {
    clearInterval(state.storyTimer);
    state.storyTimer = null;
    state.storyPlaying = false;
  }
  let view;
  switch (state.page) {
    case "overview": view = renderOverview(); break;
    case "smart-scan": view = renderSmartScan(); break;
    case "explorer": view = renderExplorer(); break;
    case "large-files": view = renderLargeFiles(); break;
    case "duplicates": view = renderDuplicates(); break;
    case "applications": view = renderApplications(); break;
    case "downloads": view = renderDownloads(); break;
    case "trash": view = renderTrash(); break;
    case "dev-tools": view = renderDevTools(); break;
    case "history": view = renderHistory(); break;
    case "settings": view = renderSettings(); break;
  }
  if (view) {
    view.classList.add("view-enter");
    root.appendChild(view);
  }
}

function toggleStoryPlay() {
  if (state.storyPlaying) {
    clearInterval(state.storyTimer);
    state.storyTimer = null;
    state.storyPlaying = false;
    render();
    return;
  }
  state.storyPlaying = true;
  state.storyTimer = setInterval(() => {
    state.storyChapter = (state.storyChapter + 1) % 3;
    if (state.page === "overview") render();
  }, 4800);
  render();
}

function jumpForCategory(cat) {
  if (cat === "developer_tools" || cat === "ai_models") return navigate("dev-tools");
  if (cat === "applications") return navigate("applications");
  if (cat === "downloads" || cat === "installers" || cat === "archives") return navigate("downloads");
  if (cat === "application_caches" || cat === "logs" || cat === "temporary_files") return navigate("smart-scan");
  if (cat === "trash") return navigate("trash");
  return navigate("explorer");
}

function detectUserProfile(cats) {
  const top = (cats || []).find((c) => !["system_files", "application_support", "application_caches", "containers", "unknown"].includes(c.category));
  switch (top?.category) {
    case "developer_tools":
      return { name: "Developer & Builder", tip: "SDKs, package caches, and build folders shape your disk most. Check Developer Tools for unused NDKs/caches." };
    case "images":
      return { name: "Photographer & Visual Creator", tip: "RAW shoots, Lightroom previews, and photo libraries lead your disk. Never delete Photos or RAW originals blindly." };
    case "videos":
      return { name: "Video Producer & Editor", tip: "Cinema footage and render files dominate. Clearing Adobe/Final Cut render caches recovers big space safely." };
    case "audio":
      return { name: "Music & Audio Creator", tip: "Lossless stems and virtual instrument libraries lead your Mac. Review unused sound packs inside your DAW." };
    case "design_creative":
      return { name: "Designer & Creative", tip: "Layered PSD/AI/Figma files and Adobe Media Cache shape your storage." };
    case "models_3d":
      return { name: "3D Artist & CAD Engineer", tip: "Meshes, textures, and CAD assemblies dominate. Archive finished projects externally when ready." };
    case "games":
      return { name: "Gamer & Entertainer", tip: "Game libraries (Steam, Epic, etc.) are your largest bucket. Uninstall older titles from their launcher." };
    case "ai_models":
      return { name: "AI & ML Explorer", tip: "Local model weights (GGUF/Ollama/HuggingFace) grow quickly. Review unused models before removing." };
    case "databases_data":
      return { name: "Data & Research User", tip: "Datasets and local databases lead your storage. Compress or archive finished datasets." };
    case "backups":
      return { name: "Device Backup Heavy", tip: "Old iPhone/iPad backups in MobileSync can quietly take tens of gigabytes. Manage them safely via Finder." };
    case "ebooks":
    case "documents":
      return { name: "Student & Everyday Pro", tip: "Documents, PDFs, and eBooks lead your Mac — check Downloads & Duplicates for easy safe wins." };
    default:
      return { name: "Everyday Mac User", tip: "Apps, downloads, and temporary caches drive most usage. Start with Smart Scan for safe quick wins." };
  }
}

function buildStoryChapters(vol, s, totalCaches) {
  const cats = s?.categories || [];
  const top1 = cats[0];
  const top2 = cats[1];
  const profile = detectUserProfile(cats);
  const usedPct = vol?.usedPercent || 0;
  const freeBytes = vol?.availableBytes || 0;
  const headroomPct = vol?.totalBytes > 0 ? (freeBytes / vol.totalBytes) * 100 : 0;
  const healthColor = headroomPct < 15 ? "var(--red)" : headroomPct < 25 ? "var(--amber)" : "var(--green)";
  const healthStatus = headroomPct < 15 ? "Low Space" : headroomPct < 25 ? "Getting Tight" : "Healthy";

  const ruleLow = state.recs?.totalLowRiskBytes || 0;
  const ruleReview = state.recs?.totalReviewBytes || 0;
  const dlCount = s?.downloads?.length || 0;
  const apfsSaved = s && s.logicalBytes > s.allocatedBytes ? s.logicalBytes - s.allocatedBytes : 0;
  const restricted = s?.coverage?.permissionErrors || 0;

  const ch1Copy = top1
    ? `Profile: ${profile.name}. Your ${fmtBytes(vol?.totalBytes || 0)} Mac is ${usedPct.toFixed(1)}% full with ${fmtBytes(freeBytes)} free. ${top1.label} (${fmtBytes(top1.allocatedSize)})${top2 ? ` and ${top2.label} (${fmtBytes(top2.allocatedSize)})` : ""} lead what we scanned. ${profile.tip}`
    : `Your ${fmtBytes(vol?.totalBytes || 0)} Mac has ${fmtBytes(freeBytes)} free (${usedPct.toFixed(1)}% used). Run a scan to uncover what drives it.`;

  const ch2Copy = `${fmtBytes(ruleLow)} is verified Low Risk by strict JSON rules and ready to review in Smart Scan.` +
    (totalCaches > ruleLow ? ` We also spotted ${fmtBytes(totalCaches)} across all Application Caches` : "") +
    (ruleReview > 0 ? ` plus ${fmtBytes(ruleReview)} marked Review Required.` : ".") +
    (dlCount > 0 ? ` ${dlCount} item(s) are waiting in Downloads.` : "");

  const biggestSparse = (s?.largeFiles || []).find((lf) => lf.isSparse || (lf.logicalSize > 1e9 && lf.allocatedSize < lf.logicalSize * 0.5));
  const sparseNote = biggestSparse
    ? ` For example, ${biggestSparse.name} appears as ${fmtBytes(biggestSparse.logicalSize)} logically but only takes ${fmtBytes(biggestSparse.allocatedSize)} on disk.`
    : "";
  const ch3Copy = (apfsSaved > 0
    ? `APFS magic: logical file sizes total ${fmtBytes(s.logicalBytes)}, while real disk blocks use only ${fmtBytes(s.allocatedBytes)} — saving ${fmtBytes(apfsSaved)} through sparse files & clones (common with Docker/VM disk images).${sparseNote} `
    : `We measure real allocated disk blocks, deduplicate hard links, and never open iCloud placeholders. `) +
    (restricted > 0
      ? `${restricted} protected item(s) were skipped cleanly to respect macOS privacy.`
      : `All scanned folders were readable with normal user privileges.`);

  return [
    {
      label: "1 · Big Picture",
      headline: headroomPct < 20 ? "Your storage is getting cozy" : "Your Mac storage has breathing room",
      copy: ch1Copy,
      cta: { text: "Explore Directories", action: () => navigate("explorer") },
      visual: createArcGauge({ percent: 100 - headroomPct, label: "Disk Used", statusText: `${healthStatus} · ${headroomPct.toFixed(0)}% free`, color: healthColor, width: 174 }),
    },
    {
      label: "2 · Quick Wins",
      headline: ruleLow > 0 ? `Up to ${fmtBytes(ruleLow)} ready to safely review` : "No urgent cache buildup detected",
      copy: ch2Copy,
      cta: { text: "Open Smart Scan", action: () => navigate("smart-scan") },
      visual: createArcGauge({
        percent: totalCaches > 0 ? Math.min(100, Math.max(8, (ruleLow / totalCaches) * 100)) : 0,
        label: "Rule Verified",
        statusText: `${fmtBytes(ruleLow)} verified low-risk`,
        color: "var(--accent)",
        width: 174,
      }),
    },
    {
      label: "3 · APFS & Safety",
      headline: apfsSaved > 0 ? `${fmtBytes(apfsSaved)} shared via APFS clones & sparse files` : "Privacy-first read-only insights",
      copy: ch3Copy,
      cta: { text: "View Coverage Issues", action: () => navigate("explorer") },
      visual: createArcGauge({
        percent: s?.totalDirs > 0 ? Math.max(0, Math.min(100, ((s.totalDirs - restricted) / s.totalDirs) * 100)) : 100,
        label: "Scan Coverage",
        statusText: `${s?.coverage?.completeness || "ready"} coverage`,
        color: restricted > 0 ? "var(--amber)" : "var(--green)",
        width: 174,
      }),
    },
  ];
}

function renderOverview() {
  const vol = state.volume;
  const s = state.scan;
  const wrap = el("div", { class: "stack stagger" });

  const totalCaches = (s?.categories || [])
    .filter((c) => c.category === "application_caches")
    .reduce((acc, c) => acc + c.allocatedSize, 0);
  const reclaimLow = state.recs ? state.recs.totalLowRiskBytes : (s ? s.reclaimableEstimate : 0);

  // KPI Cards with count-up animation & color accent strips
  const capVal = el("div", { class: "stat-value", text: "—" });
  const usedVal = el("div", { class: "stat-value", text: "—" });
  const availVal = el("div", { class: "stat-value", text: "—" });
  const recVal = el("div", { class: "stat-value", text: "—" });

  if (vol) {
    animateValue(capVal, vol.totalBytes, fmtBytes);
    animateValue(usedVal, vol.totalBytes - vol.availableBytes, fmtBytes);
    animateValue(availVal, vol.availableBytes, fmtBytes);
  }
  if (s || state.recs) {
    animateValue(recVal, reclaimLow, fmtBytes);
  } else {
    recVal.textContent = "Scan first";
  }

  const kpis = el("div", { class: "grid-4" }, [
    el("div", { class: "card kpi-card", style: "--kpi-accent:var(--accent)" }, [
      el("div", { class: "stat-label", text: "Disk Capacity" }),
      capVal,
      el("div", { class: "stat-note", text: vol ? `${vol.filesystem} · ${vol.displayName}` : "Loading volume" }),
    ]),
    el("div", { class: "card kpi-card", style: "--kpi-accent:var(--amber)" }, [
      el("div", { class: "stat-label", text: "Used Storage" }),
      usedVal,
      el("div", { class: "stat-note", text: vol ? `${vol.usedPercent.toFixed(1)}% utilized (container)` : "" }),
    ]),
    el("div", { class: "card kpi-card", style: "--kpi-accent:var(--green)" }, [
      el("div", { class: "stat-label", text: "Available Space" }),
      availVal,
      el("div", { class: "stat-note", text: "Real-time macOS volume capacity" }),
    ]),
    el("div", { class: "card kpi-card", style: "--kpi-accent:#30d158" }, [
      el("div", { class: "stat-label", text: "Rule-Verified Reclaimable" }),
      recVal,
      el("div", {
        class: "stat-note",
        text: totalCaches > reclaimLow ? `${fmtBytes(totalCaches)} total app caches detected` : "Low-risk rules estimate",
      }),
    ]),
  ]);
  wrap.appendChild(kpis);

  // Pre-scan Storyline Onboarding
  if (!s) {
    const hero = el("div", { class: "card story-card" }, [
      el("div", { class: "story-top" }, [
        el("span", { class: "story-kicker", text: "Your Mac's Storage Story" }),
        el("span", { class: "badge badge-low", text: "Read-Only Ready" }),
      ]),
      el("div", { class: "story-stage" }, [
        el("div", {}, [
          el("h2", { class: "story-headline", text: vol ? `Let's uncover what fills your ${fmtBytes(vol.totalBytes - vol.availableBytes)}` : "Let's uncover your Mac storage story" }),
          el("p", { class: "story-copy", text: "MacSpace walks you through three calm steps — no guesswork, no auto-deletion, and 100% offline on your Mac." }),
          el("div", { class: "row" }, [
            el("button", { class: "btn btn-primary", text: "Start Quick Scan", onclick: () => runScan("quick") }),
            el("button", { class: "btn btn-secondary", text: "View Smart Rules", onclick: () => navigate("smart-scan") }),
          ]),
        ]),
        vol ? createArcGauge({
          percent: vol.usedPercent,
          label: "Disk Used",
          statusText: `${fmtBytes(vol.availableBytes)} free`,
          color: vol.usedPercent > 85 ? "var(--red)" : vol.usedPercent > 70 ? "var(--amber)" : "var(--green)",
        }) : null,
      ]),
      el("div", { class: "onboarding-steps" }, [
        el("div", { class: "onboard-step" }, [el("div", { class: "onboard-num", text: "1" }), el("strong", { text: "Understand" }), el("div", { class: "tiny muted", text: "See real APFS usage, interactive charts, and top folders in seconds." })]),
        el("div", { class: "onboard-step" }, [el("div", { class: "onboard-num", text: "2" }), el("strong", { text: "Review" }), el("div", { class: "tiny muted", text: "Inspect risk badges, explanations, and dry-run plans before touching anything." })]),
        el("div", { class: "onboard-step" }, [el("div", { class: "onboard-num", text: "3" }), el("strong", { text: "Reclaim" }), el("div", { class: "tiny muted", text: "Move approved items to Trash safely — protected data is always locked out." })]),
      ]),
    ]);
    wrap.appendChild(hero);
    return wrap;
  }

  // Post-scan Interactive Storage Storyline
  const chapters = buildStoryChapters(vol, s, totalCaches);
  const curIdx = Math.max(0, Math.min(chapters.length - 1, state.storyChapter));
  const cur = chapters[curIdx];

  const storyCard = el("div", { class: "card story-card" }, [
    el("div", { class: "story-top" }, [
      el("span", { class: "story-kicker", text: "Storage Storyline" }),
      el("div", { class: "story-chapters" }, [
        ...chapters.map((ch, idx) => el("button", {
          class: `chapter-pill${idx === curIdx ? " active" : ""}`,
          text: ch.label,
          onclick: () => {
            state.storyChapter = idx;
            render();
          },
        })),
        el("button", {
          class: "btn btn-secondary btn-sm",
          text: state.storyPlaying ? "Pause Tour" : "Play Tour",
          onclick: toggleStoryPlay,
        }),
      ]),
    ]),
    el("div", { class: "story-stage" }, [
      el("div", {}, [
        el("h2", { class: "story-headline", text: cur.headline }),
        el("p", { class: "story-copy", text: cur.copy }),
        el("div", { class: "row" }, [
          el("button", { class: "btn btn-primary btn-sm", text: cur.cta.text, onclick: cur.cta.action }),
          el("button", {
            class: "btn btn-secondary btn-sm",
            text: curIdx < chapters.length - 1 ? "Next Chapter →" : "Restart Story",
            onclick: () => { state.storyChapter = (curIdx + 1) % chapters.length; render(); },
          }),
          el("span", { class: "tiny muted", text: `Last scan: ${fmtNum(s.totalFiles)} files in ${(s.durationMs / 1000).toFixed(1)}s` }),
        ]),
      ]),
      cur.visual,
    ]),
    el("div", { class: "story-progress" }, chapters.map((_, idx) =>
      el("div", { class: `story-progress-seg${idx < curIdx ? " done" : idx === curIdx && state.storyPlaying ? " active" : idx === curIdx ? " done" : ""}` },
        idx === curIdx && state.storyPlaying ? el("span") : null)
    )),
  ]);
  wrap.appendChild(storyCard);

  // Middle Graph Row: Interactive Donut + Interactive Category Treemap
  const midGrid = el("div", { class: "grid-2" });

  // Donut card
  const donutSegs = (s.categories || []).slice(0, 7).map((c) => ({
    category: c.category,
    label: c.label,
    value: c.allocatedSize,
    color: catColor(c.category),
    onClick: () => jumpForCategory(c.category),
  }));
  const donut = createDonutChart({
    segments: donutSegs,
    total: s.allocatedBytes,
    centerLabel: "Scanned Allocated",
    centerValue: fmtBytes(s.allocatedBytes),
    subValue: "Hover slice to inspect",
  });
  const donutLegend = el("ul", { class: "list-plain" });
  const maxCatSize = Math.max(...(s.categories || []).map((c) => c.allocatedSize), 1);
  for (const c of (s.categories || []).slice(0, 7)) {
    const relPct = Math.max(4, (c.allocatedSize / maxCatSize) * 100);
    donutLegend.appendChild(el("li", { style: "cursor:pointer", onclick: () => jumpForCategory(c.category) }, [
      el("span", { class: "row", style: "gap:8px;min-width:0" }, [
        el("span", { class: "legend-swatch", style: `background:${catColor(c.category)};flex-shrink:0` }),
        el("span", { style: "white-space:nowrap;overflow:hidden;text-overflow:ellipsis", text: c.label }),
      ]),
      el("span", { class: "row", style: "gap:8px;flex-shrink:0" }, [
        el("div", { class: "bar-mini", style: "width:64px" }, el("span", { style: `width:${relPct.toFixed(1)}%;background:${catColor(c.category)}` })),
        el("span", { class: "num mono", style: "min-width:62px;font-size:11.5px", text: fmtBytes(c.allocatedSize) }),
      ]),
    ]));
  }
  midGrid.appendChild(el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Category Distribution" }),
      el("span", { class: "tiny", text: "Click any slice to dive in" }),
    ]),
    el("div", { class: "donut-layout" }, [donut, donutLegend]),
  ]));

  // Treemap card
  midGrid.appendChild(el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Space Map (Treemap)" }),
      el("span", { class: "tiny", text: "Proportional allocated size" }),
    ]),
    createTreemap(s.categories, (it) => jumpForCategory(it.category)),
  ]));
  wrap.appendChild(midGrid);

  // Bottom Row: Top Directories Ranked Bar Graph + Insights/APFS/Trend Column
  const botGrid = el("div", { class: "grid-2" });

  // Top Directories with animated horizontal bars scaled to #1 folder
  const dirCard = el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Top Directories" }),
      el("button", { class: "btn btn-secondary btn-sm", text: "Explore All", onclick: () => navigate("explorer") }),
    ]),
  ]);
  const topDirs = (s.topDirectories || []).slice(0, 8);
  const maxDir = Math.max(...topDirs.map((d) => d.allocatedSize), 1);
  topDirs.forEach((d, idx) => {
    const pct = Math.max(3, (d.allocatedSize / maxDir) * 100);
    dirCard.appendChild(el("div", { class: "dir-bar-item" }, [
      el("div", { class: "dir-bar-head" }, [
        el("div", { style: "min-width:0;overflow:hidden" }, [
          el("span", { style: "font-weight:500", text: d.name }),
          el("span", { class: "tiny mono", style: "margin-left:8px", text: d.path }),
        ]),
        el("span", { class: "num mono", style: "font-size:11.5px;font-weight:600", text: fmtBytes(d.allocatedSize) }),
      ]),
      el("div", { class: "dir-bar-track" },
        el("div", { class: "dir-bar-fill", style: `width:${pct.toFixed(1)}%;background:${catColor(d.category)};animation-delay:${idx * 50}ms` })),
    ]));
  });
  botGrid.appendChild(dirCard);

  // Right stacked widgets: APFS Efficiency + Scan Trend
  const rightStack = el("div", { class: "stack" });

  const apfsMax = Math.max(s.logicalBytes, s.allocatedBytes, 1);
  const apfsSaved = s.logicalBytes > s.allocatedBytes ? s.logicalBytes - s.allocatedBytes : 0;
  rightStack.appendChild(el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "APFS Logical vs Allocated" }),
      apfsSaved > 0 ? el("span", { class: "badge badge-low", text: `${fmtBytes(apfsSaved)} shared/sparse` }) : null,
    ]),
    el("div", { class: "apfs-meter" }, [
      el("div", { class: "apfs-row" }, [
        el("div", { class: "row-between tiny" }, [el("span", { text: "Logical File Size" }), el("span", { class: "mono", text: fmtBytes(s.logicalBytes) })]),
        el("div", { class: "apfs-track" }, el("div", { class: "apfs-fill", style: `width:${((s.logicalBytes / apfsMax) * 100).toFixed(1)}%;background:var(--purple)` })),
      ]),
      el("div", { class: "apfs-row" }, [
        el("div", { class: "row-between tiny" }, [el("span", { text: "Allocated Disk Space (Real)" }), el("span", { class: "mono", text: fmtBytes(s.allocatedBytes) })]),
        el("div", { class: "apfs-track" }, el("div", { class: "apfs-fill", style: `width:${((s.allocatedBytes / apfsMax) * 100).toFixed(1)}%;background:var(--accent)` })),
      ]),
    ]),
    el("div", { class: "stat-note", text: "APFS clones and sparse files share blocks; MacSpace counts allocated bytes and deduplicates hard links." }),
  ]));

  rightStack.appendChild(el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Storage Scan Trend" }),
      el("button", { class: "btn btn-secondary btn-sm", text: "History", onclick: () => navigate("history") }),
    ]),
    createTrendChart(state.scanHistory),
  ]));

  botGrid.appendChild(rightStack);
  wrap.appendChild(botGrid);

  if (s.coverage.needsFdaHint) {
    wrap.appendChild(el("div", { class: "callout callout-warn" }, [
      el("strong", { text: "Limited macOS Privacy Access: " }),
      `${s.coverage.permissionErrors} restricted path(s) (e.g., Mail, Messages, Safari, or Trash) could not be read. MacSpace works safely without Full Disk Access, or you can grant it optionally in System Settings → Privacy & Security → Full Disk Access.`,
    ]));
  }
  return wrap;
}

function statCard(label, value, note) {
  return el("div", { class: "card" }, [
    el("div", { class: "stat-label", text: label }),
    el("div", { class: "stat-value", text: value }),
    note ? el("div", { class: "stat-note", text: note }) : null,
  ]);
}

function renderSmartScan() {
  const wrap = el("div", { class: "stack" });
  const r = state.recs;
  wrap.appendChild(el("div", { class: "toolbar" }, [
    el("div", { class: "row" }, [
      el("span", { class: "badge badge-accent", text: `${r?.loadedRuleCount || 0} validated JSON rules` }),
      r?.rejectedRules ? el("span", { class: "badge badge-protected", text: `${r.rejectedRules} rejected` }) : null,
      el("span", { class: "muted", text: `Low-risk est.: ${fmtBytes(r?.totalLowRiskBytes || 0)} · Review required: ${fmtBytes(r?.totalReviewBytes || 0)}` }),
    ]),
    el("button", { class: "btn btn-secondary btn-sm", text: "Refresh Rules", onclick: async () => { showLoaderInContent("Refreshing Smart Scan rules…", "Re-evaluating JSON rules and checking running applications."); await loadRecommendations(); render(); } }),
  ]));

  if (!r || (r.candidates || []).length === 0) {
    wrap.appendChild(el("div", { class: "card empty-state" }, [
      el("h3", { text: "No recognized cleanup candidates found" }),
      el("p", { text: "All scanned application caches matching our strict JSON rules are currently empty or not present. Protected locations and credentials are never included." }),
    ]));
    return wrap;
  }

  wrap.appendChild(el("div", { class: "callout" }, r.notice));

  const table = el("table");
  table.appendChild(el("thead", {}, el("tr", {}, [
    el("th", { text: "" }),
    el("th", { text: "Recommendation" }),
    el("th", { text: "Risk" }),
    el("th", { class: "num", text: "Files" }),
    el("th", { class: "num", text: "Est. Size" }),
    el("th", { text: "" }),
  ])));
  const tbody = el("tbody");
  let selBytes = 0;

  for (const c of r.candidates) {
    const checked = state.selectedRecs.has(c.id);
    if (checked) selBytes += c.allocatedSize;
    const disabled = c.risk === "PROTECTED" || Boolean(c.blockedReason);
    tbody.appendChild(el("tr", {}, [
      el("td", {}, el("input", {
        type: "checkbox",
        checked,
        disabled,
        onchange: (e) => {
          if (e.target.checked) state.selectedRecs.add(c.id);
          else state.selectedRecs.delete(c.id);
          render();
        },
      })),
      el("td", {}, [
        el("div", { style: "font-weight:500", text: c.displayName }),
        el("div", { class: "tiny mono", text: c.path }),
        el("div", { class: "tiny muted", text: c.explanation }),
        c.blockedReason ? el("div", { class: "tiny", style: "color:var(--amber)", text: c.blockedReason }) : null,
      ]),
      el("td", {}, riskBadge(c.risk)),
      el("td", { class: "num", text: fmtNum(c.fileCount) }),
      el("td", { class: "num mono", text: fmtBytes(c.allocatedSize) }),
      el("td", {}, el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(c.path) })),
    ]));
  }
  table.appendChild(tbody);
  wrap.appendChild(el("div", { class: "card table-wrap" }, table));

  wrap.appendChild(el("div", { class: "selection-bar" }, [
    el("span", { text: `${state.selectedRecs.size} selected · Est. ${fmtBytes(selBytes)} (Review-required items are never auto-selected)` }),
    el("button", {
      class: "btn btn-primary",
      disabled: state.selectedRecs.size === 0,
      text: "Review & Clean…",
      onclick: () => openCleanupReview(Array.from(state.selectedRecs), "Smart Scan"),
    }),
  ]));
  return wrap;
}

function renderExplorer() {
  const wrap = el("div", { class: "stack" });
  const s = state.scan;
  if (!s) {
    return el("div", { class: "card empty-state" }, [
      el("h3", { text: "No scan data yet" }),
      el("p", { text: "Run a Quick Scan, Deep Scan, or Scan Folder to explore directories and permission coverage." }),
      el("button", { class: "btn btn-primary", text: "Run Quick Scan", onclick: () => runScan("quick") }),
    ]);
  }

  wrap.appendChild(el("div", { class: "toolbar" }, [
    el("input", {
      class: "input",
      type: "search",
      placeholder: "Filter directories by path…",
      value: state.explorerQuery,
      oninput: (e) => { state.explorerQuery = e.target.value; render(); },
    }),
    el("span", { class: "muted", text: `${s.coverage.hardLinksDeduped} hard links deduped · ${s.coverage.symlinksSkipped} symlinks skipped · ${s.coverage.cloudPlaceholders} cloud placeholders skipped` }),
  ]));

  const q = state.explorerQuery.trim().toLowerCase();
  const dirs = (s.directoryIndex || []).filter((d) => !q || d.path.toLowerCase().includes(q));
  const table = el("table", {}, [
    el("thead", {}, el("tr", {}, [
      el("th", { text: "Directory" }),
      el("th", { class: "num", text: "Files" }),
      el("th", { class: "num", text: "Logical (Apparent)" }),
      el("th", { class: "num", text: "On Disk (Real)" }),
      el("th", { text: "" }),
    ])),
    el("tbody", {}, dirs.slice(0, 150).map((d) => {
      const hasSparse = d.logicalSize > 100e6 && d.logicalSize > d.allocatedSize * 1.25;
      return el("tr", {}, [
        el("td", {}, [
          el("div", { class: "row", style: "gap:6px" }, [
            el("span", { text: d.name }),
            hasSparse ? el("span", {
              class: "badge badge-neutral",
              title: "Contains APFS sparse files or clones (apparent logical size is larger than actual disk space used).",
              text: "Sparse / Clones",
            }) : null,
          ]),
          el("div", { class: "path-cell", title: d.path, text: d.path }),
        ]),
        el("td", { class: "num", text: fmtNum(d.fileCount) }),
        el("td", { class: "num mono muted", text: fmtBytes(d.logicalSize) }),
        el("td", { class: "num mono", text: fmtBytes(d.allocatedSize) }),
        el("td", {}, el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(d.path) })),
      ]);
    })),
  ]);
  wrap.appendChild(el("div", { class: "card table-wrap" }, table));

  if ((s.coverage.issues || []).length > 0) {
    wrap.appendChild(el("div", { class: "card" }, [
      el("div", { class: "card-header" }, [el("h3", { class: "card-title", text: `Scan Coverage Limitations (${s.coverage.issues.length}${s.coverage.truncatedIssues ? "+" : ""})` })]),
      el("div", { class: "table-wrap", style: "max-height:220px;overflow-y:auto;" }, el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Type" }), el("th", { text: "Path" }), el("th", { text: "Reason" })])),
        el("tbody", {}, s.coverage.issues.map((iss) =>
          el("tr", {}, [
            el("td", {}, el("span", { class: iss.kind === "permission" ? "badge badge-review" : "badge badge-neutral", text: iss.kind })),
            el("td", { class: "path-cell", title: iss.path, text: iss.path }),
            el("td", { class: "muted", text: iss.reason }),
          ])
        )),
      ])),
    ]));
  }
  return wrap;
}

function renderLargeFiles() {
  const wrap = el("div", { class: "stack" });
  const s = state.scan;
  if (!s) {
    return el("div", { class: "card empty-state" }, [
      el("h3", { text: "Run a scan to discover large files" }),
      el("p", { text: "Large files are never automatically selected or deleted." }),
      el("button", { class: "btn btn-primary", text: "Run Quick Scan", onclick: () => runScan("quick") }),
    ]);
  }
  const f = state.largeFilter;
  wrap.appendChild(el("div", { class: "toolbar" }, [
    el("div", { class: "row" }, [
      el("input", {
        class: "input",
        type: "search",
        placeholder: "Search file name…",
        value: f.query,
        oninput: (e) => { f.query = e.target.value; render(); },
      }),
      el("select", { class: "select", onchange: (e) => { f.minBytes = Number(e.target.value); render(); } }, [
        [100e6, "≥ 100 MB"], [500e6, "≥ 500 MB"], [1e9, "≥ 1 GB"], [5e9, "≥ 5 GB"],
      ].map(([v, l]) => el("option", { value: v, text: l, selected: f.minBytes === v }))),
      el("select", { class: "select", onchange: (e) => { f.sort = e.target.value; render(); } }, [
        el("option", { value: "size", text: "Sort: Largest", selected: f.sort === "size" }),
        el("option", { value: "date", text: "Sort: Oldest Modified", selected: f.sort === "date" }),
      ]),
    ]),
    el("button", {
      class: "btn btn-primary btn-sm",
      disabled: state.selectedLarge.size === 0,
      text: `Review ${state.selectedLarge.size} Selected…`,
      onclick: async () => {
        const maps = await API.GetDownloadsAndLargeFiles();
        const pathToID = Object.fromEntries((maps.largeFiles || []).map((c) => [c.path, c.id]));
        const ids = Array.from(state.selectedLarge).map((p) => pathToID[p]).filter(Boolean);
        openCleanupReview(ids, "Large Files");
      },
    }),
  ]));

  const q = f.query.trim().toLowerCase();
  const rows = (s.largeFiles || [])
    .filter((lf) => (lf.allocatedSize || 0) >= f.minBytes && (!q || lf.name.toLowerCase().includes(q) || lf.path.toLowerCase().includes(q)))
    .sort((a, b) => f.sort === "date" ? new Date(a.modTime) - new Date(b.modTime) : (b.allocatedSize || 0) - (a.allocatedSize || 0));

  const table = el("table", {}, [
    el("thead", {}, el("tr", {}, [
      el("th", { text: "" }),
      el("th", { text: "File" }),
      el("th", { text: "Category" }),
      el("th", { text: "Modified" }),
      el("th", { class: "num", text: "On Disk (Real)" }),
      el("th", { text: "" }),
    ])),
    el("tbody", {}, rows.map((lf) => {
      const sparse = lf.isSparse || (lf.logicalSize > 0 && lf.allocatedSize < lf.logicalSize * 0.8);
      return el("tr", {}, [
        el("td", {}, el("input", {
          type: "checkbox",
          checked: state.selectedLarge.has(lf.path),
          onchange: (e) => {
            if (e.target.checked) state.selectedLarge.add(lf.path);
            else state.selectedLarge.delete(lf.path);
            render();
          },
        })),
        el("td", {}, [
          el("div", { class: "row", style: "gap:6px" }, [
            el("span", { text: lf.name }),
            sparse ? el("span", {
              class: "badge badge-neutral",
              title: `Sparse or compressed APFS file: apparent logical size is ${fmtBytes(lf.logicalSize)}, but it actually uses ${fmtBytes(lf.allocatedSize)} on disk.`,
              text: `Sparse · Logical ${fmtBytes(lf.logicalSize)}`,
            }) : null,
          ]),
          el("div", { class: "path-cell", title: lf.path, text: lf.path }),
        ]),
        el("td", {}, el("span", { class: "badge badge-neutral", text: lf.category })),
        el("td", { class: "muted", text: fmtDate(lf.modTime) }),
        el("td", { class: "num mono", title: `Logical: ${fmtBytes(lf.logicalSize)} | On disk: ${fmtBytes(lf.allocatedSize)}`, text: fmtBytes(lf.allocatedSize) }),
        el("td", {}, el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(lf.path) })),
      ]);
    })),
  ]);
  wrap.appendChild(el("div", { class: "card table-wrap" }, rows.length ? table : el("div", { class: "empty-state", text: "No files match the current threshold." })));
  return wrap;
}

function renderDuplicates() {
  const wrap = el("div", { class: "stack" });
  wrap.appendChild(el("div", { class: "toolbar" }, [
    el("div", { class: "row" }, [
      el("button", {
        class: "btn btn-primary",
        disabled: state.dupScanning,
        text: state.dupScanning ? "Scanning Duplicates…" : "Find Exact Duplicates",
        onclick: async () => {
          state.dupScanning = true;
          state.selectedDups.clear();
          render();
          try {
            state.dupResult = await API.StartDuplicateScan([], state.config?.minDuplicateBytes || 1024 * 1024);
            state.dupCandidateMap = (await API.GetDuplicateCandidateIDs()) || {};
            toast(`Found ${(state.dupResult.groups || []).length} duplicate group(s).`);
          } catch (err) {
            toast("Duplicate scan error: " + (err?.message || err), "err");
          } finally {
            state.dupScanning = false;
            render();
          }
        },
      }),
      state.dupScanning ? el("button", { class: "btn btn-danger-ghost btn-sm", text: "Cancel", onclick: () => API.CancelDuplicateScan() }) : null,
    ]),
    el("button", {
      class: "btn btn-secondary btn-sm",
      disabled: state.selectedDups.size === 0,
      text: `Review ${state.selectedDups.size} Selected…`,
      onclick: () => {
        const ids = Array.from(state.selectedDups).map((p) => state.dupCandidateMap[p]).filter(Boolean);
        openCleanupReview(ids, "Duplicate Files");
      },
    }),
  ]));

  const res = state.dupResult;
  if (state.dupScanning) {
    wrap.appendChild(renderScopedLoader("Scanning for exact duplicates…", "Running 4-stage pipeline: size → partial hash → SHA-256 → byte verification. Hard links & cloud placeholders are skipped."));
    return wrap;
  }
  if (!res) {
    wrap.appendChild(el("div", { class: "card empty-state" }, [
      el("h3", { text: "Exact Duplicate Detection" }),
      el("p", { text: "Uses 4-stage verification: size grouping → partial hash → full SHA-256 → byte-for-byte confirmation. Hard links and cloud placeholders are safely excluded." }),
    ]));
    return wrap;
  }

  wrap.appendChild(el("div", { class: "callout" }, `Found ${res.totalDuplicates} extra copy(ies) across ${(res.groups || []).length} groups · Est. reclaimable: ${fmtBytes(res.reclaimableEstimate)} · Skipped ${res.hardLinksSkipped} hard links & ${res.cloudSkipped} cloud placeholders. At least one copy per group must be retained.`));

  for (const g of res.groups || []) {
    const card = el("div", { class: "card dup-group" }, [
      el("div", { class: "card-header" }, [
        el("strong", {
          text: `${g.files.length} identical files · ${fmtBytes(g.allocatedSize)} on disk${g.allocatedSize < g.logicalSize * 0.8 ? ` (logical ${fmtBytes(g.logicalSize)})` : ""} each`,
        }),
        el("span", { class: "tiny mono", text: `SHA-256: ${g.sha256.slice(0, 16)}…` }),
      ]),
    ]);
    const list = el("ul", { class: "list-plain" });
    g.files.forEach((f, idx) => {
      list.appendChild(el("li", {}, [
        el("label", { class: "row", style: "flex:1;min-width:0" }, [
          el("input", {
            type: "checkbox",
            checked: state.selectedDups.has(f.path),
            onchange: (e) => {
              if (e.target.checked) state.selectedDups.add(f.path);
              else state.selectedDups.delete(f.path);
              render();
            },
          }),
          el("div", { style: "min-width:0;overflow:hidden" }, [
            el("div", { text: f.name + (idx === 0 ? " (oldest)" : "") }),
            el("div", { class: "tiny mono", style: "white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:460px", text: f.path }),
          ]),
        ]),
        el("span", { class: "tiny muted", text: fmtDate(f.modTime) }),
        el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(f.path) }),
      ]));
    });
    card.appendChild(list);
    wrap.appendChild(card);
  }
  return wrap;
}

function renderApplications() {
  const wrap = el("div", { class: "stack" });
  wrap.appendChild(el("div", { class: "toolbar" }, [
    el("input", {
      class: "input",
      type: "search",
      placeholder: "Search applications…",
      value: state.appQuery,
      oninput: (e) => { state.appQuery = e.target.value; render(); },
    }),
    el("button", { class: "btn btn-secondary btn-sm", text: "Refresh", onclick: async () => { showLoaderInContent("Refreshing installed applications…", "Measuring bundle, cache, and support sizes."); await loadApplications(); render(); } }),
  ]));

  const q = state.appQuery.trim().toLowerCase();
  const apps = state.apps.filter((a) => !q || a.name.toLowerCase().includes(q) || (a.bundleId || "").toLowerCase().includes(q));
  const table = el("table", {}, [
    el("thead", {}, el("tr", {}, [
      el("th", { text: "Application" }),
      el("th", { text: "Version" }),
      el("th", { text: "Arch" }),
      el("th", { class: "num", text: "Bundle" }),
      el("th", { class: "num", text: "Cache" }),
      el("th", { class: "num", text: "Support" }),
      el("th", { text: "Actions" }),
    ])),
    el("tbody", {}, apps.map((a) => {
      const canUninstall = a.bundleId !== "com.preemynence.macspace" && (a.path.startsWith("/Applications/") || a.path.includes("/Applications/"));
      return el("tr", {}, [
        el("td", {}, [
          el("div", { class: "row", style: "gap:6px" }, [
            el("strong", { text: a.name }),
            a.isRunning ? el("span", { class: "badge badge-low", text: "Running" }) : null,
          ]),
          el("div", { class: "tiny mono", text: a.bundleId || a.path }),
        ]),
        el("td", { class: "muted", text: a.version || "—" }),
        el("td", { class: "tiny muted", text: a.architecture || "—" }),
        el("td", { class: "num mono", text: fmtBytes(a.bundleSize) }),
        el("td", { class: "num mono", text: fmtBytes(a.cacheSize) }),
        el("td", { class: "num mono", text: fmtBytes(a.supportSize) }),
        el("td", {}, el("div", { class: "row", style: "gap:6px;flex-wrap:nowrap" }, [
          el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(a.path) }),
          canUninstall ? el("button", {
            class: "btn btn-danger-ghost btn-sm",
            disabled: a.isRunning,
            title: a.isRunning ? "Quit this application before uninstalling" : "Move app bundle to macOS Trash (with review & dry-run option)",
            text: "Uninstall…",
            onclick: () => openUninstallModal(a),
          }) : null,
        ])),
      ]);
    })),
  ]);
  wrap.appendChild(el("div", { class: "card table-wrap" }, apps.length ? table : el("div", { class: "empty-state", text: "No applications loaded." })));
  return wrap;
}

function renderDownloads() {
  const wrap = el("div", { class: "stack" });
  const s = state.scan;
  if (!s) {
    return el("div", { class: "card empty-state" }, [
      el("h3", { text: "Scan to analyze ~/Downloads" }),
      el("p", { text: "Identifies DMG/PKG installers, ZIP/TAR archives, downloaded .app bundles, and old downloads. Explicit manual review required." }),
      el("button", { class: "btn btn-primary", text: "Run Quick Scan", onclick: () => runScan("quick") }),
    ]);
  }
  const f = state.downloadFilter;
  wrap.appendChild(el("div", { class: "toolbar" }, [
    el("div", { class: "row" }, [
      el("input", { class: "input", type: "search", placeholder: "Search downloads…", value: f.query, oninput: (e) => { f.query = e.target.value; render(); } }),
      el("select", { class: "select", onchange: (e) => { f.kind = e.target.value; render(); } }, [
        ["all", "All Types"], ["dmg", "DMG"], ["pkg", "PKG"], ["zip", "ZIP"], ["tar", "TAR/GZ"], ["app_bundle", "App Bundle"], ["document", "Documents"], ["media", "Media"],
      ].map(([v, l]) => el("option", { value: v, text: l, selected: f.kind === v }))),
      el("select", { class: "select", onchange: (e) => { f.minAge = Number(e.target.value); render(); } }, [
        [0, "Any Age"], [30, "≥ 30 days"], [90, "≥ 90 days"], [180, "≥ 180 days"],
      ].map(([v, l]) => el("option", { value: v, text: l, selected: f.minAge === v }))),
      el("label", { class: "row", style: "gap:5px;font-size:12px" }, [
        el("input", { type: "checkbox", checked: f.onlyDupes, onchange: (e) => { f.onlyDupes = e.target.checked; render(); } }),
        el("span", { text: "Duplicate installers only" }),
      ]),
    ]),
    el("button", {
      class: "btn btn-primary btn-sm",
      disabled: state.selectedDownloads.size === 0,
      text: `Review ${state.selectedDownloads.size} Selected…`,
      onclick: async () => {
        const maps = await API.GetDownloadsAndLargeFiles();
        const pathToID = Object.fromEntries((maps.downloads || []).map((c) => [c.path, c.id]));
        const ids = Array.from(state.selectedDownloads).map((p) => pathToID[p]).filter(Boolean);
        openCleanupReview(ids, "Downloads");
      },
    }),
  ]));

  const q = f.query.trim().toLowerCase();
  const rows = (s.downloads || []).filter((d) =>
    (f.kind === "all" || d.kind === f.kind) &&
    d.ageDays >= f.minAge &&
    (!f.onlyDupes || d.isDuplicateGroup) &&
    (!q || d.name.toLowerCase().includes(q))
  );
  const table = el("table", {}, [
    el("thead", {}, el("tr", {}, [
      el("th", { text: "" }), el("th", { text: "Name" }), el("th", { text: "Kind" }), el("th", { class: "num", text: "Age" }), el("th", { class: "num", text: "On Disk" }), el("th", { text: "" }),
    ])),
    el("tbody", {}, rows.map((d) => {
      const sparse = d.logicalSize > 0 && d.allocatedSize < d.logicalSize * 0.8;
      return el("tr", {}, [
        el("td", {}, el("input", {
          type: "checkbox",
          checked: state.selectedDownloads.has(d.path),
          onchange: (e) => {
            if (e.target.checked) state.selectedDownloads.add(d.path);
            else state.selectedDownloads.delete(d.path);
            render();
          },
        })),
        el("td", {}, [
          el("span", { text: d.name }),
          d.isDuplicateGroup ? el("span", { class: "badge badge-review", style: "margin-left:6px", title: "Another installer/archive in Downloads has the exact same kind and on-disk size.", text: "Duplicate?" }) : null,
          sparse ? el("span", { class: "badge badge-neutral", style: "margin-left:6px", title: `Logical: ${fmtBytes(d.logicalSize)}`, text: "Sparse" }) : null,
        ]),
        el("td", {}, el("span", { class: "badge badge-neutral", text: d.kind })),
        el("td", { class: "num muted", text: `${d.ageDays}d` }),
        el("td", { class: "num mono", title: `Logical: ${fmtBytes(d.logicalSize)} | On disk: ${fmtBytes(d.allocatedSize)}`, text: fmtBytes(d.allocatedSize) }),
        el("td", {}, el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(d.path) })),
      ]);
    })),
  ]);
  wrap.appendChild(el("div", { class: "card table-wrap" }, rows.length ? table : el("div", { class: "empty-state", text: "No downloads match the current filters." })));
  return wrap;
}

function renderTrash() {
  const wrap = el("div", { class: "stack" });
  const t = state.trash;
  if (!t) return el("div", { class: "card empty-state", text: "Loading Trash…" });
  if (!t.accessible) {
    return el("div", { class: "card empty-state" }, [
      el("h3", { text: "Trash access is restricted by macOS" }),
      el("p", { text: t.accessNote || "Grant Full Disk Access in System Settings if you want MacSpace to inspect Trash contents." }),
    ]);
  }
  wrap.appendChild(el("div", { class: "callout" }, `Read-only view: ${t.itemCount} item(s), ${fmtBytes(t.totalBytes)} waiting in ~/.Trash. MacSpace never automatically empties your entire Trash.`));
  const table = el("table", {}, [
    el("thead", {}, el("tr", {}, [el("th", { text: "Name" }), el("th", { text: "Modified" }), el("th", { class: "num", text: "Size" }), el("th", { text: "" })])),
    el("tbody", {}, (t.items || []).map((it) =>
      el("tr", {}, [
        el("td", { text: it.name }),
        el("td", { class: "muted", text: fmtDate(it.modTime) }),
        el("td", { class: "num mono", text: fmtBytes(it.allocatedSize) }),
        el("td", {}, el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(it.path) })),
      ])
    )),
  ]);
  wrap.appendChild(el("div", { class: "card table-wrap" }, (t.items || []).length ? table : el("div", { class: "empty-state", text: "Trash is empty." })));
  return wrap;
}

function renderDevTools() {
  const wrap = el("div", { class: "stack" });
  if (!state.devTools) return el("div", { class: "card empty-state", text: "Detecting developer tools…" });
  wrap.appendChild(el("div", { class: "toolbar" }, [
    el("div", { class: "row" }, [
      el("span", { class: "muted", text: "Docker volumes and active Android NDKs are always protected." }),
    ]),
    el("div", { class: "row" }, [
      el("button", { class: "btn btn-secondary btn-sm", text: "brew cleanup", onclick: () => confirmDevToolCmd("brew_cleanup", "brew cleanup --prune=all", "Removes old Homebrew cached downloads and obsolete versions. Installed formulas remain intact.") }),
      el("button", { class: "btn btn-secondary btn-sm", text: "Clean Simulators", onclick: () => confirmDevToolCmd("simctl_delete_unavailable", "xcrun simctl delete unavailable", "Removes unavailable/obsolete Xcode simulator runtimes.") }),
      el("button", { class: "btn btn-secondary btn-sm", text: "go clean -modcache", onclick: () => confirmDevToolCmd("go_clean_modcache", "go clean -modcache", "Deletes downloaded Go module cache. Modules re-download automatically on next build.") }),
      el("button", { class: "btn btn-secondary btn-sm", text: "Rescan", onclick: async () => { showLoaderInContent("Rescanning developer tools…", "Checking SDKs, NDKs, caches, and project references."); await loadDevTools(); render(); } }),
    ]),
  ]));

  for (const tool of state.devTools.tools || []) {
    const card = el("div", { class: "card" }, [
      el("div", { class: "card-header" }, [
        el("div", {}, [el("h3", { class: "card-title", text: tool.name }), el("div", { class: "tiny mono", text: tool.rootPath || "" })]),
        el("span", { class: "mono", text: fmtBytes(tool.totalBytes) }),
      ]),
      el("p", { class: "tiny muted", style: "margin:0 0 8px", text: tool.notes || "" }),
      el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Component" }), el("th", { text: "Risk" }), el("th", { class: "num", text: "Size" }), el("th", { text: "Note" }), el("th", { text: "" })])),
        el("tbody", {}, (tool.components || []).map((c) =>
          el("tr", {}, [
            el("td", { text: c.name }),
            el("td", {}, riskBadge(c.risk)),
            el("td", { class: "num mono", text: fmtBytes(c.sizeBytes) }),
            el("td", { class: "tiny muted", text: c.note || "" }),
            el("td", {}, el("div", { class: "row", style: "gap:6px;flex-wrap:nowrap" }, [
              el("button", { class: "btn btn-secondary btn-sm", text: "Reveal", onclick: () => reveal(c.path) }),
              c.risk !== "PROTECTED" && !c.inUse ? el("button", {
                class: "btn btn-danger-ghost btn-sm",
                text: "Review…",
                onclick: () => openCleanupReview([c.id], tool.name),
              }) : null,
            ])),
          ])
        )),
      ]),
    ]);
    wrap.appendChild(card);
  }

  if ((state.devTools.projects || []).length > 0) {
    wrap.appendChild(el("div", { class: "card" }, [
      el("h3", { class: "card-title", text: "Detected Android / Flutter Project Dependencies" }),
      el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Project" }), el("th", { text: "Type" }), el("th", { text: "NDK Versions" }), el("th", { text: "Status" })])),
        el("tbody", {}, state.devTools.projects.map((p) =>
          el("tr", {}, [
            el("td", { class: "path-cell", text: p.projectPath }),
            el("td", { text: p.projectType }),
            el("td", { class: "mono", text: (p.ndkVersions || []).join(", ") || "—" }),
            el("td", {}, el("span", { class: p.resolutionStatus === "confirmed" ? "badge badge-low" : "badge badge-review", text: p.resolutionStatus })),
          ])
        )),
      ]),
    ]));
  }
  return wrap;
}

function renderHistory() {
  const wrap = el("div", { class: "stack stagger" });
  wrap.appendChild(el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Storage Trend Over Time" }),
      el("span", { class: "tiny muted", text: "Hover points for scan details" }),
    ]),
    createTrendChart(state.scanHistory, 160),
  ]));
  if (state.scanHistory.length >= 2) {
    wrap.appendChild(renderScanDiffCard(state.scanHistory[0], state.scanHistory[1]));
  }
  wrap.appendChild(el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Scan History" }),
      el("button", { class: "btn btn-secondary btn-sm", text: "Clear Scan History", onclick: async () => { await API.ClearScanHistory(); await loadHistory(); render(); toast("Scan history cleared."); } }),
    ]),
    state.scanHistory.length === 0
      ? el("div", { class: "empty-state", text: "No scan records yet." })
      : el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Date" }), el("th", { text: "Mode" }), el("th", { class: "num", text: "Files" }), el("th", { class: "num", text: "Allocated" }), el("th", { text: "Coverage" })])),
        el("tbody", {}, state.scanHistory.map((h) =>
          el("tr", {}, [
            el("td", { text: fmtDate(h.startedAt) }),
            el("td", {}, el("span", { class: "badge badge-neutral", text: h.mode })),
            el("td", { class: "num", text: fmtNum(h.totalFiles) }),
            el("td", { class: "num mono", text: fmtBytes(h.allocatedBytes) }),
            el("td", { text: h.completeness }),
          ])
        )),
      ]),
  ]));

  wrap.appendChild(el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Cleanup History" }),
      el("button", { class: "btn btn-secondary btn-sm", text: "Clear Cleanup History", onclick: async () => { await API.ClearCleanupHistory(); await loadHistory(); render(); toast("Cleanup history cleared."); } }),
    ]),
    state.cleanupHistory.length === 0
      ? el("div", { class: "empty-state", text: "No cleanup runs recorded yet." })
      : el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Date" }), el("th", { text: "Mode" }), el("th", { class: "num", text: "Succeeded" }), el("th", { class: "num", text: "Failed" }), el("th", { class: "num", text: "Est. Size" }), el("th", { text: "" })])),
        el("tbody", {}, state.cleanupHistory.flatMap((h) => {
          const open = state.expandedCleanupId === h.id;
          const rows = [el("tr", {}, [
            el("td", { text: fmtDate(h.executedAt) }),
            el("td", {}, el("span", { class: h.dryRun ? "badge badge-neutral" : h.permanentDelete ? "badge badge-protected" : "badge badge-low", text: h.dryRun ? "Dry Run" : h.permanentDelete ? "Permanent" : "Trash" })),
            el("td", { class: "num", text: fmtNum(h.succeededCount) }),
            el("td", { class: "num", text: fmtNum(h.failedCount) }),
            el("td", { class: "num mono", text: fmtBytes(h.estimatedBytes) }),
            el("td", { style: "text-align:right" }, (h.outcomes || []).length > 0 ? el("button", {
              class: "btn btn-secondary btn-sm",
              text: open ? "Hide" : `Details (${h.outcomes.length})`,
              onclick: () => { state.expandedCleanupId = open ? null : h.id; render(); },
            }) : null),
          ])];
          if (open && (h.outcomes || []).length > 0) {
            rows.push(el("tr", {}, el("td", { colspan: "6", style: "background:var(--bg-subtle);padding:10px 14px" }, [
              el("table", {}, [
                el("thead", {}, el("tr", {}, [el("th", { text: "Item" }), el("th", { text: "Status" }), el("th", { text: "Method" }), el("th", { text: "Detail" })])),
                el("tbody", {}, h.outcomes.map((o) =>
                  el("tr", {}, [
                    el("td", {}, [el("div", { text: o.displayName }), el("div", { class: "tiny mono", text: o.path })]),
                    el("td", {}, el("span", { class: o.status === "succeeded" || o.status === "dry_run_ok" ? "badge badge-low" : o.status === "skipped" ? "badge badge-review" : "badge badge-protected", text: o.status })),
                    el("td", { class: "tiny muted", text: o.method }),
                    el("td", { class: "tiny muted", text: o.message || "" }),
                  ])
                )),
              ]),
            ])));
          }
          return rows;
        })),
      ]),
  ]));
  return wrap;
}

function renderSettings() {
  const cfg = state.config;
  const meta = state.meta;
  if (!cfg) return el("div", { class: "card", text: "Loading settings…" });
  const save = async (patch) => {
    state.config = await API.SaveConfig({ ...state.config, ...patch });
    applyTheme(state.config.theme);
    updateDevToolsVisibility();
    toast("Settings saved.");
    render();
  };

  return el("div", { class: "stack" }, [
    el("div", { class: "card" }, [
      el("h3", { class: "card-title", text: "General & Scanning" }),
      settingRow("Appearance", "Choose Light, Dark, or match macOS system theme.",
        el("select", { class: "select", onchange: (e) => save({ theme: e.target.value }) },
          ["system", "light", "dark"].map((t) => el("option", { value: t, text: t[0].toUpperCase() + t.slice(1), selected: cfg.theme === t })))),
      settingRow("Scan Concurrency", "Bounded worker threads (1–8) to keep Mac responsive.",
        el("select", { class: "select", onchange: (e) => save({ scanConcurrency: Number(e.target.value) }) },
          [1, 2, 4, 6, 8].map((n) => el("option", { value: n, text: `${n} workers`, selected: cfg.scanConcurrency === n })))),
      settingRow("Default Large File Threshold", "Minimum file size surfaced in Large Files.",
        el("select", { class: "select", onchange: (e) => save({ minLargeFileBytes: Number(e.target.value) }) },
          [[100 * 1024 * 1024, "100 MB"], [500 * 1024 * 1024, "500 MB"], [1024 ** 3, "1 GB"]].map(([v, l]) => el("option", { value: v, text: l, selected: cfg.minLargeFileBytes === v })))),
      settingRow("Show Developer Tools", "Show the Developer Tools sidebar section even if no SDKs are auto-detected.",
        el("input", { type: "checkbox", checked: cfg.showDeveloperTools, onchange: (e) => save({ showDeveloperTools: e.target.checked }) })),
      settingRow("History Retention", "Auto-prune local SQLite scan & cleanup logs older than this.",
        el("select", { class: "select", onchange: (e) => save({ historyRetentionDays: Number(e.target.value) }) },
          [30, 90, 180, 365].map((d) => el("option", { value: d, text: `${d} days`, selected: cfg.historyRetentionDays === d })))),
    ]),
    el("div", { class: "card" }, [
      el("h3", { class: "card-title", text: "Security Guardrails (Always Enabled)" }),
      el("p", { class: "muted", text: "Protected system paths, credentials, symlink escape prevention, mount-boundary checks, TOCTOU identity revalidation, immutable cleanup plans, and confirmation dialogs cannot be disabled." }),
    ]),
    renderPathListCard("Excluded Directories", "Folders skipped during Quick Scan, Deep Scan, and Duplicate Scans.", cfg.excludedPaths || [], async (next) => save({ excludedPaths: next })),
    renderPathListCard("Project Scan Directories", "Folders inspected by Developer Tools to resolve Android/Flutter NDK dependencies.", cfg.projectScanDirs || [], async (next) => save({ projectScanDirs: next })),
    renderCategoryConfigCard(),
    el("div", { class: "card" }, [
      el("h3", { class: "card-title", text: "Privacy & Local Data" }),
      el("p", { class: "muted", text: meta?.privacyNote || "100% offline. No telemetry or external services." }),
      el("div", { class: "tiny mono", text: `Version: ${meta?.version || "1.0.0"} · macOS ${meta?.osVersion || ""} (${meta?.arch || ""})` }),
      el("div", { class: "tiny mono", style: "margin-top:4px", text: `DB: ${meta?.databasePath || ""}` }),
      el("div", { class: "row", style: "margin-top:12px" }, [
        el("button", { class: "btn btn-danger-ghost btn-sm", text: "Reset Local Database & Settings", onclick: async () => {
          await API.ResetDatabase();
          state.config = await API.GetConfig();
          await loadHistory();
          applyTheme(state.config.theme);
          toast("Local database and preferences reset.");
          render();
        } }),
      ]),
    ]),
  ]);
}

function renderCategoryConfigCard() {
  const cc = state.catConfig;
  const card = el("div", { class: "card stack" });
  card.appendChild(el("div", { class: "card-header", style: "margin-bottom:0" }, [
    el("div", {}, [
      el("h3", { class: "card-title", text: "File Types & Categories (Configurable)" }),
      el("div", { class: "tiny muted", text: "Custom mappings are stored separately in categories.json and preserved across future updates. Categories organize storage only — they never enable auto-deletion." }),
    ]),
    el("button", {
      class: "btn btn-secondary btn-sm",
      text: "Reset All to Defaults",
      onclick: async () => {
        try {
          state.catConfig = await API.ResetCategoryOverrides();
          registerCategoryColors(state.catConfig?.categories);
          toast("Categories & extensions reset to built-in defaults.");
          render();
        } catch (err) {
          toast(err?.message || String(err), "err");
        }
      },
    }),
  ]));

  if (!cc) {
    card.appendChild(el("div", { class: "muted", text: "Loading category mappings…" }));
    return card;
  }

  if (cc.warning) {
    card.appendChild(el("div", { class: "callout callout-warn", text: cc.warning }));
  }

  const cats = cc.categories || [];
  const catLabel = Object.fromEntries(cats.map((c) => [c.id, c.label]));
  const overrides = cc.overrides?.extension_map || {};

  // Add / remap extension form
  const extInput = el("input", {
    class: "input",
    type: "text",
    placeholder: "Extension (e.g. .myraw)",
    value: state.newExt,
    oninput: (e) => { state.newExt = e.target.value; },
    style: "width:170px",
  });
  const catSel = el("select", {
    class: "select",
    onchange: (e) => { state.newExtCat = e.target.value; },
  }, cats.map((c) => el("option", { value: c.id, text: c.label, selected: state.newExtCat === c.id })));

  card.appendChild(el("div", { class: "row" }, [
    extInput,
    catSel,
    el("button", {
      class: "btn btn-primary btn-sm",
      text: "Save Mapping",
      onclick: async () => {
        try {
          state.catConfig = await API.SetExtensionMapping(state.newExt, state.newExtCat || "documents");
          registerCategoryColors(state.catConfig?.categories);
          toast(`Mapped ${state.newExt} → ${catLabel[state.newExtCat] || state.newExtCat}. Re-scan to apply.`);
          state.newExt = "";
          render();
        } catch (err) {
          toast(err?.message || String(err), "err");
        }
      },
    }),
  ]));

  // Add custom category form
  card.appendChild(el("div", { class: "row" }, [
    el("input", {
      class: "input",
      type: "text",
      placeholder: "New custom category name…",
      value: state.newCatLabel,
      oninput: (e) => { state.newCatLabel = e.target.value; },
      style: "width:220px",
    }),
    el("input", {
      class: "input",
      type: "color",
      value: state.newCatColor,
      oninput: (e) => { state.newCatColor = e.target.value; },
      style: "width:42px;height:31px;padding:2px",
      title: "Category color",
    }),
    el("button", {
      class: "btn btn-secondary btn-sm",
      text: "Add Category",
      onclick: async () => {
        try {
          state.catConfig = await API.AddCustomCategory("", state.newCatLabel, state.newCatColor, "User-defined category");
          registerCategoryColors(state.catConfig?.categories);
          toast(`Added custom category "${state.newCatLabel}".`);
          state.newCatLabel = "";
          render();
        } catch (err) {
          toast(err?.message || String(err), "err");
        }
      },
    }),
  ]));

  // Searchable extension table (shows user overrides first!)
  card.appendChild(el("input", {
    class: "input",
    type: "search",
    placeholder: "Search extensions or categories (e.g. .raw, .csv, photos)…",
    value: state.extFilterQuery,
    oninput: (e) => { state.extFilterQuery = e.target.value; render(); },
    style: "max-width:360px",
  }));

  const q = state.extFilterQuery.trim().toLowerCase();
  const entries = Object.entries(cc.extensions || {})
    .filter(([ext, cid]) => !q || ext.includes(q) || cid.includes(q) || (catLabel[cid] || "").toLowerCase().includes(q))
    .sort((a, b) => {
      const ao = overrides[a[0]] ? 0 : 1;
      const bo = overrides[b[0]] ? 0 : 1;
      if (ao !== bo) return ao - bo;
      return a[0].localeCompare(b[0]);
    });

  const shown = entries.slice(0, 60);
  const table = el("table", {}, [
    el("thead", {}, el("tr", {}, [
      el("th", { text: "Extension" }),
      el("th", { text: "Category" }),
      el("th", { text: "Source" }),
      el("th", { text: "" }),
    ])),
    el("tbody", {}, shown.map(([ext, cid]) => {
      const isCustom = Boolean(overrides[ext]);
      return el("tr", {}, [
        el("td", { class: "mono", text: ext }),
        el("td", {}, el("span", { class: "row", style: "gap:7px" }, [
          el("span", { class: "legend-swatch", style: `background:${catColor(cid)}` }),
          el("span", { text: catLabel[cid] || cid }),
        ])),
        el("td", {}, el("span", { class: isCustom ? "badge badge-accent" : "badge badge-neutral", text: isCustom ? "Custom" : "Default" })),
        el("td", { style: "text-align:right" }, isCustom ? el("button", {
          class: "btn btn-secondary btn-sm",
          text: "Reset",
          onclick: async () => {
            try {
              state.catConfig = await API.RemoveExtensionOverride(ext);
              registerCategoryColors(state.catConfig?.categories);
              toast(`Restored ${ext} to default.`);
              render();
            } catch (err) {
              toast(err?.message || String(err), "err");
            }
          },
        }) : el("span", { class: "tiny muted", text: "—" })),
      ]);
    })),
  ]);
  card.appendChild(el("div", { class: "table-wrap", style: "max-height:260px;overflow-y:auto;border:1px solid var(--border);border-radius:8px;" }, table));
  card.appendChild(el("div", { class: "tiny mono", text: `Overrides file: ${cc.configPath || "categories.json"} · Showing ${shown.length} of ${entries.length} extensions (${Object.keys(overrides).length} customized)` }));
  return card;
}

function openUninstallModal(app) {
  let includeCaches = false;
  let dryRun = true;

  const rebuild = () => {
    const est = app.bundleSize + (includeCaches ? (app.cacheSize || 0) : 0);
    const body = el("div", { class: "stack" }, [
      el("div", { class: "callout callout-info" }, [
        el("strong", { text: `${app.name} (${app.version || "—"}) · Est. ${fmtBytes(est)}. ` }),
        "Moves the app bundle to macOS Trash (recoverable until emptied). Shared dependencies and Application Support user data are never removed automatically.",
      ]),
      el("div", { class: "tiny mono", text: app.path }),
      (app.cachePaths || []).length > 0 ? el("label", { class: "row" }, [
        el("input", {
          type: "checkbox",
          checked: includeCaches,
          onchange: (e) => { includeCaches = e.target.checked; rebuild(); },
        }),
        el("span", { text: `Also move recognized cache folder(s) to Trash (${fmtBytes(app.cacheSize)})` }),
      ]) : null,
      el("label", { class: "row" }, [
        el("input", {
          type: "checkbox",
          checked: dryRun,
          onchange: (e) => { dryRun = e.target.checked; rebuild(); },
        }),
        el("span", { text: "Dry run only (validate without moving any files)" }),
      ]),
    ]);
    openModal(`Uninstall ${app.name}`, body, [
      el("button", { class: "btn btn-secondary", text: "Cancel", onclick: closeModal }),
      el("button", {
        class: dryRun ? "btn btn-primary" : "btn btn-danger",
        text: dryRun ? "Run Dry Run" : "Move App to Trash",
        onclick: async () => {
          try {
            const plan = await API.CreateAppUninstallPlan(app.path, includeCaches, dryRun);
            const res = await API.ExecuteCleanupPlan(plan.planId, true, false);
            state.cleanupHistory = (await API.GetCleanupHistory()) || [];
            showCleanupOutcome(res);
            if (!dryRun) {
              await loadApplications();
              render();
            }
          } catch (err) {
            toast("Uninstall failed: " + (err?.message || err), "err");
            closeModal();
          }
        },
      }),
    ]);
  };
  rebuild();
}

function confirmDevToolCmd(actionId, cmdLabel, description) {
  const body = el("div", { class: "stack" }, [
    el("div", { class: "callout callout-warn" }, [
      el("strong", { text: "Official CLI maintenance command. " }),
      description,
    ]),
    el("div", { class: "card mono", style: "padding:10px 12px;background:var(--bg-subtle)", text: cmdLabel }),
    el("div", { class: "tiny muted", text: "This command runs directly without a shell and is irreversible for deleted cache files (packages/modules can be re-downloaded)." }),
  ]);
  const runBtn = el("button", {
    class: "btn btn-primary",
    text: "Run Command",
    onclick: async () => {
      runBtn.disabled = true;
      runBtn.textContent = "Running…";
      try {
        const res = await API.RunDevToolCommand(actionId, true);
        const outBody = el("div", { class: "stack" }, [
          el("div", { class: res.success ? "callout callout-info" : "callout callout-danger", text: `${res.command} — ${res.success ? "completed successfully" : "reported an error"}` }),
          el("pre", { class: "mono", style: "white-space:pre-wrap;max-height:260px;overflow-y:auto;background:var(--bg-subtle);padding:10px;border-radius:8px;margin:0", text: res.output || "(no output)" }),
        ]);
        openModal("Command Output", outBody, [el("button", { class: "btn btn-primary", text: "Done", onclick: async () => { closeModal(); await loadDevTools(); render(); } })]);
      } catch (err) {
        toast("Command failed: " + (err?.message || err), "err");
        closeModal();
      }
    },
  });
  openModal("Confirm Developer Maintenance", body, [
    el("button", { class: "btn btn-secondary", text: "Cancel", onclick: closeModal }),
    runBtn,
  ]);
}

function renderScanDiffCard(latest, prev) {
  const keys = new Set([...Object.keys(latest.categoryTotals || {}), ...Object.keys(prev.categoryTotals || {})]);
  const catLabel = Object.fromEntries((state.catConfig?.categories || []).map((c) => [c.id, c.label]));
  const deltas = [];
  for (const k of keys) {
    const cur = latest.categoryTotals?.[k] || 0;
    const old = prev.categoryTotals?.[k] || 0;
    const diff = cur - old;
    if (Math.abs(diff) >= 1024 * 1024) {
      deltas.push({ id: k, label: catLabel[k] || k, cur, old, diff });
    }
  }
  deltas.sort((a, b) => Math.abs(b.diff) - Math.abs(a.diff));
  const totalDiff = (latest.allocatedBytes || 0) - (prev.allocatedBytes || 0);

  return el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h3", { class: "card-title", text: "Scan Comparison (Latest vs Previous)" }),
      el("span", {
        class: totalDiff > 0 ? "badge badge-review" : totalDiff < 0 ? "badge badge-low" : "badge badge-neutral",
        text: `${totalDiff > 0 ? "+" : ""}${fmtBytes(totalDiff)} net change`,
      }),
    ]),
    deltas.length === 0
      ? el("div", { class: "tiny muted", text: "No category changed by more than 1 MB between the last two scans." })
      : el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Category" }), el("th", { class: "num", text: "Previous" }), el("th", { class: "num", text: "Latest" }), el("th", { class: "num", text: "Change" })])),
        el("tbody", {}, deltas.slice(0, 10).map((d) =>
          el("tr", {}, [
            el("td", {}, el("span", { class: "row", style: "gap:7px" }, [el("span", { class: "legend-swatch", style: `background:${catColor(d.id)}` }), d.label])),
            el("td", { class: "num mono muted", text: fmtBytes(d.old) }),
            el("td", { class: "num mono", text: fmtBytes(d.cur) }),
            el("td", { class: "num" }, el("span", { class: d.diff > 0 ? "badge badge-review" : "badge badge-low", text: `${d.diff > 0 ? "+" : "-"}${fmtBytes(Math.abs(d.diff))}` })),
          ])
        )),
      ]),
  ]);
}

function renderPathListCard(title, desc, list, onChange) {
  return el("div", { class: "card stack" }, [
    el("div", { class: "card-header", style: "margin-bottom:0" }, [
      el("div", {}, [el("h3", { class: "card-title", text: title }), el("div", { class: "tiny muted", text: desc })]),
      el("button", {
        class: "btn btn-secondary btn-sm",
        text: "Add Folder…",
        onclick: async () => {
          try {
            const dir = await API.SelectDirectory(`Select folder for ${title}`);
            if (!dir || list.includes(dir)) return;
            await onChange([...list, dir]);
          } catch (err) {
            toast(err?.message || String(err), "err");
          }
        },
      }),
    ]),
    list.length === 0
      ? el("div", { class: "tiny muted", text: "No folders configured." })
      : el("ul", { class: "list-plain" }, list.map((p) =>
        el("li", {}, [
          el("span", { class: "mono tiny", style: "word-break:break-all", text: p }),
          el("button", { class: "btn btn-secondary btn-sm", text: "Remove", onclick: () => onChange(list.filter((x) => x !== p)) }),
        ])
      )),
  ]);
}

function settingRow(label, desc, control) {
  return el("div", { class: "setting-row" }, [
    el("div", {}, [el("div", { class: "setting-label", text: label }), el("div", { class: "setting-desc", text: desc })]),
    control,
  ]);
}

init();
