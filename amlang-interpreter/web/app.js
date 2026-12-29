"use strict";

const byID = (id) => document.getElementById(id);
const source = byID("source");
const stage = byID("stage");
const tabs = [...document.querySelectorAll('.stage-tabs [role="tab"]')];
const tabKeys = ["tokens", "ast", "trace"];
const viewTabs = [...document.querySelectorAll('.view-tabs [role="tab"]')];
const countFormat = new Intl.NumberFormat();
const tokenPageSize = 80;
const diagramZoom = { ast: 100, trace: 100 };
const minDiagramZoom = 10;
const maxDiagramZoom = 200;
const diagramZoomStep = 25;
const phaseNames = { lexer: "Lexer", parser: "Parser", evaluation: "Evaluation" };
const kindNames = {
  bind: "Declaration",
  assign: "Assignment",
  print: "Print",
  block: "Block",
  if: "If",
  while: "While",
  function: "Function",
  parameter: "Parameter",
  return: "Return",
  call: "Call",
  integer: "Integer",
  boolean: "Boolean",
  name: "Name",
  unary: "Unary",
  binary: "Binary",
};

let sampleNames = [];
let activeFile = "";
let sourceRevision = 0;
let sampleRequest = 0;
let running = false;
let activeTab = "ast";
let report = null;
let tokenPage = 0;
let selectedStatement = 0;
let traceIndex = 0;

function element(tag, className, text) {
  const item = document.createElement(tag);
  if (className) item.className = className;
  if (text !== undefined) item.textContent = text;
  return item;
}

function button(text, onClick, { disabled = false, id, label } = {}) {
  const control = element("button", "quiet-button", text);
  control.type = "button";
  control.disabled = disabled;
  if (id) control.id = id;
  if (label) control.setAttribute("aria-label", label);
  control.addEventListener("click", onClick);
  return control;
}

function syncEditorScroll() {
  byID("syntax").scrollTop = source.scrollTop;
  byID("syntax").scrollLeft = source.scrollLeft;
  byID("line-numbers").style.transform = "translateY(" + (-source.scrollTop) + "px)";
}

function updateEditor() {
  const text = source.value;
  const highlighted = document.createDocumentFragment();
  const lexicalChunks = /[A-Za-z_][A-Za-z_0-9]*|[0-9]+|[+\-*/=(){};,<>!]/g;
  let offset = 0;
  for (const match of text.matchAll(lexicalChunks)) {
    const word = match[0];
    let className = "";
    if (word === "fn" || word === "return") {
      className = "syntax-keyword syntax-function-keyword";
    } else if (
      word === "let" ||
      word === "print" ||
      word === "true" ||
      word === "false" ||
      word === "if" ||
      word === "else" ||
      word === "while"
    ) className = "syntax-keyword";
    else if (/^[0-9]/.test(word)) className = "syntax-number";
    else if (!/^[A-Za-z_]/.test(word)) className = "syntax-symbol";
    if (!className) continue;
    highlighted.append(text.slice(offset, match.index), element("span", className, word));
    offset = match.index + word.length;
  }
  highlighted.append(text.slice(offset), "\n");
  byID("highlight").replaceChildren(highlighted);
  const lines = text.split("\n").length;
  byID("line-numbers").textContent = Array.from({ length: lines }, (_, index) => index + 1).join("\n");
  byID("source-lines").textContent = countFormat.format(lines) + (lines === 1 ? " line" : " lines");
  syncEditorScroll();
}

async function request(path, options) {
  const response = await fetch(path, options);
  if (!response.ok) {
    const message = (await response.text()).trim();
    throw new Error(message || "Request failed (" + response.status + ").");
  }
  return response;
}

function showSampleMessage(message) {
  const status = byID("sample-message");
  status.textContent = message;
  status.hidden = !message;
}

function renderSamples() {
  const list = byID("samples");
  list.replaceChildren();
  for (const name of sampleNames) {
    const sample = button(name, () => loadSample(name));
    sample.className = "sample-button";
    sample.title = name;
    sample.setAttribute("aria-pressed", String(name === activeFile));
    list.append(sample);
  }
}

