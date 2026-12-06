/* Codex 26.1123.13983.0 destination design fixtures. No network, jobs or installs.
 * Renderers return HTML; the shell mounts it in ctx.host and delegates events to handle().
 * References: current 54/58/59 (Scheduled), 57/62 (market), 60 (Slack), 61 (Add menu), 79 (marketplace dialog).
 * CANDIDATE: created-task details/delete confirmation, recurrence menus, Skills,
 * and non-Slack details await reference screenshots. They never reuse the old
 * nulo Skills/MCP fixtures. Lower-market descriptions preserve visible truncation.
 */
(() => {
  "use strict";

  const PLUGINS = [
    { id: "slack", name: "Slack", category: "Communication", description: "Read and manage Slack", developer: "Slack", version: "0.1.7", capabilities: "Interactive, Write", prompt: "Summarize unread activity, draft replies, or prepare updates", about: "Use Slack to summarize channels, draft messages, and organize team conversations through the connected Slack integration." },
    { id: "remotion", name: "Remotion", category: "Creativity", description: "Make videos agentically" },
    { id: "hyperframes", name: "HyperFrames by HeyGen", category: "Creativity", description: "Write HTML, render video" },
    { id: "figma", name: "Figma", category: "Creativity", description: "Figma design-to-code workflows" },
    { id: "canva", name: "Canva", category: "Creativity", description: "Create, review, edit designs" },
    { id: "product-design", name: "Product Design", category: "Creativity", description: "Explore and prototype ideas" },
    { id: "higgsfield", name: "Higgsfield", category: "Creativity", description: "Every image and video model" },
    // Only these two names/icons are visible at the bottom of reference 57.
    { id: "mixpanel", name: "Mixpanel Headless", category: "Data & Analytics", description: "", candidate: true },
    { id: "posthog", name: "PostHog", category: "Data & Analytics", description: "", candidate: true },
    // Reference 62 starts mid-category; its category heading is unverified.
    { id: "circleci", name: "CircleCI", category: "Development", description: "Build, test, and deploy any application" },
    { id: "sentry", name: "Sentry", category: "Development", description: "Inspect recent Sentry issues and events" },
    { id: "ios", name: "Build iOS Apps", category: "Development", description: "Build, refine, and debug iOS apps with App Intents,…" },
    { id: "macos", name: "Build macOS Apps", category: "Development", description: "Build, debug, instrument, and implement macOS apps…" },
    { id: "latex", name: "LaTeX", category: "Education & Research", description: "Compile LaTeX with Tectonic or TeX Live", noFolder: true },
    { id: "life-science", name: "Life Science Research", category: "Education & Research", description: "General life-sciences research with routing, evidence…" },
    { id: "zotero", name: "Zotero", category: "Education & Research", description: "Find papers and add citations from Zotero" },
    { id: "ngs", name: "Life Sciences NGS Analysis", category: "Education & Research", description: "Guided NGS routing and local execution for sequencin…" },
    { id: "consensus", name: "Consensus", category: "Education & Research", description: "Explore scientific research" },
    { id: "stripe", name: "Stripe", category: "Finance", description: "Accept payments. Grow revenue." },
  ];
  const DAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
  const CATEGORIES = ["Communication", "Creativity", "Data & Analytics", "Development", "Education & Research", "Finance", "Productivity"];
  let dialogSequence = 0;

  function state(ctx) {
    if (!ctx.demo.destinations) {
      const fixture = new URLSearchParams(window.location.search).get("plugins");
      ctx.demo.destinations = {
        scheduled: { query: "", searching: false, filter: "All", filtering: false, selected: null },
        market: { query: "", tab: "Plugins", detail: null, listScroll: 0, menu: false, source: "Public", marketplaces: [], installed: {}, added: [], status: ["loading", "error"].includes(fixture) ? fixture : "ready" },
      };
    }
    return ctx.demo.destinations;
  }

  function svg(content, viewBox = "0 0 24 24") {
    return `<svg class="cd-icon" viewBox="${viewBox}" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${content}</svg>`;
  }

  function glyph(name) {
    const shapes = {
      plus: '<path d="M12 5v14M5 12h14"/>',
      search: '<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 4 4"/>',
      filter: '<path d="M4 6h16M7 11h10M10 16h4"/>',
      down: '<path d="m7 10 5 5 5-5"/>',
      right: '<path d="m9 6 6 6-6 6"/>',
      close: '<path d="m6 6 12 12M18 6 6 18"/>',
      calendar: '<rect x="4" y="5" width="16" height="16" rx="3"/><path d="M8 3v4m8-4v4m-7 8 2 2 4-5"/>',
      folder: '<path d="M3 7V5a1 1 0 0 1 1-1h5l3 3h8a1 1 0 0 1 1 1v11a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1Zm0 3h18"/>',
      refresh: '<path d="M20 4v5h-5M4 20v-5h5M5.3 8A7 7 0 0 1 17 5l3 4M4 15l3 4a7 7 0 0 0 11.7-3"/>',
      settings: '<path d="m9.5 3-.7 2-2 .9-2-.4-2.3 4 1.4 1.5v2L2.5 15l2.3 4 2-.4 2 .9.7 2h5l.7-2 2-.9 2 .4 2.3-4-1.4-1.5v-2L21.5 10l-2.3-4-2 .4-2-.9-.7-2Z"/><circle cx="12" cy="12" r="3"/>',
      arrow: '<path d="M5 12h14m-6-6 6 6-6 6"/>',
      external: '<path d="M14 4h6v6m0-6L10 14M10 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>',
      check: '<path d="m5 12 4 4L19 6"/>',
      create: '<circle cx="12" cy="12" r="9"/><path d="M12 5c-4 0-6 7-2 9s9-2 7-5-8-3-9 1 3 8 6 6 3-8-1-9"/>',
      pause: '<path d="M8 5v14M16 5v14"/>',
      play: '<path d="m7 4 13 8-13 8Z"/>',
      edit: '<path d="m15 4 5 5M4 20l5-1L21 7a2.8 2.8 0 0 0-4-4L5 15Z"/>',
      trash: '<path d="M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7"/>',
    };
    return svg(shapes[name] || shapes.folder);
  }

  function logo(id, extra = "") {
    let art;
    if (id === "slack") art = '<g fill="#36c5f0"><rect x="7" y="14" width="9" height="5" rx="2.5"/><rect x="11" y="7" width="5" height="6" rx="2.5"/></g><g fill="#2eb67d"><rect x="17" y="7" width="5" height="12" rx="2.5"/><rect x="23" y="14" width="6" height="5" rx="2.5"/></g><g fill="#ecb22e"><rect x="17" y="20" width="12" height="5" rx="2.5"/><rect x="17" y="26" width="5" height="6" rx="2.5"/></g><g fill="#e01e5a"><rect x="11" y="20" width="5" height="12" rx="2.5"/><rect x="4" y="20" width="6" height="5" rx="2.5"/></g>';
    else if (id === "figma") art = '<path fill="#f24e1e" d="M11 5h7v8h-7a4 4 0 0 1 0-8Z"/><path fill="#ff7262" d="M18 5h5a4 4 0 0 1 0 8h-5Z"/><path fill="#a259ff" d="M11 13h7v8h-7a4 4 0 0 1 0-8Z"/><circle cx="22" cy="17" r="4" fill="#1abcfe"/><path fill="#0acf83" d="M11 21h7v4a4 4 0 1 1-7-4Z"/>';
    else if (id === "remotion") art = '<path fill="#e4f1ff" d="M9 6c3-3 19 7 19 12S12 33 9 30C5 27 5 9 9 6Z"/><path fill="#c6dfff" d="M11 8c3-2 15 6 15 10S14 30 11 28C8 26 8 10 11 8Z"/><path fill="#3386f5" d="M13 11c2-1 11 4 11 7s-9 8-11 7c-3-2-3-12 0-14Z"/>';
    else if (id === "hyperframes") art = '<path fill="#74e6b4" d="m17 8-13 8a2.5 2.5 0 0 0 0 4l9 6Z"/><path fill="#57db7a" d="m22 8-4 20 14-8a2.5 2.5 0 0 0 0-4Z"/>';
    else if (id === "canva") art = '<text x="18" y="27" fill="white" font-family="Georgia,serif" font-style="italic" font-size="29" text-anchor="middle">C</text>';
    else if (id === "product-design") art = '<g stroke="white" stroke-width="1.5" fill="none"><rect x="6" y="7" width="5" height="5" rx="1"/><circle cx="25" cy="9.5" r="2.5"/><path d="M11 9.5h11M8.5 12v9M25 12v9M16 9.5l2 10-2 4-2-4Z"/><rect x="6" y="22" width="5" height="6" rx="1"/><rect x="22.5" y="22" width="5" height="6" rx="1"/></g>';
    else if (id === "higgsfield") art = '<rect x="4" y="4" width="28" height="28" rx="6" fill="#ffe08a"/><path d="M9 10h18M9 16h14M9 22h8M9 27h6" stroke="#fff0bb" stroke-width="3" stroke-linecap="round"/><path d="m18 18 13 5-6 3-3 6Z" fill="#5d9bfa"/>';
    else if (id === "mixpanel") art = '<path d="M4 5h7l7 19 7-19h7L22 31h-8Z" fill="#7856ff"/>';
    else if (id === "posthog") art = '<path d="m6 8 8 7v15H6Z" fill="#6486ff"/><path d="m12 9 10 9v12H12Z" fill="#f4b146"/><path d="m20 12 10 9v9H20Z" fill="#f36b23"/><circle cx="29" cy="25" r="1.5" fill="#222"/>';
    else if (id === "circleci") art = '<circle cx="18" cy="18" r="14" fill="#333638"/><path d="M3 16h13v4H3Z" fill="#fff"/><circle cx="18" cy="18" r="7" fill="#fff"/><circle cx="18" cy="18" r="3.5" fill="#333638"/>';
    else if (id === "sentry") art = '<g fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m16 6 13 22H17M12 13l9 15h-5M8 20l5 8H7l-3-5M16 6l-3 5"/></g>';
    else if (id === "ios" || id === "macos") art = '<rect x="4" y="4" width="28" height="28" rx="6" fill="#4e5052"/><path d="m10 14 4 4-4 4m9 0h5" stroke="white" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" fill="none"/>';
    else if (id === "latex") art = '<text x="18" y="23" text-anchor="middle" fill="#252525" font-family="Georgia,serif" font-size="13">L<tspan dy="-4" font-size="9">A</tspan><tspan dy="4">T</tspan><tspan dy="3" font-size="11">E</tspan><tspan dy="-3" font-size="13">X</tspan></text>';
    else if (id === "life-science") art = '<path d="M13 6h10m-8 0v9L5 28a2 2 0 0 0 2 3h22a2 2 0 0 0 2-3L21 15V6" stroke="#d6e8ff" stroke-width="3" fill="#ddecff" stroke-linejoin="round"/><path d="m12 21-5 7h22l-5-7Z" fill="#ed6461"/>';
    else if (id === "zotero") art = '<path d="M9 4h13l9 7v21H9Z" fill="#d8dadd"/><path d="M5 3h17v6h6v20H5Z" fill="#fafafa"/><path d="M10 4h9" stroke="#cf729e" stroke-width="2"/><text x="9" y="27" fill="#e35a55" font-family="Segoe UI,sans-serif" font-weight="700" font-size="22">Z</text>';
    else if (id === "ngs") art = '<g fill="none" stroke-width="1.6"><path d="M12 4c15 6-3 12 10 19 5 3 3 6 0 9M22 4c-15 6 3 12-10 19-5 3-3 6 0 9" stroke="#4689db"/><path d="M12 6h10M13 10h8M13 17h8M12 22h10M12 27h10" stroke="#54c2cf"/></g>';
    else if (id === "consensus") art = '<rect x="4" y="4" width="28" height="28" rx="8" fill="#6359d9"/><path d="m18 9 3 5 6 1-4 5 1 6-6-3-6 3 1-6-4-5 6-1Z" fill="#ffe65d"/>';
    else if (id === "stripe") art = '<path fill="#fff" d="m8 13 20-5v15L8 28Z"/>';
    else art = '<path d="M8 6h20v24H8Z" fill="#a8b6d2"/>';
    return `<span class="cm-logo cm-logo-${id} ${extra}" aria-hidden="true"><svg viewBox="0 0 36 36">${art}</svg></span>`;
  }

  function action(name, label, icon, extra = "") {
    return `<button class="cd-icon-button" type="button" data-dest-action="${name}" aria-label="${label}" title="${label}" ${extra}>${glyph(icon)}</button>`;
  }

  function refresh(ctx, selector) {
    const active = document.activeElement;
    const selection = active && typeof active.selectionStart === "number" ? [active.selectionStart, active.selectionEnd] : null;
    const scrollTop = ctx.host.scrollTop;
    ctx.rerender();
    ctx.host.scrollTop = scrollTop;
    if (!selector) return;
    const target = ctx.host.querySelector(selector);
    target?.focus({ preventScroll: true });
    if (selection && target && target.type !== "search" && typeof target.setSelectionRange === "function") target.setSelectionRange(...selection);
  }

  function note(ctx, message) {
    if (ctx.toast) ctx.toast(message, "info", "info");
  }

  function scheduleSummary(task) {
    let repeat = task.frequency || "Daily";
    if (repeat === "Weekly") repeat = (task.days || [0]).map(day => DAYS[day]).join(", ");
    if (repeat === "Custom") repeat = `Every ${task.interval || 1} ${task.unit || "days"}`;
    return `${repeat} · ${task.time || "09:00"}`;
  }

  function scheduledList(ctx) {
    const current = state(ctx).scheduled;
    const rows = ctx.tasks.map((task, index) => ({ task, index })).filter(({ task }) => {
      const matches = `${task.title} ${task.prompt}`.toLowerCase().includes(current.query.trim().toLowerCase());
      return matches && (current.filter === "All" || (current.filter === "Paused" ? task.paused : !task.paused));
    });
    return rows.map(({ task, index }) => `<button class="cs-task-row${current.selected === task ? " is-selected" : ""}" type="button" data-dest-action="schedule-select" data-index="${index}" aria-pressed="${current.selected === task}"><strong>${ctx.esc(task.title || "Scheduled task")}</strong><span>${ctx.esc(task.paused ? "Paused" : scheduleSummary(task))}</span></button>`).join("") || `<p class="cs-list-empty" role="status">${ctx.tasks.length ? "No matching tasks" : "No scheduled tasks"}</p>`;
  }

  function scheduledPane(ctx) {
    const current = state(ctx).scheduled;
    const task = current.selected;
    if (!task || !ctx.tasks.includes(task)) return `<div class="cs-empty">${glyph("calendar")}<h2>Schedule a task</h2><p>ChatGPT can take care of ongoing tasks so you don’t have to.</p><button class="cd-button cd-primary" type="button" data-dest-action="schedule-new">New task</button></div>`;
    const index = ctx.tasks.indexOf(task);
    // CANDIDATE: the original created-task reference has not been supplied yet.
    return `<article class="cs-task-detail" data-reference="candidate"><header><div><span class="cs-task-status">${task.paused ? "Paused" : "Scheduled"}</span><h2>${ctx.esc(task.title)}</h2></div><div class="cs-task-actions">${action("schedule-edit", "Edit task", "edit", `data-index="${index}"`)}${action("schedule-toggle", task.paused ? "Resume task" : "Pause task", task.paused ? "play" : "pause", `data-index="${index}"`)}${action("schedule-delete", "Delete task", "trash", `data-index="${index}"`)}</div></header><p class="cs-detail-schedule">${glyph("calendar")}${ctx.esc(scheduleSummary(task))} · Local time</p><div class="cs-detail-prompt">${ctx.esc(task.prompt)}</div><div class="cs-run-empty">No runs yet<p>This task is saved only in this design preview. No run is scheduled.</p></div></article>`;
  }

  function renderScheduled(ctx) {
    const current = state(ctx).scheduled;
    return `<section class="codex-scheduled" aria-label="Scheduled"><aside class="cs-tasklist" aria-label="Scheduled tasks"><header class="cs-list-heading"><h1>Scheduled</h1>${action("schedule-filter", "Filter tasks", "filter", `aria-expanded="${current.filtering}" aria-controls="cs-filters"`)}${action("schedule-search", "Search tasks", "search", `aria-expanded="${current.searching}" aria-controls="cs-search"`)}</header><button class="cs-new-task" type="button" data-dest-action="schedule-new">${glyph("plus")}New task</button>${current.searching ? `<label class="cs-search" id="cs-search">${glyph("search")}<input type="search" data-dest-input="schedule-search" placeholder="Search tasks" aria-label="Search scheduled tasks" value="${ctx.esc(current.query)}" autocomplete="off"></label>` : ""}${current.filtering ? `<div class="cs-filters" id="cs-filters" role="group" aria-label="Filter tasks">${["All", "Active", "Paused"].map(filter => `<button type="button" data-dest-action="schedule-set-filter" data-filter="${filter}" aria-pressed="${current.filter === filter}">${filter}</button>`).join("")}</div>` : ""}<div class="cs-task-rows" data-scheduled-list>${scheduledList(ctx)}</div></aside><main class="cs-main" data-scheduled-pane>${scheduledPane(ctx)}</main></section>`;
  }

  function options(ctx, values, selected) {
    return values.map(value => `<option${value === selected ? " selected" : ""}>${ctx.esc(value)}</option>`).join("");
  }

  function selectRow(ctx, name, label, values, selected) {
    return `<label class="cs-form-row"><span>${label}</span><span class="cs-select"><select name="${name}" aria-label="${label}">${options(ctx, values, selected)}</select>${glyph("down")}</span></label>`;
  }

  function mountDialog(ctx, kind, content, focusSelector, returnSelector) {
    const root = ctx.host.querySelector(kind === "scheduled" ? ".codex-scheduled" : ".codex-market");
    if (!root) return null;
    const previous = root.querySelector("dialog");
    previous?.close();
    previous?.remove();
    const opener = document.activeElement;
    const dialog = document.createElement("dialog");
    const titleId = `cd-dialog-title-${++dialogSequence}`;
    dialog.className = kind === "scheduled" ? "cs-dialog" : "cm-dialog";
    dialog.setAttribute("aria-labelledby", titleId);
    dialog.innerHTML = content.replace("__TITLE_ID__", titleId);
    dialog.addEventListener("click", event => {
      event.stopPropagation();
      if (event.target.closest("[data-dialog-close]")) dialog.close();
      if (event.target === dialog) {
        const bounds = dialog.getBoundingClientRect();
        if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) dialog.close();
      }
    });
    // Stop the shell's Esc and composer shortcuts; native dialog cancellation still runs.
    dialog.addEventListener("keydown", event => event.stopPropagation());
    dialog.addEventListener("close", () => {
      const focused = document.activeElement;
      const restore = focused === document.body || focused === opener || dialog.contains(focused);
      dialog.remove();
      // A submit may already have rerendered and focused the next view before this queued event.
      if (!restore) return;
      const target = opener?.isConnected && opener !== document.body ? opener : ctx.host.querySelector(returnSelector || '[data-dest-action="schedule-new"]');
      target?.focus({ preventScroll: true });
    }, { once: true });
    root.append(dialog);
    dialog.showModal();
    dialog.querySelector(focusSelector)?.focus({ preventScroll: true });
    return dialog;
  }

  function openSchedule(index, ctx) {
    const task = Number.isInteger(index) && index >= 0 ? ctx.tasks[index] : null;
    const model = task?.model || (typeof ctx.modelLabel === "function" ? ctx.modelLabel() : ctx.modelLabel) || "GPT-6.1 Sol · gyz";
    const frequency = ["Daily", "Weekly", "Custom"].includes(task?.frequency) ? task.frequency : "Daily";
    const dialog = mountDialog(ctx, "scheduled", `<form class="cs-task-form"><header class="cs-dialog-header"><h2 id="__TITLE_ID__">${task ? "Edit task" : "Schedule a task"}</h2>${action("dialog-close", "Close", "close", "data-dialog-close")}</header><textarea class="cs-instructions" name="prompt" placeholder="Instructions..." aria-label="Instructions" required>${ctx.esc(task?.prompt || "")}</textarea><div class="cs-repeat-block">${selectRow(ctx, "frequency", "Repeat", ["Daily", "Weekly", "Custom"], frequency)}<label class="cs-form-row"><span>Time</span><span class="cs-time"><span>Local time</span><input name="time" type="time" aria-label="Time (local)" value="${ctx.esc(task?.time || "09:00")}" required>${glyph("down")}</span></label><fieldset class="cs-days"${frequency === "Weekly" ? "" : " hidden"}><legend>Repeat on</legend>${DAYS.map((day, position) => `<label><input type="checkbox" name="days" value="${position}"${(task?.days || [0]).includes(position) ? " checked" : ""}><span>${day}</span></label>`).join("")}</fieldset><div class="cs-custom"${frequency === "Custom" ? "" : " hidden"}><label>Every <input name="interval" type="number" min="1" max="365" value="${ctx.esc(task?.interval || 1)}" aria-label="Repeat interval"></label><select name="unit" aria-label="Repeat unit">${options(ctx, ["days", "weeks"], task?.unit || "days")}</select></div></div><details class="cs-advanced"><summary>Advanced${glyph("down")}</summary><div class="cs-advanced-fields">${selectRow(ctx, "notifications", "Notifications", ["Important updates", "Every run", "Off"], task?.notifications || "Important updates")}<label class="cs-form-row"><span>Start each run in new chat</span><input class="cs-switch" type="checkbox" role="switch" name="newChat"${task?.newChat ? " checked" : ""}></label>${selectRow(ctx, "model", "Model", [model], model)}${selectRow(ctx, "effort", "Effort", ["Low", "Medium", "High"], task?.effort || "Medium")}</div></details><footer class="cs-dialog-footer"><button class="cd-button" type="button" data-dialog-close>Cancel</button><button class="cd-button cd-primary" type="submit" data-schedule-submit disabled>${task ? "Save" : "Create"}</button></footer></form>`, '[name="prompt"]', '[data-dest-action="schedule-edit"], [data-dest-action="schedule-new"]');
    if (!dialog) return null;
    const form = dialog.querySelector("form");
    const validate = () => {
      const weeklyValid = form.elements.frequency.value !== "Weekly" || Boolean(form.querySelector('[name="days"]:checked'));
      const interval = form.elements.interval;
      interval.required = form.elements.frequency.value === "Custom";
      interval.disabled = !interval.required;
      dialog.querySelector("[data-schedule-submit]").disabled = !form.elements.prompt.value.trim() || !weeklyValid || !form.checkValidity();
    };
    form.addEventListener("input", validate);
    form.addEventListener("change", () => {
      form.querySelector(".cs-days").hidden = form.elements.frequency.value !== "Weekly";
      form.querySelector(".cs-custom").hidden = form.elements.frequency.value !== "Custom";
      validate();
    });
    form.addEventListener("submit", event => {
      event.preventDefault();
      validate();
      if (dialog.querySelector("[data-schedule-submit]").disabled) return;
      const fields = new FormData(form);
      const prompt = String(fields.get("prompt")).trim();
      const title = prompt.split(/\r?\n/)[0];
      const next = {
        ...task, title: title.length > 64 ? `${title.slice(0, 61)}…` : title, prompt,
        frequency: fields.get("frequency"), time: fields.get("time"),
        days: fields.getAll("days").map(Number), interval: Number(fields.get("interval")) || 1,
        unit: fields.get("unit"), notifications: fields.get("notifications"),
        newChat: fields.has("newChat"), model: fields.get("model"), effort: fields.get("effort"), paused: Boolean(task?.paused),
      };
      if (task) ctx.tasks.splice(index, 1, next);
      else ctx.tasks.push(next);
      state(ctx).scheduled.selected = next;
      // Clear a filter that would otherwise hide the newly created task.
      if (!task) Object.assign(state(ctx).scheduled, { query: "", filter: "All" });
      dialog.close();
      refresh(ctx);
      note(ctx, task ? "Task updated in this preview." : "Task created in this preview. No run is scheduled.");
    });
    validate();
    return dialog;
  }

  function confirmScheduleDelete(ctx, task) {
    // CANDIDATE: local confirmation only; original-app parity is unverified.
    const dialog = mountDialog(ctx, "scheduled", `<form class="cs-task-form" data-reference="candidate"><header class="cs-dialog-header"><h2 id="__TITLE_ID__">Delete task?</h2>${action("dialog-close", "Close", "close", "data-dialog-close")}</header><p class="cs-delete-message">Delete “${ctx.esc(task.title || "Scheduled task") }” from this local design preview? No scheduled job is affected.</p><footer class="cs-dialog-footer"><button class="cd-button" type="button" data-dialog-close>Cancel</button><button class="cd-button cd-primary" type="submit">Delete task</button></footer></form>`, '.cs-dialog-footer [data-dialog-close]', '[data-dest-action="schedule-new"]');
    if (!dialog) return;
    dialog.querySelector("form").addEventListener("submit", event => {
      event.preventDefault();
      const index = ctx.tasks.indexOf(task);
      if (!dialog.open || index < 0) return;
      ctx.tasks.splice(index, 1);
      if (state(ctx).scheduled.selected === task) state(ctx).scheduled.selected = null;
      dialog.close();
      refresh(ctx, '[data-dest-action="schedule-new"]');
      note(ctx, "Task deleted from this preview.");
    });
  }

  function plugins(ctx) {
    return [...PLUGINS, ...state(ctx).market.added];
  }

  function pluginRows(ctx) {
    const current = state(ctx).market;
    if (current.status !== "ready") return `<div class="cm-empty" role="status"><h2>${current.status === "error" ? "Couldn't load plugins" : "Loading plugins…"}</h2><p>${current.status === "error" ? "This is a local error fixture. Try again to show the catalog." : "This is a local loading fixture."}</p><button class="cd-button" type="button" data-dest-action="market-ready">${current.status === "error" ? "Try again" : "Show plugins"}</button></div>`;
    const skillView = current.tab === "Skills";
    if (!skillView && current.source !== "Public") return '<div class="cm-empty" role="status"><h2>No plugins in this preview marketplace</h2><p>This marketplace is stored locally. No catalog was downloaded.</p></div>';
    const items = plugins(ctx).filter(plugin => Boolean(plugin.skill) === skillView);
    if (skillView && !items.length) return `<div class="cm-empty" role="status" data-reference="candidate"><h2>No skills added</h2><p>The Skills reference is pending. Add a local preview to explore this state.</p><button class="cd-button" type="button" data-dest-action="market-add-skill">Add skill preview</button></div>`;
    const query = current.query.trim().toLowerCase();
    const found = items.filter(plugin => `${plugin.name} ${plugin.description} ${plugin.category}`.toLowerCase().includes(query));
    if (!found.length) return `<div class="cm-empty" role="status"><h2>No ${skillView ? "skills" : "plugins"} found</h2><p>Try a different search.</p><button class="cd-button" type="button" data-dest-action="market-clear">Clear search</button></div>`;
    return [...CATEGORIES, "Local previews"].map(category => {
      const items = found.filter(plugin => plugin.category === category);
      if (!items.length) return category === "Productivity" && !query && !skillView ? '<section class="cm-category" data-reference="partial"><h2>Productivity</h2></section>' : "";
      return `<section class="cm-category"${category === "Development" ? ' data-category-reference="candidate"' : ""}><h2>${category}</h2><div class="cm-plugin-grid">${items.map(plugin => `<article class="cm-plugin-row"${plugin.candidate ? ' data-reference="candidate"' : ""}><button class="cm-plugin-open" type="button" data-dest-action="market-detail" data-plugin="${ctx.esc(plugin.id)}">${logo(plugin.id)}<span class="cm-plugin-copy"><span class="cm-plugin-title">${ctx.esc(plugin.name)}${plugin.noFolder ? "" : glyph("folder")}</span>${plugin.description ? `<span class="cm-plugin-description">${ctx.esc(plugin.description)}</span>` : ""}</span></button>${action("market-install", current.installed[plugin.id] ? `Manage ${ctx.esc(plugin.name)} preview` : `Install ${ctx.esc(plugin.name)} preview`, current.installed[plugin.id] ? "check" : "plus", `data-plugin="${ctx.esc(plugin.id)}"`)}</article>`).join("")}</div></section>`;
    }).join("");
  }

  function pluginDetail(ctx, plugin) {
    const current = state(ctx).market;
    const isSlack = plugin.id === "slack";
    const installed = Boolean(current.installed[plugin.id]);
    return `<nav class="cm-breadcrumb" aria-label="Breadcrumb"><button type="button" data-dest-action="market-back">Plugins</button>${glyph("right")}<span>${ctx.esc(plugin.name)}</span></nav><article class="cm-detail"${isSlack ? "" : ' data-reference="candidate"'}><header class="cm-detail-header">${logo(plugin.id)}<div class="cm-detail-identity"><h1>${ctx.esc(plugin.name)}${glyph("folder")}</h1><p>By ${ctx.esc(plugin.developer || plugin.name)} · ${ctx.esc(plugin.description || "Local plugin preview")}</p></div><button class="cd-button cd-primary" type="button" data-dest-action="market-install" data-plugin="${ctx.esc(plugin.id)}">${glyph(installed ? "check" : "plus")}${installed ? "Installed · preview" : "Install plugin"}</button></header><div class="cm-banner"><button type="button" data-dest-action="market-example" data-plugin="${ctx.esc(plugin.id)}">${logo(plugin.id)}<span><strong>${ctx.esc(plugin.name)}</strong> ${ctx.esc(plugin.prompt || plugin.description || "Explore this plugin")}</span><span class="cm-banner-arrow">${glyph("arrow")}</span></button></div><p class="cm-detail-description">${ctx.esc(plugin.about || `${plugin.description || plugin.name}. This detail page is a candidate fixture pending its original reference.`)}</p>${installed ? '<p class="cm-preview-notice" role="status">Installed in this preview only. No account or service is connected.</p>' : ""}<section class="cm-detail-section"><h2>MCP servers <span>1</span></h2><div class="cm-mcp-row">${logo(plugin.id)}<span>${ctx.esc(plugin.name)}</span>${action("market-server", "MCP server settings", "settings", `data-plugin="${ctx.esc(plugin.id)}"`)}</div></section><section class="cm-detail-section cm-information"><h2>Information</h2><dl><dt>Capabilities</dt><dd>${ctx.esc(plugin.capabilities || "Preview only")}</dd><dt>Developer</dt><dd>${ctx.esc(plugin.developer || plugin.name)}</dd><dt>Category</dt><dd>${ctx.esc(plugin.category)}</dd><dt>Version</dt><dd>${ctx.esc(plugin.version || "Not verified")}</dd>${["Website", "Privacy Policy", "Terms of Service"].map(label => `<dt>${label}</dt><dd>${action("market-information", `${label} preview`, "external", `data-label="${label}"`)}</dd>`).join("")}</dl></section></article>`;
  }

  function renderPlugins(ctx) {
    const current = state(ctx).market;
    const detail = plugins(ctx).find(plugin => plugin.id === current.detail);
    if (detail) return `<section class="codex-market codex-market-detail" aria-label="Plugin details">${pluginDetail(ctx, detail)}</section>`;
    return `<section class="codex-market" aria-label="Plugins"><div class="cm-sticky"><header class="cm-market-header"><div><h1>Plugins</h1><p>Connect plugins to let Codex work across your tools</p></div><div class="cm-market-tools"><label class="cm-search">${glyph("search")}<input type="search" data-dest-input="market-search" aria-label="Search plugins" placeholder="Search plugins" value="${ctx.esc(current.query)}" autocomplete="off"></label>${action("market-refresh", "Refresh plugins", "refresh")}${action("market-settings", "Plugin settings", "settings")}<div class="cm-add-anchor"><button class="cd-button cd-primary" type="button" data-dest-action="market-add-menu" aria-haspopup="menu" aria-expanded="${current.menu}" aria-controls="cm-add-menu">Add${glyph("down")}</button>${current.menu ? `<div class="cm-add-menu" id="cm-add-menu" role="menu" aria-label="Add plugin"><button type="button" role="menuitem" disabled aria-disabled="true">${glyph("create")}Create plugin</button><button type="button" role="menuitem" data-dest-action="market-add">${glyph("plus")}Add a marketplace</button></div>` : ""}</div></div></header><div class="cm-tabs" role="tablist" aria-label="Plugin library">${["Plugins", "Skills"].map(tab => `<button id="cm-tab-${tab.toLowerCase()}" role="tab" type="button" data-dest-action="market-tab" data-tab="${tab}" aria-selected="${current.tab === tab}" aria-controls="cm-market-results" tabindex="${current.tab === tab ? 0 : -1}">${tab}</button>`).join("")}</div></div><div class="cm-sources"><button class="cm-public" type="button" data-dest-action="market-public" aria-pressed="${current.source === "Public"}">Public</button>${current.marketplaces.map((marketplace, index) => `<button class="cm-public" type="button" data-dest-action="market-source" data-source="${index}" aria-pressed="${current.source === marketplace.url}" title="${ctx.esc(marketplace.url)}">${ctx.esc(marketplace.name)}</button>`).join("")}</div><div class="cm-results" id="cm-market-results" data-market-results role="tabpanel" aria-labelledby="cm-tab-${current.tab.toLowerCase()}">${pluginRows(ctx)}</div></section>`;
  }

  function marketDialog(ctx, title, body, submit, onSubmit) {
    const dialog = mountDialog(ctx, "market", `<form><header class="cm-dialog-header"><h2 id="__TITLE_ID__">${ctx.esc(title)}</h2>${action("dialog-close", "Close", "close", "data-dialog-close")}</header>${body}<footer class="cm-dialog-footer"><button class="cd-button" type="button" data-dialog-close>Cancel</button>${submit ? `<button class="cd-button cd-primary" type="submit">${ctx.esc(submit)}</button>` : '<button class="cd-button cd-primary" type="button" data-dialog-close>Done</button>'}</footer></form>`, "input", '[data-dest-action="market-add-menu"], [data-dest-action="market-install"], [data-dest-action="market-back"]');
    if (dialog) dialog.querySelector("form").addEventListener("submit", event => { event.preventDefault(); if (onSubmit) onSubmit(dialog); });
    return dialog;
  }

  function installPlugin(ctx, id) {
    const plugin = plugins(ctx).find(item => item.id === id);
    if (!plugin) return;
    const current = state(ctx).market;
    const installed = Boolean(current.installed[id]);
    marketDialog(ctx, installed ? `${plugin.name} preview` : `Install ${plugin.name}?`, `<div class="cm-install-summary">${logo(id)}<div><strong>${ctx.esc(plugin.name)}</strong><p>${ctx.esc(plugin.description)}</p></div></div><p>This confirmation changes the local design preview only. No plugin is installed and no account or MCP server is connected.</p>`, installed ? "Remove preview" : "Install preview", dialog => {
      if (installed) delete current.installed[id];
      else current.installed[id] = true;
      dialog.close();
      refresh(ctx, `[data-dest-action="market-install"][data-plugin="${id}"]`);
      note(ctx, installed ? "Plugin preview removed." : "Plugin preview added. No service is connected.");
    });
  }

  function addMarketplace(ctx) {
    const current = state(ctx).market;
    current.menu = false;
    refresh(ctx);
    const dialog = marketDialog(ctx, "Add plugin marketplace", '<p class="cm-marketplace-description">Add from a GitHub repo, Git URL, or local folder. <a href="#marketplace-help" data-marketplace-help>Learn more</a></p><label class="cm-dialog-label">Source<input name="source" type="text" required placeholder="openai/plugins or git@github.com:org/repo.git" autocomplete="off" spellcheck="false"></label><label class="cm-dialog-label">Git ref<input name="gitRef" type="text" placeholder="main" autocomplete="off" spellcheck="false"></label><label class="cm-dialog-label">Sparse paths<textarea name="sparsePaths" placeholder="plugins/codex" spellcheck="false"></textarea></label>', "Add marketplace", modal => {
      const form = modal.querySelector("form");
      const source = form.elements.source.value.trim();
      if (!source) return;
      // Source/ref/path processing is an in-memory fixture; no URL or folder is opened.
      let name = source.replace(/\.git$/, "").split(/[\\/:]/).filter(Boolean).pop() || source;
      if (/^https?:\/\//i.test(source)) {
        try { name = new URL(source).hostname; } catch (_) { /* Keep the literal local label. */ }
      }
      const marketplace = { name, url: source, gitRef: form.elements.gitRef.value.trim(), sparsePaths: form.elements.sparsePaths.value.trim() };
      const existing = current.marketplaces.find(item => item.url === source);
      if (existing) Object.assign(existing, marketplace);
      else current.marketplaces.push(marketplace);
      current.source = source;
      modal.close();
      refresh(ctx, '[data-dest-action="market-add-menu"]');
      note(ctx, "Marketplace saved in this preview. No catalog was downloaded.");
    });
    if (!dialog) return;
    dialog.classList.add("cm-marketplace-dialog");
    const input = dialog.querySelector('[name="source"]');
    const submit = dialog.querySelector('[type="submit"]');
    const validate = () => { submit.disabled = !input.value.trim(); };
    input.addEventListener("input", validate);
    dialog.querySelector("[data-marketplace-help]").addEventListener("click", event => {
      event.preventDefault();
      note(ctx, "Use a GitHub repository, Git URL, or local folder in this preview. Nothing will be fetched or opened.");
    });
    validate();
  }

  function addSkillPreview(ctx) {
    const current = state(ctx).market;
    current.menu = false;
    refresh(ctx);
    // CANDIDATE: a local text fixture until the Skills reference arrives.
    const dialog = marketDialog(ctx, "Add skill preview", `<p>Create an in-memory fixture. No files, repositories, or external services will be opened.</p><label class="cm-dialog-label">Name<input name="name" required maxlength="80" placeholder="Skill name" autocomplete="off"></label><label class="cm-dialog-label">Description<input name="description" maxlength="180" placeholder="What does it help with?" autocomplete="off"></label>`, "Add preview", modal => {
      const form = modal.querySelector("form");
      const name = form.elements.name.value.trim();
      if (!name) return;
      current.added.push({ id: `local-${current.added.length + 1}`, name, description: form.elements.description.value.trim(), category: "Local previews", candidate: true, skill: true });
      modal.close();
      refresh(ctx);
      note(ctx, "Skill preview added locally.");
    });
    if (!dialog) return;
    const input = dialog.querySelector('[name="name"]');
    const submit = dialog.querySelector('[type="submit"]');
    submit.disabled = true;
    input.addEventListener("input", () => { submit.disabled = !input.value.trim(); });
  }

  function handle(event, ctx) {
    const target = event.target;
    if (!target || typeof target.closest !== "function") return false;
    const root = target.closest(".codex-scheduled, .codex-market");
    if (!root || !ctx.host.contains(root) || target.closest("dialog")) return false;
    const current = state(ctx);
    if (event.type === "input" && target.dataset.destInput) {
      if (target.dataset.destInput === "schedule-search") {
        current.scheduled.query = target.value;
        root.querySelector("[data-scheduled-list]").innerHTML = scheduledList(ctx);
      } else if (target.dataset.destInput === "market-search") {
        current.market.query = target.value;
        root.querySelector("[data-market-results]").innerHTML = pluginRows(ctx);
      } else return false;
      return true;
    }
    if (event.type === "keydown") {
      const menu = root.querySelector(".cm-add-menu");
      if (event.key === "Escape" && current.market.menu) {
        event.preventDefault();
        event.stopPropagation();
        current.market.menu = false;
        refresh(ctx, '[data-dest-action="market-add-menu"]');
        return true;
      }
      if (menu && ["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) {
        const buttons = [...menu.querySelectorAll("button:not(:disabled)")];
        const index = buttons.indexOf(target);
        const next = event.key === "Home" ? 0 : event.key === "End" ? buttons.length - 1 : (index + (event.key === "ArrowUp" ? buttons.length - 1 : 1)) % buttons.length;
        event.preventDefault();
        buttons[next].focus();
        return true;
      }
      if (target.getAttribute("role") === "tab" && ["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) {
        event.preventDefault();
        current.market.tab = event.key === "Home" ? "Plugins" : event.key === "End" ? "Skills" : current.market.tab === "Plugins" ? "Skills" : "Plugins";
        refresh(ctx, `[data-tab="${current.market.tab}"]`);
        return true;
      }
      return false;
    }
    if (event.type !== "click") return false;
    const button = target.closest("[data-dest-action]");
    if (!button) {
      if (current.market.menu) { current.market.menu = false; refresh(ctx); return true; }
      return false;
    }
    const name = button.dataset.destAction;
    const index = Number(button.dataset.index);
    const task = ctx.tasks[index];
    const plugin = plugins(ctx).find(item => item.id === button.dataset.plugin);
    switch (name) {
      case "schedule-new": openSchedule(undefined, ctx); break;
      case "schedule-edit": if (task) openSchedule(index, ctx); break;
      case "schedule-select": current.scheduled.selected = task || null; refresh(ctx, `[data-dest-action="schedule-select"][data-index="${index}"]`); break;
      case "schedule-toggle":
        if (task) { task.paused = !task.paused; refresh(ctx, '[data-dest-action="schedule-toggle"]'); }
        break;
      case "schedule-delete": if (task) confirmScheduleDelete(ctx, task); break;
      case "schedule-filter": current.scheduled.filtering = !current.scheduled.filtering; refresh(ctx, '[data-dest-action="schedule-filter"]'); break;
      case "schedule-set-filter": current.scheduled.filter = button.dataset.filter; refresh(ctx, `[data-filter="${button.dataset.filter}"]`); break;
      case "schedule-search":
        current.scheduled.searching = !current.scheduled.searching;
        if (!current.scheduled.searching) current.scheduled.query = "";
        refresh(ctx, current.scheduled.searching ? '[data-dest-input="schedule-search"]' : '[data-dest-action="schedule-search"]');
        break;
      case "market-detail":
        if (plugin) { current.market.listScroll = ctx.host.scrollTop; current.market.detail = plugin.id; current.market.menu = false; refresh(ctx, '[data-dest-action="market-back"]'); ctx.host.scrollTop = 0; }
        break;
      case "market-back": {
        const id = current.market.detail;
        current.market.detail = null;
        refresh(ctx, `[data-dest-action="market-detail"][data-plugin="${id}"]`);
        ctx.host.scrollTop = current.market.listScroll;
        break;
      }
      case "market-install": if (plugin) installPlugin(ctx, plugin.id); break;
      case "market-tab": current.market.tab = button.dataset.tab; current.market.menu = false; refresh(ctx, `[data-tab="${button.dataset.tab}"]`); break;
      case "market-add-menu": current.market.menu = !current.market.menu; refresh(ctx, current.market.menu ? '.cm-add-menu button:not(:disabled)' : '[data-dest-action="market-add-menu"]'); break;
      case "market-add": addMarketplace(ctx); break;
      case "market-add-skill": addSkillPreview(ctx); break;
      case "market-clear": current.market.query = ""; refresh(ctx, '[data-dest-input="market-search"]'); break;
      case "market-refresh":
      case "market-ready": current.market.status = "ready"; refresh(ctx, '[data-dest-action="market-refresh"]'); note(ctx, "Local plugin catalog refreshed."); break;
      case "market-public": current.market.source = "Public"; refresh(ctx, '[data-dest-action="market-public"]'); break;
      case "market-source": {
        const marketplace = current.market.marketplaces[Number(button.dataset.source)];
        if (marketplace) { current.market.source = marketplace.url; refresh(ctx, `[data-source="${button.dataset.source}"]`); }
        break;
      }
      case "market-settings":
        marketDialog(ctx, "Plugin settings", '<p>Plugins in this design preview are local fixtures. Installation previews never connect to a service.</p><p>Preview state lasts for this page session and resets when the prototype is reloaded.</p>', "", null);
        break;
      case "market-server":
        if (plugin) marketDialog(ctx, `${plugin.name} MCP server`, '<p>No server is connected. This is a local settings preview.</p>', "", null);
        break;
      case "market-example":
        if (plugin) marketDialog(ctx, `${plugin.name} example`, `<p>${ctx.esc(plugin.prompt || plugin.description || plugin.name)}</p><p>This example stays in the design preview and does not start a chat or connect an account.</p>`, "", null);
        break;
      case "market-information": note(ctx, `${button.dataset.label} link preview. No external page was opened.`); break;
      default: return false;
    }
    return true;
  }

  window.CodexDestinations = { renderScheduled, openSchedule, renderPlugins, handle };
})();
