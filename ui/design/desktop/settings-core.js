/* Current-reference settings pages. Load before app.js; call through CodexSettingsCore.
 * All settings are in-memory fixtures, including permissions, folders and Startup Apps.
 * Unseen menus/categories are intentionally not populated from the old DATA.shortcuts.
 */
(() => {
  "use strict";

  const CATEGORIES = ["All", "Chat", "Voice", "Dots", "Navigation", "Browsers", "Documents", "Coding", "Other"];
  const GROUPS = [
    { id: "navigation-focus-tab-1-9", label: "Focus tab", description: "Focus the tab at this position in the chat tab strip", count: 9 },
    { id: "navigation-go-to-chat-1-9", label: "Go to chat", description: "Open the visible chat in this shortcut slot", count: 9 },
    { id: "navigation-go-to-recent-chat-1-6", label: "Go to recent chat", description: "Open the recently updated chat in this shortcut slot", count: 6 },
  ];
  const SHORTCUTS = window.CodexShortcutRows.flatMap(item => {
    const group = GROUPS.find(group => group.id === item.id);
    return group ? [item, ...Array.from({ length: group.count }, (_, index) => ({
      id: `${item.id}-${index + 1}`, category: item.category, label: `${group.label} ${index + 1}`,
      description: group.description, groupId: item.id, keys: [item.select.value.replace(/1–\d+$/, String(index + 1))],
    }))] : [item];
  });
  const SEND_DESCRIPTION = "Choose when Enter sends a prompt or inserts a new line";
  // Public selector contents verified in references 80–82; no system sound picker or shell is opened.
  const SEND_OPTIONS = [
    { value: "Enter", label: "Enter" },
    { value: "Ctrl+Enter for multiline prompts", label: "⌃ + Enter for multiline prompts" },
    { value: "Ctrl+Enter always", label: "⌃ + Enter always" },
  ];
  const PREFERENCE_SELECTS = {
    coreSendMessage: { label: "Send message", select: { options: SEND_OPTIONS } },
    coreTurnNotifications: { label: "Turn completion notifications", select: { options: ["Never", "Only when unfocused", "Always"] } },
    coreNotificationSound: { label: "Notification sound", select: { options: ["Default", "Classic", "None"], action: "Choose custom sound..." } },
  };
  const DEFAULTS = {
    coreDefaultPermissions: true,
    coreFullAccess: true,
    coreChatFolder: "C:\\Projects\\Codex",
    coreFileDestination: "VS Code",
    coreTerminalShell: "PowerShell",
    coreAppLanguage: "Auto detect",
    coreConfirmClose: "Close shortcut only",
    coreFullView: false,
    coreArchiveInactive: "Never",
    coreCompressHistory: false,
    corePlugins: true,
    coreUpdateIdle: false,
    corePlainText: false,
    coreContextUsage: false,
    coreSendMessage: "Enter",
    coreFollowUp: "Steer",
    coreTurnNotifications: "Only when unfocused",
    corePermissionNotifications: true,
    coreQuestionNotifications: true,
    coreDotNotifications: true,
    coreNotificationSound: "Default",
  };

  function state(ctx) {
    const demo = ctx.demo;
    if (!demo.values) demo.values = {};
    for (const [key, value] of Object.entries(DEFAULTS)) {
      if (demo.values[key] === undefined) demo.values[key] = value;
    }
    for (const item of SHORTCUTS) {
      if (item.select && demo.values[item.id] === undefined) demo.values[item.id] = item.select.value;
    }
    if (!demo.coreSettings) {
      demo.coreSettings = {
        query: "", category: "All", recordingSearch: false,
        bindings: Object.fromEntries(SHORTCUTS.map(item => [item.id, item.keys.slice()])),
        history: [], notice: "", dialog: null, editor: null, menu: null, expandedGroups: [],
      };
    }
    return demo.coreSettings;
  }

  function glyph(ctx, name) {
    if (name === "edit") return '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="m14.5 5.5 4 4M4 20l4.5-1 12-12a2.8 2.8 0 0 0-4-4l-12 12Z"/></svg>';
    if (name === "record") return '<svg class="icon" viewBox="0 0 20 20" aria-hidden="true"><rect x="3" y="3" width="14" height="14" rx="2"/><path d="m10.5 5.5-3 5h3l-1 4 3.5-5H10Z"/></svg>';
    if (name === "vscode") return '<svg class="settings-core-editor-icon" viewBox="0 0 24 24" aria-hidden="true"><path fill="#2489ca" d="m17.5 1.5 5 2.4v16.2l-5 2.4L6.2 12Z"/><path fill="#1070b3" d="m17.5 1.5-11.3 10 11.3 11V1.5Zm0 5.5v10L11.8 12Z"/><path fill="#42a5ef" d="m4.5 5.1 13 11.9v5.5L1 7.6Zm0 13.8L1 16.4 17.5 1.5V7Z"/></svg>';
    return ctx.icon(name);
  }

  function row(ctx, key, label, description, type, options = [], extra = "") {
    return ctx.row(key, label, description, type, options, DEFAULTS[key])
      .replace('class="setting-row', `class="setting-row settings-core-row${extra ? " " + extra : ""}`);
  }

  function customRow(ctx, label, description, control, extra = "") {
    return `<div class="setting-row settings-core-row${extra ? " " + extra : ""}"><div class="setting-copy"><span class="setting-label">${ctx.esc(label)}</span><span class="setting-desc">${ctx.esc(description)}</span></div>${control ? `<div class="setting-control">${control}</div>` : ""}</div>`;
  }

  function group(title, content) {
    return `<div class="settings-group settings-core-group"><h4 class="settings-core-group-title">${title}</h4>${content}</div>`;
  }

  function general(ctx) {
    const values = ctx.demo.values;
    let permissions = row(ctx, "coreDefaultPermissions", "Default permissions", "By default, ChatGPT can read and edit files in its workspace. It can ask for additional access when needed", "toggle");
    if (values.coreFullAccess) permissions = permissions.replace('type="checkbox"', 'type="checkbox" disabled');
    permissions += row(ctx, "coreFullAccess", "Full access", "When ChatGPT runs with full access, it can edit any file on your computer and run commands with network, without your approval. This significantly increases the risk of data loss, leaks, or unexpected behavior. Learn more about elevated risks.", "toggle")
      .replace("Learn more", '<button class="settings-core-link" type="button" data-core-action="permission-help">Learn more</button>');

    const folder = `<span class="settings-core-folder" data-core-folder-display title="${ctx.esc(values.coreChatFolder)}">${ctx.esc(values.coreChatFolder)}</span><button class="settings-core-button" type="button" data-core-action="folder">Change</button>`;
    let destination = row(ctx, "coreFileDestination", "Default file open destination", "Where files and folders open by default", "select", ["VS Code"], "settings-core-destination");
    destination = destination.replace('<span class="setting-control">', `<span class="setting-control">${glyph(ctx, "vscode")}`);
    const generalRows = customRow(ctx, "Folder for chats outside projects", "Choose where new chats outside projects store their files", folder)
      + destination
      + row(ctx, "coreTerminalShell", "Integrated terminal shell", "Choose which shell opens in the integrated terminal.", "select", ["PowerShell"])
      + row(ctx, "coreAppLanguage", "App language", "Choose the language for menus and controls", "select", ["Auto detect"])
      + row(ctx, "coreConfirmClose", "Confirm before closing a window", "Warn when a tab-close shortcut would close the window", "select", ["Close shortcut only"])
      + row(ctx, "coreFullView", "Full view by default", "Open content tabs in full view in new chats", "toggle")
      + customRow(ctx, "Launch at login", "Off", '<button class="settings-core-button" type="button" data-core-action="startup">Open Startup Apps</button>')
      + row(ctx, "coreArchiveInactive", "Automatically archive inactive chats", "Archive local chats after a period of inactivity", "select", ["Never"])
      + row(ctx, "coreCompressHistory", "Compress local chat history", "Save disk space by compressing older local chat history. Restart ChatGPT to apply changes.", "toggle")
      + customRow(ctx, "Import work from other AI apps", "Bring over your setup, projects, and recent chats", '<button class="settings-core-button" type="button" disabled>No data detected</button>')
      + customRow(ctx, "Open source licenses", "Third-party notices for bundled dependencies", '<button class="settings-core-button" type="button" data-core-action="licenses">View</button>')
      + row(ctx, "corePlugins", "Plugins", "Allow ChatGPT to use installed plugins", "toggle")
      + row(ctx, "coreUpdateIdle", "Update app when idle", "Restarts the app to install updates when your computer is idle", "toggle");
    const followUp = `<div class="settings-core-segmented" role="group" aria-label="Follow-up behavior">${["Queue", "Steer"].map(value => `<button type="button" data-core-follow-up="${value}" aria-pressed="${values.coreFollowUp === value}">${value}</button>`).join("")}</div>`;
    const composer = row(ctx, "corePlainText", "Plain text composer", "Keep code, Markdown, and links as literal text when writing messages and viewing your Codex prompts", "toggle")
      + row(ctx, "coreContextUsage", "Show context usage", "See how close the current chat is to its context limit", "toggle")
      + sendRow(ctx)
      + customRow(ctx, "Follow-up behavior", "Queue follow-ups while ChatGPT runs or steer the current run. Press Ctrl+↵ to do the opposite for one message", followUp);
    return group("Permissions", permissions) + group("General", generalRows) + group("Composer", composer);
  }

  function sendRow(ctx) {
    return customRow(ctx, "Send message", SEND_DESCRIPTION, selectControl(ctx, { id: "coreSendMessage", ...PREFERENCE_SELECTS.coreSendMessage }), ctx.demo.values.coreSendMessage === "Enter" ? "settings-core-send-enter" : "")
      .replace('data-core-select="coreSendMessage"', 'data-core-send-message data-core-select="coreSendMessage"');
  }

  function notifications(ctx) {
    return group("Desktop notifications",
      customRow(ctx, "Turn completion notifications", "Set when ChatGPT alerts you that it's finished", selectControl(ctx, { id: "coreTurnNotifications", ...PREFERENCE_SELECTS.coreTurnNotifications }))
      + row(ctx, "corePermissionNotifications", "Enable permission notifications", "Show alerts when a thread needs your approval", "toggle")
      + row(ctx, "coreQuestionNotifications", "Enable question notifications", "Show alerts when a thread asks a question", "toggle")
      + row(ctx, "coreDotNotifications", "Enable dot notifications", "Show alerts when a dot messages you or needs your input", "toggle")
      + customRow(ctx, "Notification sound", "Sound for task completion, permission requests, and questions", selectControl(ctx, { id: "coreNotificationSound", ...PREFERENCE_SELECTS.coreNotificationSound })));
  }

  function bindingText(binding) {
    return binding.replace(/^Shift\+\/$/, "Shift+?").replace(/Meta/g, "Win").replace(/ArrowLeft/g, "←").replace(/ArrowRight/g, "→").replace(/ArrowUp/g, "↑").replace(/ArrowDown/g, "↓").replace(/Escape/g, "Esc").replace(/Enter/g, "↵");
  }

  function bindingLine(ctx, item, binding, index) {
    const name = ctx.esc(item.label);
    const editor = state(ctx).editor;
    if (editor?.id === item.id && editor.index === index) {
      return `<div class="settings-core-binding settings-core-editing" data-core-editing><div class="settings-core-inline-field"><input class="settings-core-inline-recorder" data-core-recorder aria-label="Shortcut for ${name}" aria-describedby="settings-core-shortcut-error" autocomplete="off" readonly placeholder="Press shortcut" value="${ctx.esc(editor.pending || "")}"><span id="settings-core-shortcut-error" class="settings-core-error" data-core-shortcut-error role="status" aria-live="polite">${ctx.esc(editor.error || "")}</span></div><button class="settings-core-cancel" type="button" data-core-cancel-editor>Cancel</button></div>`;
    }
    return `<div class="settings-core-binding">${binding ? `<kbd>${ctx.esc(bindingText(binding))}</kbd>` : '<span class="settings-core-unassigned">Unassigned</span>'}<button class="settings-core-icon-button" type="button" data-core-edit="${item.id}" data-core-index="${index}" aria-label="${binding ? `Edit ${ctx.esc(binding)} for` : "Assign shortcut for"} ${name}" title="Edit shortcut">${glyph(ctx, "edit")}</button>${binding ? `<button class="settings-core-icon-button settings-core-delete" type="button" data-core-remove="${item.id}" data-core-index="${index}" aria-label="Remove ${ctx.esc(binding)} for ${name}" title="Remove shortcut">${glyph(ctx, "trash")}</button>` : ""}</div>`;
  }

  function selectControl(ctx, item) {
    const core = state(ctx);
    const value = ctx.demo.values[item.id];
    const open = core.menu === item.id;
    const options = item.select.options || [item.select.value];
    const command = item.select.action ? `<button type="button" role="menuitem" data-core-select-action="${item.id}">${ctx.esc(item.select.action)}</button>` : "";
    return `<div class="settings-core-select-wrap" data-core-select="${item.id}"><button class="select settings-core-select-trigger" type="button" data-core-menu="${item.id}" aria-label="${ctx.esc(item.label)}" aria-haspopup="menu" aria-expanded="${open}">${ctx.esc(value)}${glyph(ctx, "chevron-down")}</button>${open ? `<div class="settings-core-select-menu" role="menu" aria-label="${ctx.esc(item.label)}">${options.map(option => { const label = typeof option === "string" ? option : option.label; const optionValue = typeof option === "string" ? option : option.value; return `<button type="button" role="menuitemradio" data-core-select-value="${ctx.esc(optionValue)}" aria-checked="${value === optionValue}">${ctx.esc(label)}${value === optionValue ? glyph(ctx, "check") : ""}</button>`; }).join("")}${item.select.customize ? `<button type="button" role="menuitem" class="settings-core-customize" data-core-customize="${item.id}">Customize...</button>` : ""}${command}</div>` : ""}</div>`;
  }

  function shortcutResults(ctx) {
    const core = state(ctx);
    const query = core.query.trim().toLowerCase();
    const matches = (label, description, keys) => !query || `${label} ${description} ${keys.join(" ")}`.toLowerCase().includes(query);
    let content = "";
    for (const category of CATEGORIES.slice(1)) {
      if (core.category !== "All" && core.category !== category) continue;
      let rows = "";
      if (category === "Chat" && matches("Send message", SEND_DESCRIPTION, [ctx.demo.values.coreSendMessage])) rows += sendRow(ctx);
      for (const item of SHORTCUTS.filter(item => item.category === category)) {
        if (item.groupId && !query && !core.expandedGroups.includes(item.groupId)) continue;
        const keys = core.bindings[item.id];
        if (!matches(item.label, item.description, item.select ? [ctx.demo.values[item.id] || item.select.value] : keys)) continue;
        if (item.select) {
          rows += customRow(ctx, item.label, item.description, selectControl(ctx, item), item.category === "Browsers" ? "settings-core-shortcut-row settings-core-inline-select" : "");
          continue;
        }
        const extra = `settings-core-shortcut-row${keys.length > 1 ? " settings-core-multiple-bindings" : ""}${item.groupId ? " settings-core-group-child" : ""}`;
        rows += customRow(ctx, item.label, item.description, `<div class="settings-core-bindings">${keys.length ? keys.map((binding, index) => bindingLine(ctx, item, binding, index)).join("") : bindingLine(ctx, item, "", 0)}</div>`, extra);
        if (item.note) rows = rows.replace(ctx.esc(item.description) + "</span>", ctx.esc(item.description) + `<span class="settings-core-shortcut-note">${ctx.esc(item.note)}</span></span>`);
      }
      if (rows) content += group(category, rows);
    }
    return `${core.history.length || core.notice ? `<div class="settings-core-notice" role="status"><span>${ctx.esc(core.notice)}</span>${core.history.length ? '<button class="settings-core-link" type="button" data-core-undo>Undo</button>' : ""}</div>` : ""}${content || `<p class="settings-core-empty" role="status">${query ? "No shortcuts found." : "No shortcuts are included for this category in this preview."}</p>`}`;
  }

  function shortcuts(ctx) {
    const core = state(ctx);
    return `<div class="settings-core-shortcut-tools"><div class="settings-core-search">${glyph(ctx, "search")}<input type="search" data-core-shortcut-search aria-label="Search shortcuts" placeholder="${core.recordingSearch ? "Press shortcut to search" : "Search shortcuts"}" value="${ctx.esc(core.query)}" autocomplete="off" spellcheck="false"><button class="settings-core-icon-button" type="button" data-core-record-search aria-label="Filter by shortcut" title="Filter by shortcut" aria-pressed="${core.recordingSearch}">${glyph(ctx, "record")}</button></div><div class="settings-core-tabs" role="tablist" aria-label="Shortcut categories">${CATEGORIES.map(category => `<button type="button" id="settings-core-tab-${category.toLowerCase()}" role="tab" data-core-category="${category}" aria-selected="${core.category === category}" aria-controls="settings-core-shortcut-results" tabindex="${core.category === category ? 0 : -1}">${category}</button>`).join("")}</div></div><div id="settings-core-shortcut-results" class="settings-core-shortcut-results" data-core-shortcut-results role="tabpanel" aria-labelledby="settings-core-tab-${core.category.toLowerCase()}">${shortcutResults(ctx)}</div>`;
  }

  function render(section, ctx) {
    const pages = {
      general: ["General", "Set your app language and other preferences", general],
      notifications: ["Notifications", "Choose which notifications you get and how you get them", notifications],
      voice: ["Voice", "Set up voice chat and dictation", () => group("Dictation", customRow(ctx, "Dictation unavailable", "Dictation is not available in your current configuration", ""))],
      shortcuts: ["Keyboard shortcuts", "Review and change keyboard shortcuts", shortcuts],
    };
    const page = Object.hasOwn(pages, section) ? pages[section] : null;
    if (!page) return null;
    state(ctx).dialog = null;
    state(ctx).editor = null;
    state(ctx).menu = null;
    return `<section class="settings-section settings-core-section settings-core-${section}" data-core-page="${section}"><div class="settings-section-head settings-core-head"><h3>${page[0]}</h3><p>${page[1]}</p></div>${page[2](ctx)}<div data-core-dialog-slot></div></section>`;
  }

  function focus(root, selector) {
    const control = root.querySelector(selector);
    control?.focus({ preventScroll: true });
    return Boolean(control);
  }

  function refreshShortcuts(root, ctx, selector) {
    const core = state(ctx);
    const results = root.querySelector("[data-core-shortcut-results]");
    if (results) {
      results.innerHTML = shortcutResults(ctx);
      results.setAttribute("aria-labelledby", `settings-core-tab-${core.category.toLowerCase()}`);
      for (const tab of root.querySelectorAll("[data-core-category]")) {
        const selected = tab.dataset.coreCategory === core.category;
        tab.setAttribute("aria-selected", String(selected));
        tab.tabIndex = selected ? 0 : -1;
      }
    } else {
      // Keep unrelated preference rows, switches and focus intact when a menu changes.
      for (const wrap of root.querySelectorAll("[data-core-select]")) {
        const id = wrap.dataset.coreSelect;
        if (PREFERENCE_SELECTS[id]) wrap.outerHTML = selectControl(ctx, { id, ...PREFERENCE_SELECTS[id] });
      }
    }
    const menu = root.querySelector('.settings-core-select-menu');
    if (menu && menu.getBoundingClientRect().bottom > root.closest('.settings-content').getBoundingClientRect().bottom - 8) menu.classList.add('is-above');
    if (selector && !focus(root, selector)) focus(root, "[data-core-shortcut-search]");
  }

  function remember(ctx, notice) {
    const core = state(ctx);
    core.history.push({ bindings: Object.fromEntries(Object.entries(core.bindings).map(([id, keys]) => [id, keys.slice()])), selects: Object.fromEntries(SHORTCUTS.filter(item => item.select).map(item => [item.id, ctx.demo.values[item.id]])), notice: core.notice });
    core.notice = notice;
  }

  function scope(item) {
    if (["Documents", "Browsers"].includes(item.category)) return item.category;
    if (["approve-request", "decline-request"].includes(item.id)) return "approval";
    if (["send-background", "send-custom", "queue-prompt", "steer-prompt"].includes(item.id)) return "composer";
    return "global";
  }

  function conflict(ctx, candidate, id, index) {
    if (!candidate || state(ctx).bindings[id][index] === candidate) return "";
    const currentScope = scope(SHORTCUTS.find(item => item.id === id));
    if (["global", "composer"].includes(currentScope) && candidate === sendShortcut(ctx.demo.values.coreSendMessage)) return "Send message";
    for (const item of SHORTCUTS) {
      const otherScope = scope(item);
      if (currentScope !== otherScope && currentScope !== "global" && otherScope !== "global") continue;
      if (state(ctx).bindings[item.id].some((key, position) => key === candidate && (item.id !== id || position !== index))) return item.label;
    }
    return "";
  }

  function sendShortcut(value) {
    return value === "Enter" ? "Enter" : "Ctrl+Enter";
  }

  function closeEditor(root, ctx, restoreFocus = true) {
    const editor = state(ctx).editor;
    state(ctx).editor = null;
    refreshShortcuts(root, ctx, restoreFocus && editor ? `[data-core-edit="${editor.id}"][data-core-index="${editor.index}"]` : null);
  }

  function closeDialog(root, ctx) {
    const core = state(ctx);
    const selector = core.dialog?.returnFocus;
    const dialog = root.querySelector("[data-core-dialog]");
    if (dialog?.open) dialog.close();
    root.querySelector("[data-core-dialog-slot]").replaceChildren();
    core.dialog = null;
    if (selector && !focus(root, selector)) focus(root, "[data-core-shortcut-search]");
  }

  function openDialog(root, ctx, kind, item, index = 0) {
    const core = state(ctx);
    let title, content, footer;
    const close = '<button class="settings-core-button" type="button" data-core-action="close-dialog">Done</button>';
    core.dialog = { kind, returnFocus: `[data-core-action="${kind}"]` };
    if (kind === "folder") {
      title = "Folder for chats outside projects";
      content = `<label class="settings-core-field-label" for="settings-core-folder-input">Folder</label><input class="text-input" id="settings-core-folder-input" data-core-folder-input type="text" value="${ctx.esc(ctx.demo.values.coreChatFolder)}" maxlength="260" autocomplete="off" spellcheck="false" aria-describedby="settings-core-folder-help settings-core-folder-error"><p class="settings-core-dialog-help" id="settings-core-folder-help">Synthetic local folder for this preview only. No folder picker is opened and no files are changed.</p><p class="settings-core-error" id="settings-core-folder-error" data-core-folder-error role="status"></p>`;
      footer = '<button class="settings-core-button" type="button" data-core-action="close-dialog">Cancel</button><button class="settings-core-button settings-core-primary" type="button" data-core-action="save-folder">Save</button>';
    } else {
      const descriptions = {
        startup: ["Launch at login", "Startup Apps is not opened in this design preview. Launch at login remains Off."],
        licenses: ["Open source licenses", "This is a local preview of the license viewer. Bundled third-party notices are not loaded here."],
        "permission-help": ["Full access", "These permission controls are local design fixtures. Changing them does not grant file or network access or run commands."],
      };
      [title, content] = descriptions[kind];
      content = `<p class="settings-core-dialog-help">${content}</p>`;
      footer = close;
    }
    root.querySelector("[data-core-dialog-slot]").innerHTML = `<dialog class="settings-core-dialog" data-core-dialog aria-labelledby="settings-core-dialog-title"><h4 id="settings-core-dialog-title">${title}</h4>${content}<div class="settings-core-dialog-actions">${footer}</div></dialog>`;
    root.querySelector("[data-core-dialog]").showModal();
    if (kind === "folder") focus(root, "[data-core-folder-input]");
  }

  function combination(event) {
    if (["Control", "Alt", "Shift", "Meta", "OS", "AltGraph"].includes(event.key)) return { pending: true };
    if (event.isComposing || ["Dead", "Process", "Unidentified"].includes(event.key) || event.getModifierState?.("AltGraph")) return { pending: true };
    const modifiers = [event.ctrlKey && "Ctrl", event.altKey && "Alt", event.shiftKey && "Shift", event.metaKey && "Meta"].filter(Boolean);
    const punctuation = { Backquote: "`", Minus: "-", Equal: "=", BracketLeft: "[", BracketRight: "]", Backslash: "\\", Semicolon: ";", Quote: "'", Comma: ",", Period: ".", Slash: "/", Space: "Space" };
    let key = punctuation[event.code] || event.key;
    if (/^Key[A-Z]$/.test(event.code)) key = event.code.slice(3);
    else if (/^Digit\d$/.test(event.code)) key = event.code.slice(5);
    else if (/^Numpad/.test(event.code)) key = event.code;
    else if (key.length === 1) key = key.toUpperCase();
    const aliases = { " ": "Space", Esc: "Escape", OS: "Meta", Del: "Delete", Left: "ArrowLeft", Right: "ArrowRight", Up: "ArrowUp", Down: "ArrowDown" };
    key = aliases[key] || key;
    return { value: [...modifiers, key].join("+") };
  }

  function consume(event, prevent = false) {
    if (prevent) event.preventDefault();
    event.stopPropagation();
    return true;
  }

  function handle(event, ctx) {
    if (!["click", "input", "change", "keydown"].includes(event.type)) return false;
    const target = event.target?.closest ? event.target : event.target?.parentElement;
    const root = target?.closest("[data-core-page]") || (["click", "keydown"].includes(event.type) && (ctx.demo.coreSettings?.menu || ctx.demo.coreSettings?.editor) ? document.querySelector("[data-core-page]") : null);
    if (!root) return false;
    const core = state(ctx);
    const dialog = root.querySelector("[data-core-dialog]");
    const navigationTab = event.key === "Tab" && !event.ctrlKey && !event.altKey && !event.metaKey;

    if (event.type === "keydown" && core.menu) {
      const id = core.menu;
      const items = [...root.querySelectorAll('.settings-core-select-menu button')];
      const index = items.indexOf(target);
      if (["Escape", "Tab"].includes(event.key)) {
        core.menu = null;
        refreshShortcuts(root, ctx, `[data-core-menu="${id}"]`);
        return consume(event, event.key === "Escape");
      }
      const directions = { ArrowDown: (index + 1) % items.length, ArrowUp: (index + items.length - 1) % items.length, Home: 0, End: items.length - 1 };
      if (directions[event.key] !== undefined) { items[directions[event.key]]?.focus(); return consume(event, true); }
    }

    if (event.type === "keydown" && core.editor && (event.key === "Escape" || target.matches("[data-core-recorder]"))) {
      if (event.key === "Escape") { closeEditor(root, ctx); return consume(event, true); }
      if (navigationTab) return consume(event);
      if (event.repeat) return consume(event, true);
      const captured = combination(event);
      const input = root.querySelector("[data-core-recorder]");
      if (captured.pending) {
        input.value = [event.ctrlKey && "Ctrl", event.altKey && "Alt", event.shiftKey && "Shift", event.metaKey && "Meta"].filter(Boolean).join("+");
      } else {
        const duplicate = conflict(ctx, captured.value, core.editor.id, core.editor.index);
        if (duplicate) {
          input.value = bindingText(captured.value);
          input.setAttribute("aria-invalid", "true");
          root.querySelector("[data-core-shortcut-error]").textContent = `Already assigned to “${duplicate}”. Choose a different shortcut.`;
        } else {
          if (core.bindings[core.editor.id][core.editor.index] !== captured.value) {
            remember(ctx, "Shortcut updated.");
            core.bindings[core.editor.id][core.editor.index] = captured.value;
            const item = SHORTCUTS.find(item => item.id === core.editor.id);
            if (item.groupId) ctx.demo.values[item.groupId] = "Custom";
          }
          closeEditor(root, ctx);
        }
      }
      return consume(event, true);
    }

    if (event.type === "keydown" && dialog?.open) {
      if (event.key === "Escape") { closeDialog(root, ctx); return consume(event, true); }
      if (navigationTab) {
        const controls = Array.from(dialog.querySelectorAll('button:not([disabled]), input:not([disabled]), [tabindex="0"]'));
        const next = event.shiftKey ? controls.at(-1) : controls[0];
        if ((event.shiftKey && target === controls[0]) || (!event.shiftKey && target === controls.at(-1))) { next?.focus(); return consume(event, true); }
      }
      return consume(event);
    }

    if (event.type === "keydown" && target.matches("[data-core-shortcut-search]")) {
      if (event.key === "Escape" && (target.value || core.recordingSearch)) {
        target.value = core.query = "";
        core.recordingSearch = false;
        target.placeholder = "Search shortcuts";
        root.querySelector("[data-core-record-search]").setAttribute("aria-pressed", "false");
        refreshShortcuts(root, ctx);
        return consume(event, true);
      }
      if (core.recordingSearch && !navigationTab && event.key !== "Escape") {
        const captured = combination(event);
        if (!captured.pending) {
          target.value = core.query = captured.value;
          refreshShortcuts(root, ctx);
        }
        return consume(event, true);
      }
      return false;
    }

    if (event.type === "keydown" && target.matches("[data-core-category]")) {
      const position = CATEGORIES.indexOf(core.category);
      const directions = { ArrowRight: (position + 1) % CATEGORIES.length, ArrowLeft: (position + CATEGORIES.length - 1) % CATEGORIES.length, Home: 0, End: CATEGORIES.length - 1 };
      if (directions[event.key] === undefined) return false;
      core.editor = null;
      core.category = CATEGORIES[directions[event.key]];
      refreshShortcuts(root, ctx, `[data-core-category="${core.category}"]`);
      return consume(event, true);
    }

    if (event.type === "input" && target.matches("[data-core-shortcut-search]")) {
      core.editor = null;
      core.query = target.value;
      refreshShortcuts(root, ctx);
      return true;
    }
    if (event.type === "input" && target.matches("[data-core-folder-input]")) {
      target.setAttribute("aria-invalid", "false");
      root.querySelector("[data-core-folder-error]").textContent = "";
      return true;
    }
    // The existing delegated change handler owns the other data-settings-demo controls.
    if (event.type !== "click") return false;
    if (target.closest("[data-core-cancel-editor]")) { closeEditor(root, ctx); return consume(event); }
    if (core.editor && !target.closest("[data-core-editing]")) closeEditor(root, ctx, false);
    if (core.menu && !target.closest(`[data-core-select="${core.menu}"]`)) {
      core.menu = null;
      refreshShortcuts(root, ctx);
    }
    const menuTrigger = target.closest('[data-core-menu]');
    if (menuTrigger) {
      const id = menuTrigger.dataset.coreMenu;
      core.menu = core.menu === id ? null : id;
      refreshShortcuts(root, ctx, core.menu ? '.settings-core-select-menu [aria-checked="true"]' : `[data-core-menu="${id}"]`);
      return consume(event);
    }
    const customize = target.closest('[data-core-customize]');
    if (customize) {
      const id = customize.dataset.coreCustomize;
      core.menu = null;
      if (!core.expandedGroups.includes(id)) core.expandedGroups.push(id);
      refreshShortcuts(root, ctx, `[data-core-menu="${id}"]`);
      return consume(event);
    }
    const menuAction = target.closest('[data-core-select-action]');
    if (menuAction) {
      core.menu = null;
      refreshShortcuts(root, ctx, `[data-core-menu="${menuAction.dataset.coreSelectAction}"]`);
      ctx.toast("Custom sound selection is unavailable in this local UI preview.");
      return consume(event);
    }
    const option = target.closest('[data-core-select-value]');
    if (option) {
      const id = option.closest('[data-core-select]').dataset.coreSelect;
      if (ctx.demo.values[id] !== option.dataset.coreSelectValue) {
        if (!PREFERENCE_SELECTS[id]) remember(ctx, "Shortcut updated.");
        ctx.demo.values[id] = option.dataset.coreSelectValue;
        for (const child of SHORTCUTS.filter(item => item.groupId === id)) {
          const number = child.id.split('-').at(-1);
          core.bindings[child.id] = [option.dataset.coreSelectValue.replace(/1–\d+$/, number)];
        }
      }
      core.menu = null;
      refreshShortcuts(root, ctx, `[data-core-menu="${id}"]`);
      return consume(event);
    }
    if (target === dialog) {
      const bounds = dialog.getBoundingClientRect();
      if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) closeDialog(root, ctx);
      return consume(event);
    }
    if (target.closest("[data-core-category]")) {
      core.category = target.closest("[data-core-category]").dataset.coreCategory;
      refreshShortcuts(root, ctx);
      return true;
    }
    if (target.closest("[data-core-record-search]")) {
      core.recordingSearch = !core.recordingSearch;
      root.querySelector("[data-core-record-search]").setAttribute("aria-pressed", String(core.recordingSearch));
      const search = root.querySelector("[data-core-shortcut-search]");
      search.placeholder = core.recordingSearch ? "Press shortcut to search" : "Search shortcuts";
      search.focus({ preventScroll: true });
      return true;
    }
    const followUp = target.closest("[data-core-follow-up]");
    if (followUp) {
      ctx.demo.values.coreFollowUp = followUp.dataset.coreFollowUp;
      for (const button of root.querySelectorAll("[data-core-follow-up]")) button.setAttribute("aria-pressed", String(button === followUp));
      return true;
    }
    const edit = target.closest("[data-core-edit]");
    if (edit) {
      const item = SHORTCUTS.find(item => item.id === edit.dataset.coreEdit);
      core.editor = { id: item.id, index: Number(edit.dataset.coreIndex) };
      refreshShortcuts(root, ctx, "[data-core-recorder]");
      return consume(event);
    }
    const remove = target.closest("[data-core-remove]");
    if (remove) {
      const id = remove.dataset.coreRemove;
      remember(ctx, "Shortcut removed.");
      core.bindings[id].splice(Number(remove.dataset.coreIndex), 1);
      const item = SHORTCUTS.find(item => item.id === id);
      if (item.groupId) ctx.demo.values[item.groupId] = "Custom";
      refreshShortcuts(root, ctx, `[data-core-edit="${id}"]`);
      return consume(event);
    }
    if (target.closest("[data-core-undo]")) {
      const previous = core.history.pop();
      if (previous) { core.bindings = previous.bindings; Object.assign(ctx.demo.values, previous.selects); core.notice = previous.notice; }
      refreshShortcuts(root, ctx);
      focus(root, core.history.length ? "[data-core-undo]" : "[data-core-shortcut-search]");
      return consume(event);
    }
    const action = target.closest("[data-core-action]")?.dataset.coreAction;
    if (!action) return Boolean(dialog?.contains(target));
    if (["folder", "startup", "licenses", "permission-help"].includes(action)) openDialog(root, ctx, action);
    else if (action === "close-dialog") closeDialog(root, ctx);
    else if (action === "save-folder") {
      const input = root.querySelector("[data-core-folder-input]");
      const value = input.value.trim();
      if (!/^[a-z]:[\\/]/i.test(value) || /[<>"|?*\u0000-\u001f]/.test(value)) {
        input.setAttribute("aria-invalid", "true");
        root.querySelector("[data-core-folder-error]").textContent = "Enter a local folder such as C:\\Projects\\Codex.";
        input.focus();
        return consume(event);
      }
      ctx.demo.values.coreChatFolder = value;
      const display = root.querySelector("[data-core-folder-display]");
      display.textContent = display.title = value;
      closeDialog(root, ctx);
    } else return false;
    return consume(event);
  }

  window.CodexSettingsCore = { render, handle };
})();
