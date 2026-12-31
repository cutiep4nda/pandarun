import { Editor } from "./editor.ts";
import { describeRejection, describeResult, formatKB, formatMs, unreachable, wasMeasured, type Message, type RunResult } from "./result.ts";
import { sampleInput, samples } from "./samples.ts";

const tokenKey = "pandarun:token";
const saveDelay = 300;

function element<T extends HTMLElement>(id: string): T {
  const found = document.getElementById(id);
  if (!found) throw new Error(`#${id} is missing from index.html`);
  return found as T;
}

const languageSelect = element<HTMLSelectElement>("language");
const runButton = element<HTMLButtonElement>("run");
const downloadButton = element<HTMLButtonElement>("download");
const themeButton = element<HTMLButtonElement>("theme");
const themeName = element("theme-name");
const stdin = element<HTMLTextAreaElement>("stdin");
const statusLine = element("status");
const elapsed = element("elapsed");
const measured = element("measured");
const measurements = element("measurements");
const output = element("result");
const tokenDialog = element<HTMLDialogElement>("token-dialog");
const tokenInput = element<HTMLInputElement>("token");

// Browsers can refuse storage, for example in private mode. Everything else
// must keep working then.
function load(key: string, storage: () => Storage = () => localStorage): string | null {
  try {
    return storage().getItem(key);
  } catch {
    return null;
  }
}

function save(key: string, value: string, storage: () => Storage = () => localStorage): void {
  try {
    storage().setItem(key, value);
  } catch {
    // Not saved.
  }
}

// Autosave.

let saveTimer: number | undefined;

function saveNow(): void {
  if (saveTimer === undefined) return;
  clearTimeout(saveTimer);
  saveTimer = undefined;
  save(`pandarun:source:${languageSelect.value}`, editor.text);
  save("pandarun:stdin", stdin.value);
}

function saveSoon(): void {
  clearTimeout(saveTimer);
  saveTimer = window.setTimeout(saveNow, saveDelay);
}

const editor = new Editor(element("editor"), saveSoon);
stdin.value = load("pandarun:stdin") ?? sampleInput;
stdin.addEventListener("input", saveSoon);
window.addEventListener("pagehide", saveNow);

// Theme. Without a choice the page follows the system.

const systemDark = matchMedia("(prefers-color-scheme: dark)");

function showTheme(): void {
  const chosen = document.documentElement.dataset.theme;
  const dark = chosen ? chosen === "dark" : systemDark.matches;
  themeName.textContent = dark ? "Light" : "Dark";
  themeButton.value = dark ? "light" : "dark";
  // On small screens only the name is visible.
  themeButton.setAttribute("aria-label", `${themeName.textContent} theme`);
}

const savedTheme = load("pandarun:theme");
if (savedTheme === "light" || savedTheme === "dark") document.documentElement.dataset.theme = savedTheme;
showTheme();
systemDark.addEventListener("change", showTheme);
themeButton.addEventListener("click", () => {
  document.documentElement.dataset.theme = themeButton.value;
  save("pandarun:theme", themeButton.value);
  showTheme();
});

// Output. Program output is only ever set as text.

function textElement(tag: string, text: string): HTMLElement {
  const created = document.createElement(tag);
  created.textContent = text;
  return created;
}

function show(message: Message, ...content: HTMLElement[]): void {
  statusLine.textContent = message.title;
  statusLine.dataset.tone = message.tone;
  measured.hidden = true;
  output.replaceChildren(...message.details.map((text) => textElement("p", text)), ...content);
  output.scrollTop = 0;
}

function showResult(result: RunResult): void {
  const blocks: HTMLElement[] = [];
  const block = (title: string, text: string) => {
    if (text) blocks.push(textElement("h3", title), textElement("pre", text));
  };
  block("Compiler", result.compile_output);
  block("stdout", result.stdout);
  block("stderr", result.stderr);
  show(describeResult(result), ...blocks);

  if (!wasMeasured(result)) return;
  measurements.replaceChildren(
    ...[
      ["CPU time", formatMs(result.cpu_ms), ""],
      ["Memory", formatKB(result.memory_kb), ""],
      ["Wall time", formatMs(result.wall_ms), "secondary"],
    ].map(([label = "", value = "", className = ""]) => {
      const row = document.createElement("div");
      row.className = className;
      row.append(textElement("dt", label), textElement("dd", value));
      return row;
    }),
  );
  measured.hidden = false;
}

// Runs.

let active: AbortController | undefined;

async function readError(response: Response): Promise<{ code: string; message: string }> {
  try {
    const { error } = await response.json();
    if (typeof error.code === "string" && typeof error.message === "string") return error;
  } catch {
    // Not an answer from Pandarun, for example a proxy's error page.
  }
  return { code: "", message: "" };
}

