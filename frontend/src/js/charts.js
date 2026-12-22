// Pure, offline, XSS-safe SVG chart builders (zero external libraries, zero innerHTML).
import { fmtBytes, catColor } from "./utils.js";

const SVG_NS = "http://www.w3.org/2000/svg";

function svgEl(tag, attrs = {}) {
  const node = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === null) continue;
    node.setAttribute(k, String(v));
  }
  return node;
}

/**
 * Animates a numeric display inside an element using smooth ease-out cubic easing.
 */
export function animateValue(node, target, formatter, duration = 680) {
  if (!node) return;
  const end = Number(target) || 0;
  const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
  if (reduced || duration <= 0 || end === 0) {
    node.textContent = formatter(end);
    return;
  }
  const startTime = performance.now();
  const tick = (now) => {
    const p = Math.min(1, (now - startTime) / duration);
    const eased = 1 - Math.pow(1 - p, 3);
    node.textContent = formatter(end * eased);
    if (p < 1) requestAnimationFrame(tick);
    else node.textContent = formatter(end);
  };
  requestAnimationFrame(tick);
}

/**
 * Builds an interactive animated Donut Chart with dynamic hover center readout.
 */
export function createDonutChart({ segments, total, centerLabel, centerValue, subValue, size = 196, stroke = 20 }) {
  const wrap = document.createElement("div");
  wrap.className = "donut-wrap";

  const r = (size - stroke) / 2;
  const cx = size / 2;
  const cy = size / 2;
  const circ = 2 * Math.PI * r;

  const svg = svgEl("svg", {
    viewBox: `0 0 ${size} ${size}`,
    class: "donut-svg",
    role: "img",
    "aria-label": centerLabel || "Storage breakdown donut chart",
  });

  // Track circle
  svg.appendChild(svgEl("circle", {
    cx, cy, r,
    fill: "none",
    stroke: "var(--bg-subtle)",
    "stroke-width": stroke,
  }));

  const safeTotal = total > 0 ? total : 1;
  const gap = segments.length > 1 ? 2.4 : 0;
  let offset = 0;

  const centerTitle = document.createElement("div");
  centerTitle.className = "donut-center-label";
  centerTitle.textContent = centerLabel || "Used";

  const centerNum = document.createElement("div");
  centerNum.className = "donut-center-value";
  centerNum.textContent = centerValue || "—";

  const centerSub = document.createElement("div");
  centerSub.className = "donut-center-sub";
  centerSub.textContent = subValue || "";

  const resetCenter = () => {
    centerTitle.textContent = centerLabel || "Used";
    centerNum.textContent = centerValue || "—";
    centerSub.textContent = subValue || "";
  };

  const arcNodes = [];
  segments.forEach((seg, idx) => {
    if (!seg.value || seg.value <= 0) return;
    const rawLen = (seg.value / safeTotal) * circ;
    const drawLen = Math.max(2, rawLen - gap);
    const circle = svgEl("circle", {
      cx, cy, r,
      fill: "none",
      stroke: seg.color || catColor(seg.category),
      "stroke-width": stroke,
      "stroke-linecap": "butt",
      "stroke-dasharray": `0 ${circ}`,
      "stroke-dashoffset": -offset,
      class: "donut-seg",
      transform: `rotate(-90 ${cx} ${cy})`,
    });
    circle.style.setProperty("--target-dash", `${drawLen.toFixed(2)} ${circ.toFixed(2)}`);
    circle.style.transitionDelay = `${idx * 55}ms`;

    const pct = ((seg.value / safeTotal) * 100).toFixed(1);
    circle.addEventListener("mouseenter", () => {
      circle.classList.add("is-active");
      centerTitle.textContent = seg.label;
      centerNum.textContent = fmtBytes(seg.value);
      centerSub.textContent = `${pct}% of view`;
      arcNodes.forEach((n) => { if (n !== circle) n.classList.add("is-dimmed"); });
    });
    circle.addEventListener("mouseleave", () => {
      circle.classList.remove("is-active");
      arcNodes.forEach((n) => n.classList.remove("is-dimmed"));
      resetCenter();
    });
    if (seg.onClick) {
      circle.style.cursor = "pointer";
      circle.addEventListener("click", seg.onClick);
    }

    svg.appendChild(circle);
    arcNodes.push(circle);
    offset += rawLen;
  });

  // Trigger sweep animation on next frame.
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      arcNodes.forEach((c) => {
        c.setAttribute("stroke-dasharray", c.style.getPropertyValue("--target-dash"));
      });
    });
  });

  const center = document.createElement("div");
  center.className = "donut-center";
  center.appendChild(centerTitle);
  center.appendChild(centerNum);
  center.appendChild(centerSub);

  wrap.appendChild(svg);
  wrap.appendChild(center);
  return wrap;
}

