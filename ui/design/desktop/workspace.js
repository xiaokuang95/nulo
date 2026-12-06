/* Codex desktop UI design. Browser and terminal content are local design fixtures. */
window.createDesktopWorkspace = function (api) {
  "use strict";
  const { main, composerDock, composer, input, icon, esc } = api;
  const views = new Map();
  let enabled = true;
  let panel;
  let floating;
  let options;
  let context;
  let nextTab = 0;

  function current() {
    const key = api.key();
    if (!views.has(key)) views.set(key, { full: false, chat: false, collapsed: false, active: null, tabs: [] });
    const view = views.get(key);
    if (!view.tabs.length) addTab(view, "browser");
    return view;
  }
  function addTab(view, kind) {
    const tab = { id: ++nextTab, kind, address: "", history: [], index: -1, lines: [], counter: 0 };
    view.tabs.push(tab);
    view.active = tab.id;
    return tab;
  }
  function active(view = current()) { return view.tabs.find((tab) => tab.id === view.active) || view.tabs[0]; }
  function openTerminal(view) {
    const tab = active(view);
    if (tab.kind === "browser" && !tab.history.length && !tab.address) tab.kind = "terminal";
    else addTab(view, "terminal");
  }
  const action = (id, label, glyph, extra = "") => `<button type="button" class="workspace-icon" data-workspace-action="${id}" aria-label="${label}" title="${label}" ${extra}>${icon(glyph)}</button>`;
  const logo = `<svg class="build-mark" viewBox="0 0 52 52" aria-hidden="true"><path d="M15 10c3-7 13-8 18-3 7-1 13 5 12 12 6 5 4 15-2 18-1 8-11 12-17 8-7 3-15-2-15-9-7-4-8-14-2-19 0-4 2-6 6-7Z"/><path d="m16 20 5 6-5 6m13 0h8"/></svg>`;

  function dismissMenu(menu, restoreFocus = false) {
    if (!menu || menu.hidden) return false;
    menu.hidden = true;
    const trigger = main.querySelector(`[aria-controls="${menu.id}"]`);
    trigger?.setAttribute("aria-expanded", "false");
    if (restoreFocus) trigger?.focus({ preventScroll: true });
    return true;
  }

  function toggleMenu(menu, trigger) {
    const open = menu.hidden;
    dismissMenu(options);
    dismissMenu(panel.querySelector("#browserActionsMenu"));
    if (!open) return;
    menu.hidden = false;
    trigger.setAttribute("aria-expanded", "true");
    menu.querySelector('[role="menuitem"]')?.focus({ preventScroll: true });
  }

  function handleMenuKeydown(event) {
    const menu = event.target.closest("#workspaceChatOptions, #browserActionsMenu");
    if (!menu || menu.hidden) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      dismissMenu(menu, true);
      return;
    }
    if (event.key === "Tab") { dismissMenu(menu, true); return; }
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    event.stopPropagation();
    const rows = [...menu.querySelectorAll('[role="menuitem"]')];
    const index = rows.indexOf(document.activeElement);
    const next = event.key === "Home" ? 0 : event.key === "End" ? rows.length - 1 : (index + (event.key === "ArrowDown" ? 1 : -1) + rows.length) % rows.length;
    rows[next]?.focus({ preventScroll: true });
  }

  function mount() {
    panel = document.createElement("section");
    panel.id = "browserWorkspace";
    panel.className = "browser-workspace";
    panel.setAttribute("aria-label", "Browser workspace");
    main.append(panel);
    floating = document.createElement("section");
    floating.id = "floatingChat";
    floating.className = "floating-chat";
    floating.innerHTML = `<button type="button" class="floating-chat-heading" data-workspace-action="collapse-chat" aria-expanded="true">${icon("minus")}<span>Chat</span></button><div class="floating-composer-mount"></div>`;
    main.append(floating);
    options = document.createElement("div");
    options.id = "workspaceChatOptions";
    options.className = "workspace-chat-options";
    options.setAttribute("role", "menu");
    options.setAttribute("aria-label", "Chat options");
    options.hidden = true;
    options.innerHTML = `<button type="button" role="menuitem" tabindex="-1" data-workspace-action="environment">${icon("computer")}<span>This computer</span>${icon("chevron-down")}</button><button type="button" role="menuitem" tabindex="-1" data-workspace-action="project">${icon("folder")}<span>Choose project</span></button><button type="button" role="menuitem" tabindex="-1" data-workspace-action="model">${icon("cpu")}<span id="floatingModelLabel"></span>${icon("chevron-right")}</button><button type="button" role="menuitem" tabindex="-1" data-workspace-action="permission">${icon("hand")}<span id="floatingPermissionLabel">Ask for approval</span>${icon("chevron-right")}</button>`;
    floating.append(options);
    const optionButton = document.createElement("button");
    optionButton.type = "button";
    optionButton.className = "icon-btn floating-options-button";
    optionButton.dataset.workspaceAction = "chat-options";
    optionButton.setAttribute("aria-label", "Chat options");
    optionButton.setAttribute("aria-haspopup", "menu");
    optionButton.setAttribute("aria-expanded", "false");
    optionButton.setAttribute("aria-controls", options.id);
    optionButton.innerHTML = icon("settings");
    composer.querySelector(".toolbar-right").insertBefore(optionButton, document.getElementById("sendBtn"));
    context = document.createElement("div");
    context.className = "workspace-context";
    context.innerHTML = `<button type="button" data-workspace-action="environment">${icon("computer")}<span>This computer</span>${icon("chevron-down")}</button><button type="button" data-workspace-action="project" aria-label="Choose project" title="Choose project">${icon("folder")}<span>Choose project</span></button>`;
    composerDock.querySelector(".composer-wrap").prepend(context);
    main.addEventListener("click", handleClick);
    main.addEventListener("keydown", handleMenuKeydown);
    panel.addEventListener("submit", (event) => {
      if (!event.target.matches(".browser-address-form")) return;
      event.preventDefault();
      go(event.target.querySelector("input").value);
    });
    panel.addEventListener("input", (event) => {
      if (event.target.matches("[data-browser-address]")) active().address = event.target.value;
    });
    panel.addEventListener("keydown", (event) => {
      if (!event.target.matches(".workspace-terminal-input") || event.key !== "Enter") return;
      event.preventDefault();
      const tab = active();
      const command = event.target.value.trim();
      if (!command) return;
      tab.lines.push(`PS C:\\Projects\\codex> ${command}`);
      if (command === "clear" || command === "cls") tab.lines = [];
      else if (command === "pwd") tab.lines.push("C:\\Projects\\codex");
      else if (command.startsWith("echo ")) tab.lines.push(command.slice(5));
      else tab.lines.push("Design preview · no shell process is running.");
      render();
      panel.querySelector(".workspace-terminal-input")?.focus();
    });
    document.addEventListener("click", (event) => {
      if (!event.target.closest("#workspaceChatOptions, .floating-options-button")) dismissMenu(options);
      if (!event.target.closest('#browserActionsMenu, [data-workspace-action="open-menu"]')) dismissMenu(panel.querySelector("#browserActionsMenu"));
    });
  }

  function go(value, replace = false) {
    const tab = active();
    const address = value.trim();
    if (!address) return;
    tab.address = address;
    tab.error = /^(file|javascript|data):/i.test(address) ? "Enter an HTTP or HTTPS address." : /unreachable|invalid\.test/i.test(address) ? "This page couldn't be reached" : "";
    if (!tab.error && (!replace || tab.history[tab.index] !== address)) {
      tab.history.splice(tab.index + 1);
      tab.history.push(address);
      tab.index = tab.history.length - 1;
    }
    render();
  }

  function browserBody(tab) {
    if (tab.kind === "terminal") {
      return `<div class="workspace-terminal"><div class="terminal-preview-label">PowerShell</div><pre>${esc(["PowerShell", "Copyright (c) Microsoft Corporation.", "", ...tab.lines].join("\n"))}</pre><label><span>PS C:\\Projects\\codex&gt;</span><input class="workspace-terminal-input" aria-label="Terminal command" autocomplete="off" spellcheck="false"></label></div>`;
    }
    const toolbar = tab.history.length || tab.error ? `<div class="browser-navigation">${action("back", "Browser back", "chevron-left", tab.index <= 0 ? "disabled" : "")}${action("forward", "Browser forward", "chevron-right", tab.index >= tab.history.length - 1 ? "disabled" : "")}${action("reload", "Reload page", "refresh")}<form class="browser-address-form"><label>${icon("globe")}<input data-browser-address aria-label="Browser address" value="${esc(tab.address)}" autocomplete="off" spellcheck="false"></label></form></div>` : "";
    if (tab.error) return `${toolbar}<div class="browser-error">${icon("globe")}<h2>${esc(tab.error)}</h2><p>${esc(tab.address)}</p><button class="btn primary" data-workspace-action="retry">Try again</button></div>`;
    if (tab.history.length) return `${toolbar}<div class="browser-design-page"><div class="preview-page-top">${icon("globe")}<span>${esc(tab.history[tab.index])}</span></div><div class="preview-page-body"><span class="preview-eyebrow">LOCAL DESIGN PREVIEW</span><h1>Your browser workspace</h1><p>This page demonstrates the layout and navigation states in the design prototype.</p><button class="btn primary" data-workspace-action="page-counter">Clicked ${tab.counter} times</button></div></div>`;
    // Local design actions; original browser menu fidelity is unverified.
    return `<div class="browser-start"><form class="browser-address-form browser-start-search"><label>${icon("search")}<input data-browser-address aria-label="Browser address" placeholder="Search files or enter a URL" value="${esc(tab.address)}" autocomplete="off" spellcheck="false"></label></form><div class="browser-open-heading"><span>Open</span>${action("open-menu", "Browser actions", "more", 'aria-haspopup="menu" aria-expanded="false" aria-controls="browserActionsMenu"')}<div id="browserActionsMenu" class="workspace-browser-options" role="menu" aria-label="Browser actions" hidden><button type="button" role="menuitem" tabindex="-1" data-workspace-action="terminal">${icon("terminal-square")}<span>Open Terminal</span></button><button type="button" role="menuitem" tabindex="-1" data-workspace-action="new-tab">${icon("plus")}<span>New tab</span></button><button type="button" role="menuitem" tabindex="-1" data-workspace-action="hide">${icon("panel-right")}<span>Hide browser</span></button></div></div><button type="button" class="browser-terminal-card" data-workspace-action="terminal" aria-label="Open Terminal">${icon("terminal-square")}<span>Terminal</span></button></div>`;
  }

  function render() {
    if (!panel) return;
    const focused = document.activeElement;
    const addressFocused = focused?.matches("[data-browser-address]") && panel.contains(focused);
    const selection = addressFocused ? [focused.selectionStart, focused.selectionEnd] : null;
    const chat = api.isChat();
    const view = current();
    const show = chat && enabled;
    main.classList.toggle("has-browser-workspace", show);
    main.classList.toggle("browser-full-view", show && view.full);
    main.classList.toggle("browser-chat-selected", show && view.full && view.chat);
    main.classList.toggle("welcome-workspace", chat && api.welcome());
    panel.hidden = !show;
    floating.hidden = !show || !view.full || view.chat;
    floating.classList.toggle("is-collapsed", view.collapsed);
    floating.querySelector(".floating-chat-heading").setAttribute("aria-expanded", String(!view.collapsed));
    floating.querySelector(".floating-chat-heading .icon use").setAttribute("href", `#i-${view.collapsed ? "plus" : "minus"}`);
    const composerMount = floating.hidden ? composerDock.querySelector(".composer-wrap") : floating.querySelector(".floating-composer-mount");
    if (composer.parentElement !== composerMount) composerMount.append(composer);
    options.querySelector("#floatingModelLabel").textContent = api.modelLabel();
    options.querySelector("#floatingPermissionLabel").textContent = api.permissionLabel();
    const toggle = document.getElementById("toggleBrowserBtn");
    toggle?.classList.toggle("is-on", show);
    toggle?.setAttribute("aria-pressed", String(show));
    if (!show) return;
    const tab = active(view);
    panel.innerHTML = `<header class="browser-workspace-header">${view.full ? `<button type="button" class="browser-chat-crumb" data-workspace-action="chat">${icon("message")}<span>Chat</span>${icon("chevron-right")}</button>` : ""}<div class="browser-tabs" role="tablist" aria-label="Workspace tabs">${view.tabs.map((item) => `<div class="browser-tab${item.id === tab.id ? " is-active" : ""}"><button type="button" role="tab" aria-selected="${item.id === tab.id}" data-workspace-tab="${item.id}">${icon(item.kind === "terminal" ? "terminal-square" : item.history.length ? "globe" : "plus")}<span>${item.kind === "terminal" ? "C:\\Program Files\\PowerShell\\7\\pwsh.exe" : item.history.length ? esc(item.history[item.index]) : "New tab"}</span></button><button type="button" class="browser-tab-close" data-workspace-close="${item.id}" aria-label="Close ${item.kind === "terminal" ? "Terminal" : "browser"} tab">${icon("x")}</button></div>`).join("")}</div>${view.tabs.length > 1 || tab.kind === "terminal" ? action("new-tab", "New browser tab", "plus") : ""}<div class="browser-header-actions">${view.full ? `<button type="button" class="exit-full-view" data-workspace-action="exit">${icon("compress")}<span>Exit full view</span></button>` : `${action("expand", "Expand browser", "expand")}${action("hide", "Hide browser", "panel-right")}`}</div></header><div class="browser-workspace-body">${browserBody(tab)}</div>`;
    if (addressFocused) {
      const address = panel.querySelector("[data-browser-address]");
      address?.focus({ preventScroll: true });
      if (address && selection) address.setSelectionRange(...selection);
    }
  }

  function handleClick(event) {
    const target = event.target.closest("[data-workspace-action], [data-workspace-tab], [data-workspace-close]");
    if (!target) return;
    const view = current();
    if (target.dataset.workspaceTab) {
      view.active = Number(target.dataset.workspaceTab);
      view.chat = false;
    } else if (target.dataset.workspaceClose) {
      const id = Number(target.dataset.workspaceClose);
      const index = view.tabs.findIndex((tab) => tab.id === id);
      view.tabs = view.tabs.filter((tab) => tab.id !== id);
      if (view.active === id) view.active = view.tabs[Math.max(0, index - 1)]?.id;
      if (!view.tabs.length) addTab(view, "browser");
    } else {
      const tab = active(view);
      switch (target.dataset.workspaceAction) {
        case "expand": view.full = true; view.chat = false; break;
        case "exit": view.full = false; view.chat = false; break;
        case "chat": view.chat = true; break;
        case "show-browser": view.chat = false; break;
        case "hide": enabled = false; break;
        case "new-tab": addTab(view, "browser"); break;
        case "terminal": openTerminal(view); break;
        case "back": if (tab.index > 0) { tab.index--; tab.address = tab.history[tab.index]; tab.error = ""; } break;
        case "forward": if (tab.index < tab.history.length - 1) { tab.index++; tab.address = tab.history[tab.index]; tab.error = ""; } break;
        case "reload": go(tab.address, true); return;
        case "retry": go(tab.address, true); return;
        case "page-counter": tab.counter++; break;
        case "collapse-chat": view.collapsed = !view.collapsed; break;
        case "chat-options": toggleMenu(options, target); return;
        case "environment": event.stopPropagation(); dismissMenu(options); api.environment(); return;
        case "model": event.stopPropagation(); dismissMenu(options); api.model(); return;
        case "permission": event.stopPropagation(); dismissMenu(options); api.permission(); return;
        case "project": dismissMenu(options); api.project(); return;
        case "open-menu": toggleMenu(panel.querySelector("#browserActionsMenu"), target); return;
      }
    }
    dismissMenu(options);
    render();
    if (active(view).kind === "terminal") panel.querySelector(".workspace-terminal-input")?.focus();
    else if (["exit", "chat", "collapse-chat"].includes(target.dataset.workspaceAction)) input.focus({ preventScroll: true });
  }

  mount();
  return {
    render,
    logo,
    adoptSession(id) {
      if (!api.welcome()) return false;
      const key = api.key();
      const sessionKey = `session:${id}`;
      const view = views.get(key);
      if (!view || views.has(sessionKey)) return false;
      views.set(sessionKey, view);
      views.delete(key);
      return true;
    },
    dismissOptions() { return dismissMenu(options, true); },
    toggle() {
      const view = current();
      // Below the split-layout breakpoint, the titlebar is the browser entry point.
      if (window.innerWidth <= 700 && (!enabled || !view.full || view.chat)) {
        enabled = true; view.full = true; view.chat = false;
      } else enabled = !enabled;
      render();
    },
    enabled() { return enabled; },
    show() { enabled = true; render(); },
    terminal() { enabled = true; openTerminal(current()); render(); panel.querySelector(".workspace-terminal-input")?.focus(); },
  };
};
