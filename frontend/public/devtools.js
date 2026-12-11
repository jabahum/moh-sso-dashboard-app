/* global document, Event, localStorage, URL, window */
// Developer tools: load chosen modules from another URL, such as a developer's
// machine, inside a deployed portal. OpenMRS's dev tools work the same way.
//
// Off unless the runtime config sets `devtools: true` (FRONTEND_DEVTOOLS=true),
// so production loads nothing. When it is on:
// - overrides saved by import-map-overrides (localStorage keys
//   "import-map-override:<specifier>") become an import map placed before the
//   portal's own, and the browser lets the first map win for each specifier;
// - the import-map-overrides panel loads after the page, and its button shows
//   once a developer runs localStorage.setItem("devtools", "true").
//
// This script must stay a classic script, loaded after config.js and before
// the import map.
(function () {
  if (!window.__APP_CONFIG__ || window.__APP_CONFIG__.devtools !== true) return;
  var current = document.currentScript;
  var prefix = "import-map-override:";
  var overrides = {};
  try {
    var disabled = JSON.parse(localStorage.getItem("import-map-overrides-disabled") || "[]");
    for (var i = 0; i < localStorage.length; i++) {
      var key = localStorage.key(i);
      if (key && key.indexOf(prefix) === 0) {
        var specifier = key.slice(prefix.length);
        if (disabled.indexOf(specifier) === -1) overrides[specifier] = localStorage.getItem(key);
      }
    }
  } catch (error) {
    window.console.warn("Portal devtools: overrides could not be read", error);
  }

  // The panel must not add a map of its own: one after the portal's map has no effect.
  var meta = document.createElement("meta");
  meta.name = "importmap-type";
  meta.content = "importmap";
  meta.setAttribute("use-injector", "");
  document.head.appendChild(meta);

  var names = Object.keys(overrides);
  if (names.length > 0) {
    var map = document.createElement("script");
    map.type = "importmap";
    map.id = "import-map-overrides";
    map.setAttribute("data-is-importmap-override", "");
    map.textContent = JSON.stringify({ imports: overrides });
    current.insertAdjacentElement("afterend", map);
    window.console.info("Portal devtools: overriding " + names.join(", "));
  }

  // Feature flags (registerFeatureFlag in @moh-sso/config): this browser's
  // overrides, from the console. The names match @moh-sso/config.
  var flagPrefix = "moh-sso:feature:";
  var flagEvent = "moh-sso:feature-flags";
  function setFlag(name, value) {
    if (value === null) localStorage.removeItem(flagPrefix + name);
    else localStorage.setItem(flagPrefix + name, value ? "on" : "off");
    window.dispatchEvent(new Event(flagEvent));
  }
  window.portalFeatures = {
    /** Prints every known flag and where its value comes from. */
    list: function () {
      var registry = window[Symbol.for("@moh-sso/config/feature-flags")];
      var deployed = window.__APP_CONFIG__.features || {};
      var names = Object.keys(deployed);
      if (registry)
        registry.forEach(function (_value, name) {
          names.push(name);
        });
      var rows = {};
      names.sort().forEach(function (name) {
        var flag = registry && registry.get(name);
        var override = localStorage.getItem(flagPrefix + name);
        rows[name] = {
          label: flag ? flag.label : "(not registered)",
          override: override || "",
          deployment: name in deployed ? deployed[name] : "",
          default: flag ? flag.defaultEnabled === true : "",
        };
      });
      window.console.table(rows);
    },
    /** Turns a flag on or off in this browser. */
    set: function (name, enabled) {
      setFlag(name, enabled !== false);
    },
    /** Clears this browser's override of a flag. */
    reset: function (name) {
      setFlag(name, null);
    },
  };

  var panelUrl = new URL("devtools/import-map-overrides.js", current.src).href;
  window.addEventListener("DOMContentLoaded", function () {
    var script = document.createElement("script");
    script.src = panelUrl;
    script.onload = function () {
      var panel = document.createElement("import-map-overrides-full");
      panel.setAttribute("trigger-position", "bottom-left");
      panel.setAttribute("show-when-local-storage", "devtools");
      document.body.appendChild(panel);
    };
    document.head.appendChild(script);
  });
})();