/**
 * Builds an animated semicircular health/headroom gauge.
 */
export function createArcGauge({ percent, label, statusText, color = "var(--accent)", width = 180 }) {
  const height = Math.round(width * 0.62);
  const r = width * 0.39;
  const cx = width / 2;
  const cy = width * 0.50;
  const semi = Math.PI * r;
  const clamped = Math.max(0, Math.min(100, Number(percent) || 0));
  const target = (clamped / 100) * semi;

  const wrap = document.createElement("div");
  wrap.className = "gauge-wrap";

  const svg = svgEl("svg", {
    viewBox: `0 0 ${width} ${height}`,
    class: "gauge-svg",
    role: "img",
    "aria-label": `${label}: ${clamped.toFixed(0)}%`,
  });

  const arcPath = `M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}`;
  svg.appendChild(svgEl("path", {
    d: arcPath,
    fill: "none",
    stroke: "var(--bg-subtle)",
    "stroke-width": 12,
    "stroke-linecap": "round",
  }));

  const fg = svgEl("path", {
    d: arcPath,
    fill: "none",
    stroke: color,
    "stroke-width": 12,
    "stroke-linecap": "round",
    "stroke-dasharray": `0 ${semi.toFixed(2)}`,
    class: "gauge-arc",
  });
  svg.appendChild(fg);

  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      fg.setAttribute("stroke-dasharray", `${target.toFixed(2)} ${semi.toFixed(2)}`);
    });
  });

  const readout = document.createElement("div");
  readout.className = "gauge-readout";
  const pctEl = document.createElement("div");
  pctEl.className = "gauge-pct";
  animateValue(pctEl, clamped, (v) => `${v.toFixed(0)}%`, 700);
  const statusEl = document.createElement("div");
  statusEl.className = "gauge-status";
  statusEl.textContent = statusText || label;
  readout.appendChild(pctEl);
  readout.appendChild(statusEl);

  wrap.appendChild(svg);
  wrap.appendChild(readout);
  return wrap;
}

/**
 * Builds a clean, non-clipping proportional Space Map (Treemap):
 * - Top 2 categories on a tall primary row
 * - Next 3 categories on a wide secondary row (no clipped units/names)
 * - Remaining smaller categories as crisp clickable pill chips below
 * Includes a live hover readout bar showing full name, size, share, and file count.
 */