async function refreshSamples() {
  const refetch = byID("refresh-samples");
  refetch.disabled = true;
  showSampleMessage("");
  try {
    sampleNames = await (await request("/api/samples", { cache: "no-store" })).json();
    renderSamples();
    if (sampleNames.length === 0) showSampleMessage("No .aml files in code-samples.");
    return true;
  } catch (error) {
    showSampleMessage(error.message);
    return false;
  } finally {
    refetch.disabled = false;
  }
}

async function loadSample(name, autoRun = false) {
  const requestID = ++sampleRequest;
  const revision = sourceRevision;
  showSampleMessage("");
  try {
    const body = await request("/api/samples/" + encodeURIComponent(name), { cache: "no-store" });
    const text = await body.text();
    if (requestID !== sampleRequest || revision !== sourceRevision) return;
    source.value = text;
    source.scrollTop = 0;
    source.scrollLeft = 0;
    sourceRevision++;
    activeFile = name;
    byID("active-file").textContent = name;
    byID("source-state").textContent = autoRun ? "" : "Ready to run";
    for (const sample of byID("samples").children) {
      sample.setAttribute("aria-pressed", String(sample.textContent === activeFile));
    }
    report = null;
    updateEditor();
    renderResult();
    if (autoRun) await runSource();
  } catch (error) {
    if (requestID === sampleRequest) showSampleMessage(error.message);
  }
}

async function runSource() {
  if (running) return;
  const revision = sourceRevision;
  running = true;
  byID("run").disabled = true;
  byID("run-label").textContent = "Running…";
  byID("run-status").textContent = "Running…";
  byID("run-status").dataset.state = "";
  try {
    const response = await request("/api/run", {
      method: "POST",
      headers: { "Content-Type": "text/plain; charset=utf-8" },
      body: source.value,
    });
    const result = await response.json();
    if (revision !== sourceRevision) return;
    report = result;
    report.tokens ||= [];
    report.statements ||= [];
    report.trace ||= [];
    tokenPage = 0;
    traceIndex = 0;
    selectedStatement = report.statements.length <= 8
      ? Math.max(0, report.statements.findLastIndex((node) => node.kind === "print"))
      : Math.max(0, report.statements.findIndex((node) => node.kind === "print"));
    byID("source-state").textContent = "";
    if (report.error) activeTab = { lexer: "tokens", parser: "ast", evaluation: "trace" }[report.phase] || activeTab;
  } catch (error) {
    if (revision !== sourceRevision) return;
    report = { tokens: [], statements: [], trace: [], output: "", error: error.message };
  } finally {
    running = false;
    byID("run").disabled = false;
    byID("run-label").textContent = "Run source";
    renderResult();
  }
}

function renderResult() {
  const output = byID("output");
  const diagnostic = byID("diagnostic");
  const status = byID("run-status");
  output.textContent = report?.output || (report ? "No output." : "Run source to see its output.");
  output.dataset.empty = String(!report?.output);
  diagnostic.textContent = report?.error || "";
  diagnostic.hidden = !report?.error;
  status.textContent = report ? (report.error ? (phaseNames[report.phase] || "Run") + " error" : "Completed") : "";
  status.dataset.state = report ? (report.error ? "error" : "success") : "";
  byID("token-count").textContent = report?.tokens.length ? countFormat.format(report.tokens.length) : "";
  byID("statement-count").textContent = report?.statements.length ? countFormat.format(report.statements.length) : "";
  byID("trace-count").textContent = report?.trace.length ? countFormat.format(report.trace.length) : "";
  renderStage();
}

function renderStage(focusID) {
  for (let index = 0; index < tabs.length; index++) {
    const selected = tabKeys[index] === activeTab;
    tabs[index].setAttribute("aria-selected", String(selected));
    tabs[index].tabIndex = selected ? 0 : -1;
  }
  stage.setAttribute("aria-labelledby", "tab-" + activeTab);
  stage.replaceChildren();
  byID("stage-hint").textContent = { tokens: "Token stream", ast: "Syntax tree", trace: "Executed steps", }[activeTab];
  if (!report) {
    stage.append(element("p", "empty-state", "Run source to inspect the interpreter."));
    return;
  }
  if (activeTab === "tokens") renderTokens();
  if (activeTab === "ast") renderAST();
  if (activeTab === "trace") renderTrace();
  if (focusID) byID(focusID)?.focus({ preventScroll: true });
}

