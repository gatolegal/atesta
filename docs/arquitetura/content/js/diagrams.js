// Renders ```mermaid blocks (emitted as <pre class="diagram">) and makes each diagram zoomable:
// click it to open a full-screen viewer with zoom buttons, or open it as an SVG in a new tab.
import mermaid from "https://cdn.jsdelivr.net/npm/mermaid@11.4.1/dist/mermaid.esm.min.mjs";

const ZOOM_STEP = 1.25;

// Rótulos no idioma da página (o site tem português e inglês).
const PT = (document.documentElement.lang || "").toLowerCase().startsWith("pt");
const T = PT
  ? { full: "Tela cheia", tab: "Abrir em nova aba", viewer: "Visualizador de diagrama", zin: "Aproximar (+)", zout: "Afastar (−)", fit: "Ajustar", close: "Fechar (Esc)" }
  : { full: "Full screen", tab: "Open in new tab", viewer: "Diagram viewer", zin: "Zoom in (+)", zout: "Zoom out (−)", fit: "Fit", close: "Close (Esc)" };
const sources = [...document.querySelectorAll("pre.diagram")].map((pre) => {
  const figure = document.createElement("figure");
  figure.className = "diagram";
  figure.dataset.source = pre.textContent;
  pre.replaceWith(figure);
  return figure;
});

const THEMES = { light: "default", dark: "dark" };

function isDark() {
  return document.body.getAttribute("data-md-color-scheme") === "slate";
}

// Each diagram is rendered once per theme; CSS shows the one that matches the page
// (and always the light one when printing), so switching themes needs no re-render.
async function renderAll() {
  for (const [variant, theme] of Object.entries(THEMES)) {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      theme,
      themeVariables: { fontSize: "16px" },
      flowchart: { useMaxWidth: true, htmlLabels: true, padding: 12 },
    });
    for (const [index, figure] of sources.entries()) {
      const { svg } = await mermaid.render(`diagram-${index}-${variant}`, figure.dataset.source);
      const holder = document.createElement("div");
      holder.className = `diagram__svg diagram__svg--${variant}`;
      holder.innerHTML = svg;
      holder.addEventListener("click", () => openViewer(figure));
      figure.append(holder);
    }
  }
  sources.forEach((figure) => figure.append(toolbar(figure)));
}

function visibleSvg(figure) {
  return figure.querySelector(`.diagram__svg--${isDark() ? "dark" : "light"} svg`);
}

function button(label, onClick) {
  const element = document.createElement("button");
  element.type = "button";
  element.textContent = label;
  element.addEventListener("click", (event) => {
    event.stopPropagation();
    onClick();
  });
  return element;
}

function toolbar(figure) {
  const bar = document.createElement("figcaption");
  bar.append(
    button(T.full, () => openViewer(figure)),
    button(T.tab, () => openInNewTab(figure)),
  );
  return bar;
}

function svgFile(figure) {
  const svg = visibleSvg(figure).cloneNode(true);
  svg.style.backgroundColor = isDark() ? "#1e2129" : "#ffffff";
  return new Blob([new XMLSerializer().serializeToString(svg)], { type: "image/svg+xml" });
}

function openInNewTab(figure) {
  window.open(URL.createObjectURL(svgFile(figure)), "_blank", "noopener");
}

function openViewer(figure) {
  const original = visibleSvg(figure);
  const naturalWidth = original.viewBox.baseVal.width || original.getBoundingClientRect().width;
  // Mermaid scopes the diagram's styles to its id, so the copy gets a new id and matching styles.
  const svg = original.cloneNode(true);
  const viewerId = `${original.id}-viewer`;
  svg.id = viewerId;
  svg.querySelectorAll("style").forEach((style) => {
    style.textContent = style.textContent.replaceAll(`#${original.id}`, `#${viewerId}`);
  });
  svg.style.maxWidth = "none";
  svg.style.height = "auto";

  const overlay = document.createElement("div");
  overlay.className = "diagram-viewer";
  overlay.setAttribute("role", "dialog");
  overlay.setAttribute("aria-label", T.viewer);
  const canvas = document.createElement("div");
  canvas.className = "diagram-viewer__canvas";
  canvas.append(svg);

  const fit = Math.min(window.innerWidth * 0.95, naturalWidth * 2);
  let width = Math.max(fit, naturalWidth);
  const apply = () => { svg.style.width = `${Math.round(width)}px`; };
  const close = () => {
    overlay.remove();
    document.removeEventListener("keydown", onKey);
  };
  const onKey = (event) => {
    if (event.key === "Escape") close();
    if (event.key === "+" || event.key === "=") { width *= ZOOM_STEP; apply(); }
    if (event.key === "-") { width /= ZOOM_STEP; apply(); }
  };

  const controls = document.createElement("div");
  controls.className = "diagram-viewer__controls";
  controls.append(
    button(T.zin, () => { width *= ZOOM_STEP; apply(); }),
    button(T.zout, () => { width /= ZOOM_STEP; apply(); }),
    button(T.fit, () => { width = fit; apply(); }),
    button(T.tab, () => openInNewTab(figure)),
    button(T.close, close),
  );
  overlay.append(controls, canvas);
  document.body.append(overlay);
  document.addEventListener("keydown", onKey);
  apply();
}

renderAll();