export function createTreemap(items, onSelect) {
  const wrap = document.createElement("div");
  wrap.className = "treemap-wrap";
  const valid = (items || []).filter((it) => it.allocatedSize > 0).slice(0, 12);
  const total = valid.reduce((sum, it) => sum + it.allocatedSize, 0);
  if (valid.length === 0 || total <= 0) {
    wrap.textContent = "No category data yet.";
    return wrap;
  }

  // Split into primary (top 2), secondary (next 3 that are >= 3.5%), and compact chips (rest).
  const row1 = valid.slice(0, 2);
  const row2 = [];
  const chips = [];
  for (const it of valid.slice(2)) {
    const share = (it.allocatedSize / total) * 100;
    if (row2.length < 3 && share >= 3.5) {
      row2.push(it);
    } else {
      chips.push(it);
    }
  }

  const readout = document.createElement("div");
  readout.className = "treemap-readout";
  readout.textContent = "Hover any block to inspect · Click to explore";

  const showInfo = (it) => {
    const share = ((it.allocatedSize / total) * 100).toFixed(1);
    const files = it.fileCount ? ` · ${Number(it.fileCount).toLocaleString()} files` : "";
    readout.textContent = `${it.label} — ${fmtBytes(it.allocatedSize)} (${share}% of scanned)${files}`;
  };
  const resetInfo = () => {
    readout.textContent = "Hover any block to inspect · Click to explore";
  };

  const buildRow = (rowItems, rowClass, startDelay) => {
    const rowSum = rowItems.reduce((s, it) => s + it.allocatedSize, 0) || 1;
    const rowEl = document.createElement("div");
    rowEl.className = `treemap-row ${rowClass}`;

    rowItems.forEach((it, idx) => {
      const share = (it.allocatedSize / total) * 100;
      // Keep minimum visual weight so labels never crush into slivers.
      const weight = Math.max(0.24, it.allocatedSize / rowSum);

      const tile = document.createElement("button");
      tile.type = "button";
      tile.className = "treemap-tile";
      tile.style.flex = `${weight.toFixed(3)} 1 0`;
      tile.style.setProperty("--tile-color", catColor(it.category));
      tile.style.animationDelay = `${(startDelay + idx) * 45}ms`;
      tile.title = `${it.label}: ${fmtBytes(it.allocatedSize)} (${share.toFixed(1)}%)`;

      const name = document.createElement("span");
      name.className = "treemap-name";
      name.textContent = it.label;

      const meta = document.createElement("span");
      meta.className = "treemap-meta";

      const size = document.createElement("span");
      size.className = "treemap-size";
      size.textContent = fmtBytes(it.allocatedSize);

      const pct = document.createElement("span");
      pct.className = "treemap-pct";
      pct.textContent = `${share.toFixed(1)}%`;

      meta.appendChild(size);
      meta.appendChild(pct);
      tile.appendChild(name);
      tile.appendChild(meta);

      tile.addEventListener("mouseenter", () => showInfo(it));
      tile.addEventListener("focus", () => showInfo(it));
      tile.addEventListener("mouseleave", resetInfo);
      tile.addEventListener("blur", resetInfo);
      if (onSelect) tile.addEventListener("click", () => onSelect(it));
      rowEl.appendChild(tile);
    });
    return rowEl;
  };

  wrap.appendChild(buildRow(row1, "treemap-row-primary", 0));
  if (row2.length > 0) wrap.appendChild(buildRow(row2, "treemap-row-secondary", row1.length));

  if (chips.length > 0) {
    const chipRow = document.createElement("div");
    chipRow.className = "treemap-chips";
    chips.forEach((it) => {
      const share = (it.allocatedSize / total) * 100;
      const chip = document.createElement("button");
      chip.type = "button";
      chip.className = "treemap-chip";
      chip.title = `${it.label}: ${fmtBytes(it.allocatedSize)} (${share.toFixed(1)}%)`;

      const dot = document.createElement("span");
      dot.className = "legend-swatch";
      dot.style.background = catColor(it.category);
      dot.style.flexShrink = "0";

      const label = document.createElement("span");
      label.className = "treemap-chip-label";
      label.textContent = it.label;

      const val = document.createElement("span");
      val.className = "treemap-chip-val";
      val.textContent = fmtBytes(it.allocatedSize);

      chip.appendChild(dot);
      chip.appendChild(label);
      chip.appendChild(val);
      chip.addEventListener("mouseenter", () => showInfo(it));
      chip.addEventListener("focus", () => showInfo(it));
      chip.addEventListener("mouseleave", resetInfo);
      chip.addEventListener("blur", resetInfo);
      if (onSelect) chip.addEventListener("click", () => onSelect(it));
      chipRow.appendChild(chip);
    });
    wrap.appendChild(chipRow);
  }

  wrap.appendChild(readout);
  return wrap;
}

/**
 * Builds an animated area sparkline / trend chart for scan history.
 */