function makeToolbar(title, description) {
  const toolbar = element("div", "stage-toolbar");
  const heading = element("div");
  heading.append(element("p", "stage-title", title));
  if (description) heading.append(element("p", "stage-copy", description));
  toolbar.append(heading);
  return toolbar;
}

function renderTokens() {
  if (report.tokens.length === 0) {
    stage.append(element("p", "empty-state", "The lexer stopped before returning a token stream."));
    return;
  }
  stage.append(makeToolbar("Tokens", "In source order, including EOF."));
  const start = tokenPage * tokenPageSize;
  const end = Math.min(start + tokenPageSize, report.tokens.length);
  const scroll = element("div", "table-scroll");
  const table = element("table");
  table.setAttribute("aria-label", "Lexer tokens");
  const header = element("tr");
  for (const label of ["Kind", "Text", "Line:column"]) {
    const th = element("th", "", label);
    th.scope = "col";
    header.append(th);
  }
  const thead = element("thead");
  thead.append(header);
  const tbody = element("tbody");
  for (const token of report.tokens.slice(start, end)) {
    const row = element("tr");
    const kind = element("td", "", token.Kind === "interger" ? "integer" : token.Kind);
    kind.title = "Raw kind: " + token.Kind;
    row.append(kind, element("td", "", token.Text || "—"), element("td", "", token.Line + ":" + token.Column));
    tbody.append(row);
  }
  table.append(thead, tbody);
  scroll.append(table);
  stage.append(scroll);
  if (report.tokens.length <= tokenPageSize) return;
  const pager = element("div", "pager");
  pager.append(
    button("Previous", () => { tokenPage--; renderStage("token-previous"); }, { disabled: start === 0, id: "token-previous" }),
    element("span", "", countFormat.format(start + 1) + "–" + countFormat.format(end) + " / " + countFormat.format(report.tokens.length)),
    button("Next", () => { tokenPage++; renderStage("token-next"); }, { disabled: end === report.tokens.length, id: "token-next" }),
  );
  stage.append(pager);
}

function statementName(node, index) {
  let label = kindNames[node.kind] || node.kind;

  if (node.kind === "bind") {
    label = "let " + node.text;
  }

  if (node.kind === "assign") {
    label = node.text + " =";
  }

  return (index + 1) + ". " + label;
}

function statementSelector(index, onChange, count = report.statements.length) {
  const wrap = element("div", "select-wrap");
  const select = element("select", "statement-select");
  select.id = "statement-select";
  select.setAttribute("aria-label", "Statement");
  for (let i = 0; i < count; i++) {
    const option = element("option", "", statementName(report.statements[i], i));
    option.value = i;
    select.append(option);
  }
  select.value = index;
  select.addEventListener("change", () => onChange(Number(select.value)));
  wrap.append(select);
  return wrap;
}

function buildTree(node, activeID) {
  const branch = element("li");
  const card = element("div", "tree-node");
  card.dataset.kind = node.kind;
  if (node.id === activeID) card.classList.add("active");
  if (node.line) card.title = "Line " + node.line + ", column " + node.column;
  card.append(element("span", "node-kind", kindNames[node.kind] || node.kind));
  if (node.text) card.append(element("code", "node-value", node.text));
  branch.append(card);
  if (node.children?.length) {
    const children = element("ul");
    for (const child of node.children) children.append(buildTree(child, activeID));
    branch.append(children);
  }
  return branch;
}

