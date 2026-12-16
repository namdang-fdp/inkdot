const $ = (s) => document.querySelector(s);
let api; // window.go.main.Store, bound by Wails
let notes = [], current = null, saveTimer = null, creating = null;

// ---------- tabs ----------
document.querySelectorAll(".tabs button").forEach((b) =>
  b.addEventListener("click", () => showTab(b.dataset.tab)));

function showTab(name) {
  document.querySelectorAll(".tabs button").forEach((b) => b.setAttribute("aria-selected", b.dataset.tab === name));
  document.querySelectorAll(".view").forEach((v) => (v.hidden = v.id !== name));
  if (name === "todos") { renderTodos(); $("#todo-input").focus(); }
  if (name === "stats") renderStats();
  if (name === "notes") $("#editor").focus();
}

// ---------- notes ----------
const editor = $("#editor");

function titleOf(html) {
  const d = document.createElement("div");
  d.innerHTML = html;
  const t = d.innerText.trim().split("\n")[0];
  return t || (d.querySelector("img") ? "Image" : "Untitled");
}

const fmtDate = (s) => new Date(s).toLocaleString([], { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" });

function renderNoteList() {
  const ul = $("#note-list");
  ul.replaceChildren(...notes.map((n) => {
    const li = document.createElement("li");
    li.className = n.id === current?.id ? "active" : "";
    const t = document.createElement("div"); t.className = "title"; t.textContent = titleOf(n.body);
    const d = document.createElement("div"); d.className = "date"; d.textContent = fmtDate(n.updated);
    li.append(t, d);
    li.onclick = () => openNote(n.id);
    return li;
  }));
}

async function loadNotes() { notes = (await api.ListNotes()) || []; renderNoteList(); }

async function openNote(id) {
  await flushSave();
  current = notes.find((n) => n.id === id) || null;
  editor.innerHTML = current ? current.body : "";
  $("#save-state").textContent = current ? "Edited " + fmtDate(current.updated) : "";
  renderNoteList();
  editor.focus();
}

async function newNote() {
  await flushSave();
  const n = await api.NewNote();
  notes.unshift(n);
  await openNote(n.id);
}

async function flushSave() {
  if (!saveTimer) return;
  clearTimeout(saveTimer); saveTimer = null;
  await saveNow();
}

async function saveNow() {
  if (!current) return;
  try {
    const n = await api.SaveNote(current.id, editor.innerHTML);
    Object.assign(current, n);
    notes.sort((a, b) => new Date(b.updated) - new Date(a.updated));
    $("#save-state").textContent = "Saved";
    renderNoteList();
  } catch (e) { $("#save-state").textContent = "Save failed: " + e; }
}

editor.addEventListener("input", async () => {
  if (!current) { // typing with no note open creates one (once, even if keys arrive fast)
    creating ||= api.NewNote().then((n) => { current = n; notes.unshift(n); });
    await creating;
    creating = null;
  }
  $("#save-state").textContent = "Saving…";
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => { saveTimer = null; saveNow(); }, 400);
});

// Paste: images become files on disk, everything else is pasted as plain text.
editor.addEventListener("paste", async (e) => {
  e.preventDefault();
  const items = [...e.clipboardData.items];
  const img = items.find((i) => i.kind === "file" && i.type.startsWith("image/"));
  if (img) {
    const file = img.getAsFile();
    const b64 = await new Promise((res) => {
      const r = new FileReader();
      r.onload = () => res(r.result.split(",")[1]);
      r.readAsDataURL(file);
    });
    try {
      const url = await api.SaveImage(file.type, b64);
      document.execCommand("insertHTML", false, `<img src="${url}">`);
    } catch (err) { $("#save-state").textContent = "Image failed: " + err; }
    return;
  }
  document.execCommand("insertText", false, e.clipboardData.getData("text/plain"));
});

$("#new-note").onclick = newNote;
$("#delete-note").onclick = async () => {
  if (!current || !confirm("Delete this note?")) return;
  clearTimeout(saveTimer); saveTimer = null;
  await api.DeleteNote(current.id);
  notes = notes.filter((n) => n.id !== current.id);
  current = null;
  notes.length ? openNote(notes[0].id) : (editor.innerHTML = "", renderNoteList());
};

// ---------- todos ----------
async function renderTodos() {
  const todos = (await api.ListTodos()) || [];
  $("#todo-list").replaceChildren(...todos.map((t) => {
    const li = document.createElement("li");
    li.className = t.done ? "done" : "";
    const cb = document.createElement("input");
    cb.type = "checkbox"; cb.checked = t.done; cb.setAttribute("aria-label", t.text);
    cb.onchange = async () => { await api.ToggleTodo(t.id); renderTodos(); };
    const span = document.createElement("span"); span.textContent = t.text;
    const del = document.createElement("button");
    del.className = "ghost"; del.textContent = "✕"; del.setAttribute("aria-label", "Delete todo");
    del.onclick = async () => { await api.DeleteTodo(t.id); renderTodos(); };
    li.append(cb, span, del);
    return li;
  }));
}

$("#todo-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const input = $("#todo-input");
  const text = input.value;
  if (!text.trim()) return;
  input.value = ""; // clear first so fast typing goes into the next todo
  await api.AddTodo(text);
  renderTodos();
});

// ---------- stats ----------
const dayKey = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
const level = (n) => (n === 0 ? 0 : n === 1 ? 1 : n <= 3 ? 2 : n <= 6 ? 3 : 4);

async function renderStats() {
  const s = await api.Stats();
  const cards = [
    [s.notes, "notes"], [s.todosOpen, "todos open"], [s.todosDone, "todos done"],
    [s.doneRate + "%", "completion"], [s.currentStreak + "d", "current streak"],
    [s.longestStreak + "d", "longest streak"], [s.activeDays, "active days"],
  ];
  $("#cards").replaceChildren(...cards.map(([v, l]) => {
    const c = document.createElement("div"); c.className = "card";
    const b = document.createElement("b"); b.textContent = v;
    const sm = document.createElement("small"); sm.textContent = l;
    c.append(b, sm); return c;
  }));

  // 53 weeks, columns start on Sunday like GitHub
  const today = new Date(); today.setHours(0, 0, 0, 0);
  const start = new Date(today); start.setDate(start.getDate() - 52 * 7 - today.getDay());
  const cells = [];
  for (const d = new Date(start); d <= today; d.setDate(d.getDate() + 1)) {
    const k = dayKey(d), n = s.days[k] || 0;
    const i = document.createElement("i");
    i.className = "l" + level(n);
    i.title = `${n} activit${n === 1 ? "y" : "ies"} on ${k}`;
    cells.push(i);
  }
  $("#heatmap").replaceChildren(...cells);
}

// ---------- keyboard ----------
document.addEventListener("keydown", (e) => {
  if (!(e.ctrlKey || e.metaKey)) return;
  const k = e.key.toLowerCase();
  if (k === "n") { e.preventDefault(); showTab("notes"); newNote(); }
  if (k === "1") { e.preventDefault(); showTab("notes"); }
  if (k === "2") { e.preventDefault(); showTab("todos"); }
  if (k === "3") { e.preventDefault(); showTab("stats"); }
});
window.addEventListener("beforeunload", () => { flushSave(); });

// ---------- boot ----------
(async function boot() {
  while (!window.go?.main?.Store) await new Promise((r) => setTimeout(r, 20));
  api = window.go.main.Store;
  await loadNotes();
  if (notes.length) openNote(notes[0].id); else editor.focus();
})();