export function createTrendChart(records, height = 132) {
  const width = 560;
  const padL = 12;
  const padR = 12;
  const padT = 18;
  const padB = 26;

  const wrap = document.createElement("div");
  wrap.className = "trend-wrap";

  const pts = (records || []).slice(0, 14).reverse();
  if (pts.length === 0) {
    wrap.className = "tiny muted";
    wrap.textContent = "Run a second scan to unlock storage trend graphs.";
    return wrap;
  }

  const maxVal = Math.max(...pts.map((p) => Number(p.allocatedBytes) || 0), 1);
  const minVal = Math.min(...pts.map((p) => Number(p.allocatedBytes) || 0));
  const range = Math.max(maxVal - minVal, maxVal * 0.25, 1);

  const svg = svgEl("svg", {
    viewBox: `0 0 ${width} ${height}`,
    class: "trend-svg",
    preserveAspectRatio: "none",
    role: "img",
    "aria-label": "Storage scan history trend",
  });

  // Subtle horizontal gridlines
  for (let i = 0; i <= 2; i++) {
    const gy = padT + ((height - padT - padB) * i) / 2;
    svg.appendChild(svgEl("line", {
      x1: padL, x2: width - padR, y1: gy, y2: gy,
      stroke: "var(--border)", "stroke-dasharray": "3 4",
    }));
  }

  const coords = pts.map((p, i) => {
    const x = pts.length === 1
      ? width / 2
      : padL + (i / (pts.length - 1)) * (width - padL - padR);
    const norm = ((Number(p.allocatedBytes) || 0) - Math.max(0, minVal - range * 0.15)) / (range * 1.25);
    const y = height - padB - Math.max(0.05, Math.min(0.95, norm)) * (height - padT - padB);
    return { x, y, rec: p };
  });

  if (coords.length > 1) {
    let lineD = `M ${coords[0].x.toFixed(1)} ${coords[0].y.toFixed(1)}`;
    for (let i = 1; i < coords.length; i++) {
      const prev = coords[i - 1];
      const cur = coords[i];
      const cx = (prev.x + cur.x) / 2;
      lineD += ` C ${cx.toFixed(1)} ${prev.y.toFixed(1)}, ${cx.toFixed(1)} ${cur.y.toFixed(1)}, ${cur.x.toFixed(1)} ${cur.y.toFixed(1)}`;
    }
    const areaD = `${lineD} L ${coords[coords.length - 1].x.toFixed(1)} ${(height - padB).toFixed(1)} L ${coords[0].x.toFixed(1)} ${(height - padB).toFixed(1)} Z`;

    const defs = svgEl("defs");
    const grad = svgEl("linearGradient", { id: "ms-trend-grad", x1: "0", y1: "0", x2: "0", y2: "1" });
    grad.appendChild(svgEl("stop", { offset: "0%", "stop-color": "var(--accent)", "stop-opacity": "0.32" }));
    grad.appendChild(svgEl("stop", { offset: "100%", "stop-color": "var(--accent)", "stop-opacity": "0.02" }));
    defs.appendChild(grad);
    svg.appendChild(defs);

    svg.appendChild(svgEl("path", { d: areaD, fill: "url(#ms-trend-grad)", class: "trend-area" }));
    const pathEl = svgEl("path", {
      d: lineD,
      fill: "none",
      stroke: "var(--accent)",
      "stroke-width": 2.4,
      "stroke-linecap": "round",
      class: "trend-line",
    });
    svg.appendChild(pathEl);
  }

  const tooltip = document.createElement("div");
  tooltip.className = "trend-caption";
  const latest = pts[pts.length - 1];
  tooltip.textContent = `Latest: ${fmtBytes(latest.allocatedBytes)} (${pts.length} scan${pts.length === 1 ? "" : "s"} recorded)`;

  coords.forEach(({ x, y, rec }) => {
    const dot = svgEl("circle", {
      cx: x.toFixed(1),
      cy: y.toFixed(1),
      r: 4.5,
      fill: "var(--bg-surface)",
      stroke: "var(--accent)",
      "stroke-width": 2.2,
      class: "trend-dot",
    });
    dot.addEventListener("mouseenter", () => {
      const dt = rec.startedAt ? new Date(rec.startedAt).toLocaleDateString(undefined, { month: "short", day: "numeric" }) : "";
      tooltip.textContent = `${dt} · ${rec.mode} scan · ${fmtBytes(rec.allocatedBytes)} allocated · ${Number(rec.totalFiles || 0).toLocaleString()} files`;
    });
    svg.appendChild(dot);
  });

  wrap.appendChild(svg);
  wrap.appendChild(tooltip);
  return wrap;
}