function makeDiagram(index, activeID = "") {
  const view = activeID ? "trace" : "ast";
  const panel = element("div", "diagram-panel");
  const controls = element("div", "diagram-controls");
  controls.setAttribute("role", "group");
  controls.setAttribute("aria-label", "Syntax tree zoom");
  const diagram = element("div", "diagram");
  diagram.tabIndex = 0;
  diagram.setAttribute("aria-label", "Syntax tree for statement " + (index + 1));
  const tree = element("ul", "tree");
  const root = buildTree(report.statements[index], activeID);
  tree.append(root);
  diagram.append(tree);

  const zoomOut = button("−", () => setZoom(diagramZoom[view] - diagramZoomStep), { label: "Zoom out" });
  const reset = button("", () => setZoom(100));
  const zoomIn = button("+", () => setZoom(diagramZoom[view] + diagramZoomStep), { label: "Zoom in" });
  const fit = button("Fit", fitTree, { label: "Fit syntax tree to panel" });
  controls.append(zoomOut, reset, zoomIn, fit);
  panel.append(controls, diagram);

  function updateZoom() {
    const percent = diagramZoom[view];
    tree.style.zoom = percent / 100;
    reset.textContent = percent + "%";
    reset.setAttribute("aria-label", "Reset syntax tree zoom, currently " + percent + "%");
    zoomOut.disabled = percent === minDiagramZoom;
    zoomIn.disabled = percent === maxDiagramZoom;
  }

  function setZoom(percent) {
    const next = Math.max(minDiagramZoom, Math.min(maxDiagramZoom, percent));
    if (next === diagramZoom[view]) return;

    const viewport = diagram.getBoundingClientRect();
    const centerX = viewport.left + diagram.clientLeft + diagram.clientWidth / 2;
    const centerY = viewport.top + diagram.clientTop + diagram.clientHeight / 2;
    const before = tree.getBoundingClientRect();
    const anchorX = Math.max(0, Math.min(1, (centerX - before.left) / before.width));
    const anchorY = Math.max(0, Math.min(1, (centerY - before.top) / before.height));

    diagramZoom[view] = next;
    updateZoom();

    const after = tree.getBoundingClientRect();
    diagram.scrollBy(after.left + anchorX * after.width - centerX, after.top + anchorY * after.height - centerY);
  }

  function fitTree() {
    const style = getComputedStyle(diagram);
    const width = diagram.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    const height = diagram.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
    const bounds = tree.getBoundingClientRect();
    const ratio = Math.min(width / bounds.width, height / bounds.height);
    setZoom(Math.min(100, Math.floor(diagramZoom[view] * ratio)));
    diagram.scrollTo(0, 0);
  }

  diagram.addEventListener("keydown", (event) => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const keys = { "-": -diagramZoomStep, "+": diagramZoomStep, "=": diagramZoomStep };
    if (event.key === "0") {
      setZoom(100);
    } else if (keys[event.key] !== undefined) {
      setZoom(diagramZoom[view] + keys[event.key]);
    } else {
      return;
    }
    event.preventDefault();
  });

  updateZoom();
  requestAnimationFrame(() => {
    if (!diagram.isConnected) return;
    const node = tree.querySelector(".tree-node.active") ?? root.firstElementChild;
    const bounds = node.getBoundingClientRect();
    const viewport = diagram.getBoundingClientRect();
    const left = viewport.left + diagram.clientLeft;
    const top = viewport.top + diagram.clientTop;
    const right = left + diagram.clientWidth;
    const bottom = top + diagram.clientHeight;
    if (bounds.left < left || bounds.right > right) {
      diagram.scrollLeft += (bounds.left + bounds.right - left - right) / 2;
    }
    if (bounds.top < top || bounds.bottom > bottom) {
      diagram.scrollTop += (bounds.top + bounds.bottom - top - bottom) / 2;
    }
  });
  return panel;
}

function renderAST() {
  if (report.statements.length === 0) {
    stage.append(element("p", "empty-state", report.error ? "A complete tree is available after parsing succeeds." : "The program contains no statements."));
    return;
  }
  const toolbar = makeToolbar("Abstract syntax tree", "Select a statement to inspect its expression.");
  toolbar.append(statementSelector(selectedStatement, (index) => {
    selectedStatement = index;
    renderStage("statement-select");
  }));
  stage.append(toolbar, makeDiagram(selectedStatement));
}

