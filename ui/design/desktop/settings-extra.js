/* Current public UI references: Appearance, Mini & Pets, Browser, Computer use.
 * All edits and dialogs are local design fixtures; no browser, OS or model operation.
 */
(() => {
  "use strict";
  const PETS = [
    ["codex", "Codex", "The original Codex companion."],
    ["dewey", "Dewey", "A calm companion for focused workspace days"],
    ["fireball", "Fireball", "Hot path energy for fast iteration."],
    ["hoots", "Hoots", "A sharp-eyed owl for polished work in a blink."],
    ["rocky", "Rocky", "A steady rock when the diff gets large."],
    ["seedy", "Seedy", "Small green shoots for new ideas."],
    ["stacky", "Stacky", "A balanced stack for deep work."],
    ["bsod", "BSOD", "A tiny blue-screen gremlin."],
    ["null-signal", "Null Signal", "Quiet signal from the void."],
  ];
  const DEFAULTS = {
    extraColorMode: "system", extraTheme: "ChatGPT", extraAccent: "Default",
    extraBackground: "#FFFFFF", extraForeground: "#1A1C1F", extraFont: "System",
    extraUiSize: 14, extraCodeSize: 12, extraMotion: "System", extraSeparateModes: false,
    extraContentFont: "Same as UI font", extraCodeFont: "System", extraTranslucent: true,
    extraContrast: 45, extraDiffMarkers: "Color", extraPointer: false,
    extraPet: "codex", extraPetSize: 25, extraWebDestination: "Default browser",
    extraLocalDestination: "ChatGPT", extraFullUrl: false,
    extraScreenshots: "Always include", extraAskDownload: false,
  };
  const FONTS = ["System", "AcadEref", "AIGDT", "Alef", "AmdtSymbols", "AMGDT", "Amiri", "Amiri Quran", "Arial", "Arial Unicode MS", "Artifakt Element", "Artifakt Element Hair"];

  function state(ctx) {
    for (const [key, value] of Object.entries(DEFAULTS)) if (ctx.demo.values[key] === undefined) ctx.demo.values[key] = value;
    if (!ctx.demo.extraSettings) ctx.demo.extraSettings = { advanced: false, awake: false, customPets: [], dialog: null };
    return ctx.demo.extraSettings;
  }
  function button(ctx, action, label, extra = "") {
    return `<button type="button" class="extra-button" data-extra-action="${action}" ${extra}>${label}</button>`;
  }
  function row(ctx, label, description, control, extra = "") {
    return `<div class="setting-row extra-row ${extra}"><div class="setting-copy"><span class="setting-label">${ctx.esc(label)}</span>${description ? `<span class="setting-desc">${ctx.esc(description)}</span>` : ""}</div><div class="setting-control">${control}</div></div>`;
  }
  function select(ctx, key, label, description, options, extra = "") {
    let markup = ctx.row(key, label, description, "select", options, DEFAULTS[key]).replace('class="setting-row', `class="setting-row extra-row ${extra}`);
    if (["extraContentFont", "extraCodeFont"].includes(key)) markup = markup.replace('</span></div>', '<select class="select" aria-label="' + label + ' style" disabled><option>Regular</option></select></span></div>');
    return markup;
  }
  function toggle(ctx, key, label, description) {
    return ctx.row(key, label, description, "toggle", [], DEFAULTS[key]).replace('class="setting-row', 'class="setting-row extra-row');
  }
  function segment(ctx, key, choices) {
    return `<div class="extra-segments" role="group" aria-label="${ctx.esc(key.replace(/^extra/, ""))}">${choices.map(value => `<button type="button" data-extra-value="${ctx.esc(value)}" data-extra-key="${key}" aria-pressed="${ctx.demo.values[key] === value}">${ctx.esc(value)}</button>`).join("")}</div>`;
  }
  function menu(ctx, name, label, items, className = "") {
    return `<div class="extra-menu-anchor ${className}"><button type="button" class="extra-pill" data-extra-menu="${name}" aria-haspopup="menu" aria-expanded="false">${label}${ctx.icon("chevron-down")}</button><div class="extra-menu" role="menu" aria-label="${name}" hidden>${items}</div></div>`;
  }
  function menuItem(ctx, label, key, value, prefix = "") {
    return `<button type="button" role="menuitemradio" aria-checked="${ctx.demo.values[key] === value}" data-extra-key="${key}" data-extra-value="${ctx.esc(value)}">${prefix}<span>${ctx.esc(label)}</span>${ctx.demo.values[key] === value ? ctx.icon("check") : ""}</button>`;
  }
  function color(ctx, key) {
    const value = /^#[\da-f]{6}$/i.test(ctx.demo.values[key]) ? ctx.demo.values[key] : DEFAULTS[key];
    return `<label class="extra-color" aria-label="${key === "extraBackground" ? "Background" : "Foreground"} color"><input type="color" data-extra-color="${key}" aria-label="${key === "extraBackground" ? "Background" : "Foreground"} color" value="${value}"><span>${ctx.esc(value.toUpperCase())}</span></label>`;
  }
  function appearance(ctx) {
    const values = ctx.demo.values, extra = state(ctx);
    const themeMenu = menu(ctx, "Theme", `<span class="extra-aa">Aa</span>${ctx.esc(values.extraTheme)}`, menuItem(ctx, "ChatGPT", "extraTheme", "ChatGPT", '<span class="extra-aa">Aa</span>') + `<button type="button" role="menuitem" data-extra-action="codex-themes"><span class="extra-aa muted">Aa</span><span>Codex themes</span>${ctx.icon("chevron-right")}</button>`, "extra-theme-menu");
    const colorModes = `<div class="extra-color-modes" role="group" aria-label="Color mode">${["system", "light", "dark"].map(mode => `<button type="button" data-extra-key="extraColorMode" data-extra-value="${mode}" aria-pressed="${values.extraColorMode === mode}" aria-label="${mode[0].toUpperCase() + mode.slice(1)} color mode"><img src="assets/color-mode-${mode}.png" alt=""></button>`).join("")}</div>`;
    const fontMenu = menu(ctx, "Font", ctx.esc(values.extraFont), FONTS.map(font => menuItem(ctx, font, "extraFont", font)).join(""), "extra-font-menu");
    let body = `<h4 class="extra-group-title">Visual style</h4><div class="settings-group extra-group">`
      + row(ctx, "Color mode", "Use light or dark colors, or follow your system setting", colorModes, "extra-color-mode-row")
      + row(ctx, "Theme", "Start with a preset, then adjust its colors and fonts", `<button type="button" class="extra-icon-button" data-extra-action="export-theme" aria-label="Export theme">${ctx.icon("download")}</button><button type="button" class="extra-icon-button" data-extra-action="copy-theme" aria-label="Copy theme">${ctx.icon("copy")}</button>${themeMenu}`)
      + row(ctx, "Accent", "Set the color for highlights and selected controls", menu(ctx, "Accent", '<i class="extra-swatch"></i>' + ctx.esc(values.extraAccent), menuItem(ctx, "Default", "extraAccent", "Default", '<i class="extra-swatch"></i>')))
      + row(ctx, "Background", "Set the color behind app content", color(ctx, "extraBackground"))
      + row(ctx, "Foreground", "Choose the main text color", color(ctx, "extraForeground"))
      + row(ctx, "Font", "Set the font for menus and controls", fontMenu) + `</div>`;
    body += `<button type="button" class="extra-advanced" data-extra-action="advanced" aria-expanded="${extra.advanced}" aria-controls="extra-advanced-content">Advanced${ctx.icon(extra.advanced ? "chevron-down" : "chevron-right")}</button><div id="extra-advanced-content" class="settings-group extra-group"${extra.advanced ? "" : " hidden"}>`;
    for (const [key, label, description] of [["extraUiSize", "UI font size", "Adjust the base size used for ChatGPT"], ["extraCodeSize", "Code font size", "Adjust the base size used for code across chats and diffs"]]) {
      body += row(ctx, label, description, `<label class="extra-number"><input type="number" min="10" max="24" step="1" data-extra-number="${key}" aria-label="${label}" value="${values[key]}"><span>px</span></label>`);
    }
    body += row(ctx, "Reduce motion", "Reduce animations or match your system", segment(ctx, "extraMotion", ["System", "On", "Off"]));
    body += toggle(ctx, "extraSeparateModes", "Separate light and dark modes", "Choose a theme, colors, and font for each");
    body += row(ctx, "UI font style", "Adjust the weight and style of interface text", '<select class="select" aria-label="UI font style" disabled><option>Regular</option></select>', "extra-spaced-row");
    body += select(ctx, "extraContentFont", "Content font", "Set the font for chat messages and pages", ["Same as UI font", ...FONTS]);
    body += select(ctx, "extraCodeFont", "Code font", "Set the font for code", FONTS);
    body += toggle(ctx, "extraTranslucent", "Translucent sidebar", "Let the background show through the sidebar");
    body += row(ctx, "Contrast", "Adjust how strongly text and controls stand out from the background", `<input class="extra-range" type="range" min="0" max="100" data-extra-range="extraContrast" aria-label="Contrast" value="${values.extraContrast}"><output data-extra-output="extraContrast">${values.extraContrast}</output>`);
    body += row(ctx, "Diff markers", "Show changes using colors or +/- markers", segment(ctx, "extraDiffMarkers", ["Color", "+/-"]), "extra-spaced-row");
    body += toggle(ctx, "extraPointer", "Use pointer cursors", "Change the cursor to a pointer when hovering over interactive elements");
    return body + `</div>`;
  }
  function pets(ctx) {
    const extra = state(ctx), values = ctx.demo.values;
    const allPets = PETS.concat(extra.customPets);
    return `<div class="extra-pet-heading"><div><h4>Pick a pet</h4><p>Mini manages chats and surfaces what needs attention</p></div><div><button type="button" class="extra-icon-button" data-extra-action="refresh-pets" aria-label="Refresh pets">${ctx.icon("refresh")}</button>${button(ctx, "create-pet", "Create")}${button(ctx, "wake-mini", extra.awake ? "Sleep Mini" : "Wake Mini")}</div></div><div class="extra-pet-list">${allPets.map(([id, name, description]) => `<div class="extra-pet-row"><img src="assets/pets/${PETS.some(pet => pet[0] === id) ? id : "codex"}.png" alt="${ctx.esc(name)}"><div><strong>${ctx.esc(name)}</strong><p>${ctx.esc(description)}</p></div>${button(ctx, "select-pet", values.extraPet === id ? "Selected" : "Select", `data-extra-pet="${ctx.esc(id)}"${values.extraPet === id ? " disabled" : ""}`)}</div>`).join("")}</div><div class="extra-custom-pets"><div><strong>Custom pets</strong></div>${button(ctx, "pet-folder", 'Open folder ' + ctx.icon("external"))}</div><h4 class="extra-group-title">Appearance</h4><div class="settings-group extra-group">${row(ctx, "Pet size", "Adjust the size of your pet", `<input class="extra-range" type="range" min="0" max="100" data-extra-range="extraPetSize" style="--range-progress:${values.extraPetSize}%" value="${values.extraPetSize}" aria-label="Pet size">`)}</div>${extra.awake ? `<aside class="extra-mini-preview" aria-label="Mini preview"><img src="assets/pets/${PETS.some(pet => pet[0] === values.extraPet) ? values.extraPet : "codex"}.png" alt=""><span>Mini · local preview</span><button type="button" data-extra-action="wake-mini" aria-label="Close Mini">${ctx.icon("x")}</button></aside>` : ""}`;
  }
  function disabledIntegration(ctx, label, image) {
    return `<div class="extra-disabled-integration"><img src="assets/${image}.png" alt=""><div><span class="setting-label">${label}</span><p>Disabled by your organization or unavailable in your region</p></div><label class="toggle"><input type="checkbox" disabled aria-label="${label}"><span class="toggle-track"></span></label></div>`;
  }
  function browser(ctx) {
    return disabledIntegration(ctx, "Browser", "browser") + `<h4 class="extra-group-title extra-browser-general">General${button(ctx, "import-browser", "Import...")}</h4><div class="settings-group extra-group">`
      + select(ctx, "extraWebDestination", "Web URL and link open destination", "", ["Default browser", "ChatGPT"])
      + select(ctx, "extraLocalDestination", "Local URL open destination", "Where local development sites open by default", ["ChatGPT", "Default browser"])
      + toggle(ctx, "extraFullUrl", "Show full URL", "Include the path, query, and fragment in the address bar")
      + row(ctx, "Browsing data", "Clear browsing history, site data, cache, and download history from the in-app browser", button(ctx, "clear-browsing", "Clear browsing data"))
      + row(ctx, "Browsing history", "View and manage pages visited in the built-in browser", button(ctx, "browsing-history", "Manage"))
      + select(ctx, "extraScreenshots", "Annotation screenshots", "Screenshots help ChatGPT better understand and address comments, but increase plan usage", ["Always include", "Ask each time", "Never include"])
      + `</div><h4 class="extra-group-title">Autofill and passwords</h4><div class="settings-group extra-group">`
      + row(ctx, "Password manager", "Add, delete, and edit saved passwords", button(ctx, "password-manager", "Manage"))
      + row(ctx, "Contact info", "Add, delete, and edit saved addresses, phone numbers, and email addresses", button(ctx, "contact-info", "Manage"))
      + `</div><h4 class="extra-group-title">Extensions</h4><div class="settings-group extra-group">`
      + row(ctx, "Extension manager", "Install, remove, and configure browser extensions", button(ctx, "extensions", "Manage"))
      + `</div><h4 class="extra-group-title">Downloads</h4><div class="settings-group extra-group">`
      + row(ctx, "Location", "System Downloads folder", button(ctx, "download-location", "Change"))
      + toggle(ctx, "extraAskDownload", "Ask where to save downloads", "Show a save dialog for downloads you start in the built-in browser")
      + row(ctx, "Download history", "View and manage files downloaded from the built-in browser", button(ctx, "download-history", "Manage"))
      + `</div><h4 class="extra-group-title">Browser permissions</h4><div class="settings-group extra-group">`
      + row(ctx, "Site settings", "Control camera and microphone permissions in the built-in browser", button(ctx, "site-settings", "Manage")) + `</div>`;
  }
  function render(section, ctx) {
    const pages = {
      appearance: ["Appearance", "Choose the colors and fonts you see in the app", appearance],
      "mini-pets": ["Mini & Pets", "Choose a pet to accompany you in the app", pets],
      browser: ["Browser", "Manage your Browser Use preferences and site access.", browser],
      "computer-use": ["Computer use", "Manage how ChatGPT uses other applications on your computer", context => `<h4 class="extra-group-title">Control</h4><div class="settings-group extra-group">${disabledIntegration(context, "Google Chrome", "chrome")}</div>`],
    };
    const page = pages[section];
    if (!page) return null;
    state(ctx);
    return `<section class="settings-section settings-extra-section extra-${section}" data-extra-page="${section}"><div class="settings-section-head"><h3>${page[0]}</h3><p>${page[1]}</p></div>${page[2](ctx)}<div data-extra-dialog-slot></div><p class="extra-local-status" role="status" aria-live="polite"></p></section>`;
  }
  function closeMenus(root, focus = false) {
    const menus = root.querySelectorAll("[data-extra-menu][aria-expanded=true]");
    for (const trigger of menus) {
      trigger.setAttribute("aria-expanded", "false");
      trigger.nextElementSibling.hidden = true;
      if (focus) trigger.focus({ preventScroll: true });
    }
    return menus.length > 0;
  }
  function status(root, message) {
    const target = root.querySelector(".extra-local-status");
    if (target) target.textContent = message;
  }
  function refresh(root, ctx, focusSelector) {
    const top = root.closest(".settings-content")?.scrollTop || 0;
    ctx.rerender();
    const next = document.querySelector(`[data-extra-page="${root.dataset.extraPage}"]`);
    if (next?.closest(".settings-content")) next.closest(".settings-content").scrollTop = top;
    next?.querySelector(focusSelector)?.focus({ preventScroll: true });
  }
  function openDialog(root, ctx, kind, opener) {
    const extra = state(ctx);
    extra.dialog = { kind, opener };
    const titles = { "create-pet": "Create a pet", "clear-browsing": "Clear browsing data", "import-browser": "Import browser data", "browsing-history": "Browsing history", "password-manager": "Password manager", "contact-info": "Contact info", extensions: "Extensions", "download-location": "Download location", "download-history": "Download history", "site-settings": "Site settings", "codex-themes": "Codex themes", "export-theme": "Export theme" };
    let content = `<p class="extra-dialog-note">Local design preview. No personal data is loaded and no operating-system settings are changed. This secondary state has not yet been matched to the installed app.</p>`;
    if (kind === "create-pet") content += '<label class="extra-dialog-label">Name<input type="text" name="petName" required maxlength="48" placeholder="My companion" autocomplete="off"></label>';
    if (kind === "clear-browsing") content += '<label class="extra-dialog-check"><input type="checkbox" checked> Browsing history</label><label class="extra-dialog-check"><input type="checkbox" checked> Cookies and site data</label><label class="extra-dialog-check"><input type="checkbox" checked> Cached images and files</label>';
    if (kind === "export-theme") content += `<pre>${ctx.esc(JSON.stringify({ theme: ctx.demo.values.extraTheme, background: ctx.demo.values.extraBackground, foreground: ctx.demo.values.extraForeground, font: ctx.demo.values.extraFont }, null, 2))}</pre>`;
    if (["password-manager", "contact-info", "browsing-history", "download-history", "extensions", "site-settings"].includes(kind)) content += '<div class="extra-dialog-empty">No items in this preview.</div>';
    const action = kind === "create-pet" ? "Create" : kind === "clear-browsing" ? "Clear data" : "Done";
    root.querySelector("[data-extra-dialog-slot]").innerHTML = `<dialog class="extra-dialog" aria-labelledby="extra-dialog-title"><form><header><h4 id="extra-dialog-title">${titles[kind] || "Preview"}</h4><button type="button" data-extra-dialog-close aria-label="Close">${ctx.icon("x")}</button></header>${content}<footer><button type="button" class="extra-button" data-extra-dialog-close>Cancel</button><button type="submit" class="extra-button extra-primary">${action}</button></footer></form></dialog>`;
    const dialog = root.querySelector(".extra-dialog");
    const close = () => { dialog.close(); dialog.remove(); extra.dialog = null; opener?.isConnected && opener.focus({ preventScroll: true }); };
    dialog.addEventListener("cancel", event => { event.preventDefault(); close(); });
    dialog.addEventListener("click", event => { if (event.target === dialog || event.target.closest("[data-extra-dialog-close]")) close(); });
    dialog.querySelector("form").addEventListener("submit", event => {
      event.preventDefault();
      if (kind === "create-pet") {
        const name = dialog.querySelector("input[name=petName]").value.trim();
        if (!name) return;
        const id = `custom-${extra.customPets.length + 1}`;
        extra.customPets.push([id, name, "Custom pet · local preview"]);
        ctx.demo.values.extraPet = id;
        close();
        refresh(root, ctx, '[data-extra-action="create-pet"]');
      } else {
        close();
        status(root, kind === "clear-browsing" ? "Preview data cleared. Real browsing data is unchanged." : "Preview closed. No personal data or settings were accessed.");
      }
    });
    dialog.showModal();
  }
  function consume(event) { event.preventDefault(); event.stopPropagation(); return true; }
  function handle(event, ctx) {
    const target = event.target?.closest ? event.target : event.target?.parentElement;
    if (!target) return false;
    const root = document.querySelector("[data-extra-page]");
    if (!root) return false;
    const activeMenu = root.querySelector("[data-extra-menu][aria-expanded=true]");
    if (event.type === "click" && !target.closest(".extra-menu-anchor")) closeMenus(root);
    if (event.type === "keydown" && activeMenu) {
      if (event.key === "Escape") { closeMenus(root, true); return consume(event); }
      if (["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) {
        const items = Array.from(activeMenu.nextElementSibling.querySelectorAll("button:not(:disabled)"));
        const index = items.indexOf(document.activeElement);
        const next = event.key === "Home" ? 0 : event.key === "End" ? items.length - 1 : (index + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
        items[next]?.focus();
        return consume(event);
      }
      if (event.key === "Tab") closeMenus(root);
    }
    if (!root.contains(target)) return false;
    const extra = state(ctx), values = ctx.demo.values;
    if (event.type === "input" && target.matches("[data-extra-range]")) {
      const key = target.dataset.extraRange;
      values[key] = Number(target.value);
      target.style.setProperty("--range-progress", target.value + "%");
      const output = root.querySelector(`[data-extra-output="${key}"]`);
      if (output) output.value = target.value;
      return true;
    }
    if (event.type === "change" && target.matches("[data-extra-number],[data-extra-color]")) {
      const key = target.dataset.extraNumber || target.dataset.extraColor;
      if (target.dataset.extraNumber) values[key] = Math.max(10, Math.min(24, Math.round(Number(target.value) || DEFAULTS[key])));
      else values[key] = target.value.toUpperCase();
      if (target.dataset.extraNumber) target.value = values[key];
      else {
        target.nextElementSibling.textContent = values[key];
        document.documentElement.style.setProperty(key === "extraBackground" ? "--panel" : "--text", values[key]);
      }
      return true;
    }
    if (event.type !== "click") return false;
    const trigger = target.closest("[data-extra-menu]");
    if (trigger) {
      const open = trigger.getAttribute("aria-expanded") !== "true";
      closeMenus(root);
      trigger.setAttribute("aria-expanded", String(open));
      trigger.nextElementSibling.hidden = !open;
      if (open) trigger.nextElementSibling.querySelector("button")?.focus();
      return consume(event);
    }
    const choice = target.closest("[data-extra-key][data-extra-value]");
    if (choice) {
      const key = choice.dataset.extraKey;
      values[key] = choice.dataset.extraValue;
      if (key === "extraColorMode") {
        document.documentElement.style.removeProperty("--panel");
        document.documentElement.style.removeProperty("--text");
        ctx.onColorMode?.(values[key]);
      }
      if (key === "extraFont") document.documentElement.style.setProperty("--font-ui", values[key] === "System" ? '"Segoe UI Variable Text", "Segoe UI", system-ui, sans-serif' : `"${values[key]}", sans-serif`);
      const selector = choice.closest(".extra-menu-anchor")?.querySelector("[data-extra-menu]")?.dataset.extraMenu;
      closeMenus(root);
      refresh(root, ctx, selector ? `[data-extra-menu="${selector}"]` : `[data-extra-key="${key}"][data-extra-value="${choice.dataset.extraValue}"]`);
      return consume(event);
    }
    const actionButton = target.closest("[data-extra-action]");
    if (!actionButton) return false;
    const action = actionButton.dataset.extraAction;
    if (action === "advanced") {
      extra.advanced = !extra.advanced;
      actionButton.setAttribute("aria-expanded", String(extra.advanced));
      actionButton.querySelector("use")?.setAttribute("href", `#i-chevron-${extra.advanced ? "down" : "right"}`);
      root.querySelector("#extra-advanced-content").hidden = !extra.advanced;
    } else if (action === "select-pet") {
      values.extraPet = actionButton.dataset.extraPet;
      refresh(root, ctx, '[data-extra-action="wake-mini"]');
    } else if (action === "wake-mini") {
      extra.awake = !extra.awake;
      refresh(root, ctx, '[data-extra-action="wake-mini"]');
    } else if (action === "refresh-pets") status(root, "Pet list refreshed. This is a local preview.");
    else if (action === "pet-folder") status(root, "The sample pet folder is not opened in this design preview.");
    else if (action === "copy-theme") status(root, "Theme JSON is available from Export theme. No clipboard access was requested.");
    else { closeMenus(root); openDialog(root, ctx, action, actionButton); }
    return consume(event);
  }
  window.CodexSettingsExtra = { render, handle };
})();