async function run(): Promise<void> {
  if (active || runButton.disabled || tokenDialog.open) return;
  const controller = new AbortController();
  active = controller;
  runButton.textContent = "Stop";
  runButton.classList.add("stop");
  show({ tone: "plain", title: "Running or waiting in the queue", details: [] });
  const start = performance.now();
  const showElapsed = () => (elapsed.textContent = `${Math.floor((performance.now() - start) / 1000)} s`);
  showElapsed();
  const timer = setInterval(showElapsed, 1000);
  if (matchMedia("(max-width: 760px)").matches) {
    document.querySelector(".output")?.scrollIntoView();
  }

  let needsToken = false;
  try {
    const token = load(tokenKey, () => sessionStorage) ?? enteredToken;
    const response = await fetch("/api/v1/runs", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...(token && { Authorization: `Bearer ${token}` }) },
      body: JSON.stringify({ language: languageSelect.value, source: editor.text, stdin: stdin.value }),
      signal: controller.signal,
    });
    if (response.ok) {
      showResult(await response.json());
    } else {
      const { code, message } = await readError(response);
      show(describeRejection(response.status, code, message, response.headers.get("Retry-After")));
      needsToken = code === "unauthorized";
    }
  } catch {
    show(controller.signal.aborted ? { tone: "plain", title: "Stopped", details: ["You stopped the run."] } : unreachable);
  } finally {
    clearInterval(timer);
    elapsed.textContent = "";
    active = undefined;
    runButton.textContent = "Run";
    runButton.classList.remove("stop");
  }
  if (needsToken) {
    tokenInput.value = "";
    tokenDialog.showModal();
  }
}

runButton.addEventListener("click", (event) => {
  if (!active) void run();
  // The second click of a double click on Run must not stop it again.
  else if (event.detail < 2) active.abort();
});

// In the capture phase, because the editor has its own binding for this key.
window.addEventListener(
  "keydown",
  (event) => {
    if (event.key !== "Enter" || !(event.ctrlKey || event.metaKey)) return;
    event.preventDefault();
    event.stopPropagation();
    if (!event.repeat) void run();
  },
  { capture: true },
);

// Token. Kept in memory as well, in case the browser refuses storage.

let enteredToken = "";

tokenDialog.addEventListener("submit", (event) => {
  event.preventDefault();
  enteredToken = tokenInput.value.trim();
  save(tokenKey, enteredToken, () => sessionStorage);
  tokenInput.value = "";
  tokenDialog.close();
  void run();
});
element("token-cancel").addEventListener("click", () => tokenDialog.close());

// Download. The file is made in the browser; nothing is sent to the server.

downloadButton.addEventListener("click", () => {
  const link = document.createElement("a");
  // A text type could make a browser add .txt to the name.
  link.href = URL.createObjectURL(new Blob([editor.text], { type: "application/octet-stream" }));
  link.download = languageSelect.selectedOptions[0]?.dataset.sourceFile ?? "";
  link.click();
  // Some browsers read the data after click() returns.
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
});

// Languages.

let shownLanguage = "";

function showLanguage(): void {
  shownLanguage = languageSelect.value;
  editor.show(shownLanguage, load(`pandarun:source:${shownLanguage}`) ?? samples[shownLanguage] ?? "");
  save("pandarun:language", shownLanguage);
}

languageSelect.addEventListener("change", () => {
  // Save the old language's code before the editor shows the new one.
  const next = languageSelect.value;
  languageSelect.value = shownLanguage;
  saveNow();
  languageSelect.value = next;
  showLanguage();
});

async function loadLanguages(): Promise<void> {
  show({ tone: "plain", title: "Connecting", details: [] });
  const retry = textElement("button", "Try again");
  retry.addEventListener("click", () => void loadLanguages());

  let languages: { id: string; name: string; version: string; source_file: string }[];
  try {
    const response = await fetch("/api/v1/languages");
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    ({ languages } = await response.json());
  } catch {
    show(unreachable, retry);
    return;
  }
  if (languages.length === 0) {
    show({ tone: "error", title: "No languages available", details: ["The person who runs the server can check it with “pandarun doctor”."] }, retry);
    return;
  }
  languageSelect.replaceChildren(
    ...languages.map(({ id, name, version, source_file }) => {
      const option = new Option(name, id);
      option.title = version;
      option.dataset.sourceFile = source_file;
      return option;
    }),
  );
  const last = load("pandarun:language");
  if (languages.some(({ id }) => id === last)) languageSelect.value = last ?? "";
  languageSelect.disabled = false;
  runButton.disabled = false;
  downloadButton.disabled = false;
  showLanguage();
  show({ tone: "plain", title: "", details: ["Press Run to see what your program prints, how long it takes, and how much memory it uses."] });
}

void loadLanguages();