function stepName(step) {
  if (step.kind === "bind") return "Bind " + step.text;
  if (step.kind === "print") return "Print";
  if (step.kind === "enter") return "Enter " + step.text;
  if (step.kind === "return") return "Return";
  return (kindNames[step.kind] || step.kind) + " " + (step.text || "");
}

function renderCallStack(step, stepIndex) {
  const panel = element("section", "call-stack");
  const heading = element("h3", "", "Call stack");
  heading.id = "call-stack-title";
  panel.setAttribute("aria-labelledby", heading.id);
  const header = element("div", "call-stack-header");
  header.append(heading, element("span", "call-stack-depth", "Depth " + countFormat.format(step.depth)));
  panel.append(header);

  const list = element("ol", "call-stack-frames");
  list.setAttribute("aria-label", "Frames, innermost first");
  list.setAttribute("role", "list");
  for (let id = step.frameId; id > 0;) {
    const frame = report.callFrames[id - 1];
    const row = element("li", "call-stack-frame");
    const values = (frame.parameters || []).map((parameter) => {
      const value = parameter.values.findLast((revision) => revision.step <= stepIndex);
      return parameter.name + " = " + value.value;
    });
    row.append(
      element("code", "call-stack-name", frame.name + "(" + values.join(", ") + ")"),
      element("span", "call-stack-site", "Called at " + frame.line + ":" + frame.column),
    );
    if (id === step.frameId) {
      row.setAttribute("aria-current", "true");
      if (step.kind === "return" && !step.error) {
        row.append(element("span", "call-stack-state", "Returning"));
      }
    }
    list.append(row);
    id = frame.parentId;
  }

  const program = element("li", "call-stack-frame");
  program.append(element("code", "call-stack-name", "Program"));
  if (step.frameId === 0) program.setAttribute("aria-current", "true");
  list.append(program);
  panel.append(list);
  return panel;
}

function renderTrace() {
  const trace = report.trace;
  if (trace.length === 0) {
    stage.append(element("p", "empty-state", report.error ? "Execution did not start." : "The program has no evaluation steps."));
    return;
  }
  const focus = trace[traceIndex];
  const toolbar = makeToolbar(
    "Evaluation order",
    "Follow the executed expressions and statements.",
  );
  toolbar.append(statementSelector(focus.statement - 1, (index) => {
    const match = trace.findIndex((entry) => entry.statement === index + 1);
    if (match >= 0) traceIndex = match;
    renderStage("statement-select");
  }));
  stage.append(toolbar);

  const steps = element("div", "trace-steps");
  steps.setAttribute("aria-label", "Evaluation steps in execution order");
  const from = Math.max(0, Math.min(traceIndex - 2, trace.length - 5));
  const until = Math.min(from + 5, trace.length);
  for (let index = from; index < until; index++) {
    const step = trace[index];
    const label = stepName(step);
    const action = button("", () => {
      traceIndex = index;
      renderStage("trace-step-" + index);
    }, { id: "trace-step-" + index, label: "Step " + (index + 1) + ": " + label });
    action.classList.add("trace-step");
    action.dataset.error = String(Boolean(step.error));
    action.title = (index + 1) + ". " + label;
    if (index === traceIndex) action.setAttribute("aria-current", "step");
    action.append(element("span", "trace-label", (index + 1) + ". " + label), element("span", "trace-value", step.error ? "Error" : step.value || "—"));
    if (index > from) {
      const arrow = element("span", "trace-arrow", "→");
      arrow.setAttribute("aria-hidden", "true");
      steps.append(arrow);
    }
    steps.append(action);
  }
  stage.append(steps);

  const detail = element("p", "trace-detail", focus.error || (focus.kind === "enter" ? stepName(focus) : stepName(focus) + " → " + (focus.value || "—")));
  detail.dataset.error = String(Boolean(focus.error));
  stage.append(detail);
  const pager = element("div", "pager");
  pager.append(
    button("Previous", () => { traceIndex--; renderStage("trace-previous"); }, { disabled: traceIndex === 0, id: "trace-previous" }),
    element("span", "", (traceIndex + 1) + " / " + countFormat.format(trace.length)),
    button("Next", () => { traceIndex++; renderStage("trace-next"); }, { disabled: traceIndex === trace.length - 1, id: "trace-next" }),
  );
  const inspection = element("div", "trace-inspection");
  inspection.append(renderCallStack(focus, traceIndex), makeDiagram(focus.statement - 1, focus.nodeId));
  stage.append(pager, inspection);
  steps.querySelector('[aria-current="step"]')?.scrollIntoView({ block: "nearest", inline: "nearest" });
}

source.addEventListener("input", () => {
  sourceRevision++;
  byID("source-state").textContent = report ? "Source changed since last run" : "";
  updateEditor();
});
source.addEventListener("scroll", syncEditorScroll);
byID("run").addEventListener("click", runSource);
byID("refresh-samples").addEventListener("click", refreshSamples);

function tabIndexForKey(key, index, count) {
  switch (key) {
    case "ArrowLeft": return (index + count - 1) % count;
    case "ArrowRight": return (index + 1) % count;
    case "Home": return 0;
    case "End": return count - 1;
    default: return null;
  }
}

function syncWorkbenchView() {
  const anchor = location.hash.slice(1);
  const section = anchor.startsWith("spec-") ? byID(anchor) : null;
  const showSpecs = anchor === "specs" || Boolean(section);
  for (const tab of viewTabs) {
    const panel = byID(tab.getAttribute("aria-controls"));
    const selected = panel.id === (showSpecs ? "specs" : "ide");
    tab.setAttribute("aria-selected", String(selected));
    tab.tabIndex = selected ? 0 : -1;
    panel.hidden = !selected;
  }
  byID("run").hidden = showSpecs;
  if (section) section.scrollIntoView({ block: "start" });
}

function selectWorkbenchView(tab) {
  const hash = tab.id === "tab-specs" ? "#specs" : "";
  if (location.hash !== hash) {
    history.pushState(null, "", location.pathname + location.search + hash);
  }
  syncWorkbenchView();
}

for (const [index, tab] of viewTabs.entries()) {
  tab.addEventListener("click", () => selectWorkbenchView(tab));
  tab.addEventListener("keydown", (event) => {
    const next = tabIndexForKey(event.key, index, viewTabs.length);
    if (next === null) return;
    event.preventDefault();
    selectWorkbenchView(viewTabs[next]);
    viewTabs[next].focus();
  });
}
window.addEventListener("hashchange", syncWorkbenchView);
syncWorkbenchView();

const tokenFilter = byID("token-filter");
const specTokenRows = [...document.querySelectorAll("#spec-token-table tbody tr")];
function filterSpecTokens() {
  const query = tokenFilter.value.trim().toLowerCase();
  let matches = 0;
  for (const row of specTokenRows) {
    row.hidden = !row.textContent.toLowerCase().includes(query);
    if (!row.hidden) matches++;
  }
  byID("token-filter-status").textContent = matches === 0 ? "No matching tokens" : countFormat.format(matches) + (matches === 1 ? " token" : " tokens");
}
tokenFilter.addEventListener("input", filterSpecTokens);
filterSpecTokens();

for (let index = 0; index < tabs.length; index++) {
  tabs[index].addEventListener("click", () => {
    activeTab = tabKeys[index];
    renderStage();
  });
  tabs[index].addEventListener("keydown", (event) => {
    const next = tabIndexForKey(event.key, index, tabs.length);
    if (next === null) return;
    event.preventDefault();
    activeTab = tabKeys[next];
    renderStage(tabs[next].id);
  });
}

document.addEventListener("keydown", (event) => {
  if (byID("ide").hidden || !(event.ctrlKey || event.metaKey) || event.key !== "Enter") return;
  event.preventDefault();
  runSource();
});
byID("run-shortcut").textContent = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘ Enter" : "Ctrl Enter";
updateEditor();
renderResult();
refreshSamples().then((loaded) => {
  if (sourceRevision !== 0 || running) return;
  if (loaded && sampleNames.includes("01-arithmetic-precedence.aml")) {
    loadSample("01-arithmetic-precedence.aml", true);
  }
  else runSource();
});
