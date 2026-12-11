/**
 * Module configuration, after OpenMRS's esm-config: a module declares the
 * settings it reads, with types and defaults, and each deployment sets values in
 * portal-config.json without a rebuild.
 *
 *   const reportsConfig = defineConfigSchema("@partner/reports", {
 *     pageSize: { _type: Type.Number, _default: 25, _validators: [validators.range(5, 200)] },
 *     export: {
 *       formats: { _type: Type.Array, _elements: { _type: Type.String }, _default: ["csv"] },
 *     },
 *   });
 *   reportsConfig.get().pageSize; // number
 *   // In React: const config = useModuleConfig(reportsConfig); (@moh-sso/microfrontend)
 *
 * A value comes from, in order of precedence:
 * 1. this browser's override (only while the deployment has developer tools on);
 * 2. the deployment: portal-config.json `modules["@partner/reports"].config`;
 * 3. the schema's `_default`.
 * A value with the wrong type, or that fails a validator, is ignored in favour of
 * the next source, and reported by getConfigProblems() and in the console. So is
 * a key the schema doesn't declare.
 *
 * The registry is shared by every copy of this package on the page.
 */

export const Type = {
  String: "String",
  Number: "Number",
  Boolean: "Boolean",
  Array: "Array",
  Object: "Object",
} as const;
export type ConfigType = (typeof Type)[keyof typeof Type];

/** Returns a problem description, or undefined when the value is fine. */
export type ConfigValidator = (value: unknown) => string | undefined;

/** The type and checks of one value: an array's elements, or (with a default) a field. */
export type ConfigElement = {
  _type: ConfigType;
  /** For Type.Array: the type of each element. */
  _elements?: ConfigElement;
  _validators?: readonly ConfigValidator[];
};

export type ConfigField = ConfigElement & {
  _default: unknown;
  _description?: string;
};

/** Fields, or groups of fields, by key. Keys must not start with `_`. */
export type ConfigSchema = { readonly [key: string]: ConfigField | ConfigSchema };

type FieldValue<F> = F extends { _type: "String" }
  ? string
  : F extends { _type: "Number" }
    ? number
    : F extends { _type: "Boolean" }
      ? boolean
      : F extends { _type: "Array"; _elements: infer E }
        ? FieldValue<E>[]
        : F extends { _type: "Array" }
          ? unknown[]
          : F extends { _type: "Object" }
            ? Record<string, unknown>
            : never;

/** The values a schema describes, typed from it. */
export type ConfigValues<S> = {
  [K in keyof S]: S[K] extends { _type: ConfigType } ? FieldValue<S[K]> : ConfigValues<S[K]>;
};

export type ConfigSource = "override" | "deployment" | "default";

export type ConfigProblem = { module: string; path: string; message: string };

export type ModuleConfig<S extends ConfigSchema> = {
  moduleName: string;
  schema: S;
  /** The module's current values. */
  get(): ConfigValues<S>;
};

/** One setting, for tools that list them. */
export type ConfigEntry = {
  path: string;
  type: ConfigType;
  description?: string;
  default: unknown;
  value: unknown;
  source: ConfigSource;
};

/** Dispatched on window whenever a schema is defined or an override changes. */
export const MODULE_CONFIG_CHANGE_EVENT = "moh-sso:module-config";
/** localStorage key prefix for this browser's overrides: a JSON object per module. */
export const MODULE_CONFIG_OVERRIDE_PREFIX = "moh-sso:config:";

export const validators = {
  oneOf:
    (values: readonly unknown[]): ConfigValidator =>
    (value) =>
      values.includes(value)
        ? undefined
        : `must be one of ${values.map((v) => JSON.stringify(v)).join(", ")}`,
  range:
    (min: number, max: number): ConfigValidator =>
    (value) =>
      typeof value === "number" && value >= min && value <= max
        ? undefined
        : `must be between ${min} and ${max}`,
  isUrl: (): ConfigValidator => (value) => {
    if (typeof value !== "string") return "must be a URL";
    if (value.startsWith("/")) return undefined;
    try {
      const url = new URL(value);
      return url.protocol === "https:" || url.protocol === "http:"
        ? undefined
        : "must be an http(s) URL";
    } catch {
      return "must be a URL, or a path starting with /";
    }
  },
  matches:
    (pattern: RegExp, description: string): ConfigValidator =>
    (value) =>
      typeof value === "string" && pattern.test(value) ? undefined : `must be ${description}`,
};

const REGISTRY_KEY = Symbol.for("@moh-sso/config/module-config");
type Registry = { schemas: Map<string, ConfigSchema>; warned: Set<string> };

type RuntimeConfig = {
  devtools?: boolean;
  portal?: { modules?: Record<string, { config?: unknown } | undefined> };
};

function browser(): (Window & { __APP_CONFIG__?: RuntimeConfig }) | undefined {
  return typeof window === "undefined" ? undefined : window;
}

function registry(): Registry {
  const holder = globalThis as typeof globalThis & { [REGISTRY_KEY]?: Registry };
  holder[REGISTRY_KEY] ??= { schemas: new Map(), warned: new Set() };
  return holder[REGISTRY_KEY];
}

function notify() {
  const page = browser();
  if (page && typeof page.dispatchEvent === "function")
    page.dispatchEvent(new Event(MODULE_CONFIG_CHANGE_EVENT));
}

const isPlainObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

const isField = (value: unknown): value is ConfigField => isPlainObject(value) && "_type" in value;

function overridesAllowed(): boolean {
  return browser()?.__APP_CONFIG__?.devtools === true;
}

function deploymentValues(moduleName: string): Record<string, unknown> {
  const config = browser()?.__APP_CONFIG__?.portal?.modules?.[moduleName]?.config;
  return isPlainObject(config) ? config : {};
}

function overrideValues(moduleName: string): Record<string, unknown> {
  if (!overridesAllowed()) return {};
  try {
    const raw = browser()?.localStorage?.getItem(MODULE_CONFIG_OVERRIDE_PREFIX + moduleName);
    const parsed: unknown = raw ? JSON.parse(raw) : {};
    return isPlainObject(parsed) ? parsed : {};
  } catch {
    return {};
  }
}

function typeProblem(field: ConfigElement, value: unknown): string | undefined {
  switch (field._type) {
    case "String":
      return typeof value === "string" ? undefined : "must be a string";
    case "Number":
      return typeof value === "number" && Number.isFinite(value) ? undefined : "must be a number";
    case "Boolean":
      return typeof value === "boolean" ? undefined : "must be true or false";
    case "Object":
      return isPlainObject(value) ? undefined : "must be an object";
    case "Array": {
      if (!Array.isArray(value)) return "must be an array";
      const elements = field._elements;
      if (!elements) return undefined;
      for (const [index, element] of value.entries()) {
        const problem = fieldProblem(elements, element);
        if (problem) return `item ${index} ${problem}`;
      }
      return undefined;
    }
  }
}

function fieldProblem(field: ConfigElement, value: unknown): string | undefined {
  const problem = typeProblem(field, value);
  if (problem) return problem;
  for (const validator of field._validators ?? []) {
    const message = validator(value);
    if (message) return message;
  }
  return undefined;
}

function checkSchema(schema: ConfigSchema, path: string) {
  for (const [key, entry] of Object.entries(schema)) {
    const at = path ? `${path}.${key}` : key;
    if (key.startsWith("_")) throw new Error(`Config key "${at}" must not start with _.`);
    if (isField(entry)) {
      if (!Object.values(Type).includes(entry._type))
        throw new Error(`Config "${at}" has unknown _type ${String(entry._type)}.`);
      const problem = fieldProblem(entry, entry._default);
      if (problem) throw new Error(`Config "${at}": _default ${problem}.`);
    } else if (isPlainObject(entry)) {
      checkSchema(entry as ConfigSchema, at);
    } else {
      throw new Error(`Config "${at}" must be a field ({ _type, _default }) or a group of fields.`);
    }
  }
}

type Resolved = {
  values: Record<string, unknown>;
  entries: ConfigEntry[];
  problems: ConfigProblem[];
};

function resolveModule(moduleName: string, schema: ConfigSchema): Resolved {
  const entries: ConfigEntry[] = [];
  const problems: ConfigProblem[] = [];
  const sources: [ConfigSource, Record<string, unknown>][] = [
    ["override", overrideValues(moduleName)],
    ["deployment", deploymentValues(moduleName)],
  ];

  const walk = (group: ConfigSchema, layers: [ConfigSource, unknown][], path: string) => {
    const values: Record<string, unknown> = {};
    for (const [source, layer] of layers) {
      if (!isPlainObject(layer)) continue;
      for (const key of Object.keys(layer)) {
        if (!(key in group)) {
          problems.push({
            module: moduleName,
            path: path ? `${path}.${key}` : key,
            message: `is not a setting of ${moduleName}${source === "override" ? " (browser override)" : ""}`,
          });
        }
      }
    }
    for (const [key, entry] of Object.entries(group)) {
      const at = path ? `${path}.${key}` : key;
      const below = layers.map(([source, layer]): [ConfigSource, unknown] => [
        source,
        isPlainObject(layer) ? layer[key] : undefined,
      ]);
      if (!isField(entry)) {
        values[key] = walk(entry as ConfigSchema, below, at);
        continue;
      }
      let chosen: { value: unknown; source: ConfigSource } = {
        value: entry._default,
        source: "default",
      };
      for (const [source, value] of below) {
        if (value === undefined) continue;
        const problem = fieldProblem(entry, value);
        if (problem) {
          problems.push({
            module: moduleName,
            path: at,
            message: `${problem}${source === "override" ? " (browser override)" : ""}; using the next source`,
          });
          continue;
        }
        chosen = { value, source };
        break;
      }
      values[key] = chosen.value;
      entries.push({
        path: at,
        type: entry._type,
        description: entry._description,
        default: entry._default,
        value: chosen.value,
        source: chosen.source,
      });
    }
    return values;
  };

  const values = walk(schema, sources, "");
  return { values, entries, problems };
}

function warnOnce(problems: ConfigProblem[]) {
  const { warned } = registry();
  for (const problem of problems) {
    const key = `${problem.module} ${problem.path} ${problem.message}`;
    if (warned.has(key)) continue;
    warned.add(key);
    console.warn(`[module config] ${problem.module}: ${problem.path} ${problem.message}`);
  }
}

/** Declares a module's settings. Defining the same module again replaces its schema. */
export function defineConfigSchema<const S extends ConfigSchema>(
  moduleName: string,
  schema: S,
): ModuleConfig<S> {
  checkSchema(schema, "");
  registry().schemas.set(moduleName, schema);
  installConsoleHelper();
  notify();
  return {
    moduleName,
    schema,
    get: () => getConfig(moduleName) as ConfigValues<S>,
  };
}

/** A module's current values; throws if it has no schema. */
export function getConfig(moduleName: string): Record<string, unknown> {
  const schema = registry().schemas.get(moduleName);
  if (!schema)
    throw new Error(`${moduleName} has no config schema; call defineConfigSchema first.`);
  const { values, problems } = resolveModule(moduleName, schema);
  warnOnce(problems);
  return values;
}

/** Every module with a schema, with each setting's value and where it comes from. */
export function getConfigEntries(): { module: string; entries: ConfigEntry[] }[] {
  return [...registry().schemas]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([module, schema]) => ({ module, entries: resolveModule(module, schema).entries }));
}

/** Settings of the modules with a schema that were ignored: wrong type, failed a validator, or not declared. */
export function getConfigProblems(): ConfigProblem[] {
  return [...registry().schemas].flatMap(
    ([module, schema]) => resolveModule(module, schema).problems,
  );
}

/**
 * Sets (or with null clears) this browser's override of one setting, by dotted
 * path. Works only while the deployment has developer tools on.
 */
export function setConfigOverride(moduleName: string, path: string, value: unknown): void {
  if (!overridesAllowed()) {
    throw new Error(
      "Config overrides need the deployment's developer tools (FRONTEND_DEVTOOLS=true).",
    );
  }
  const storage = browser()?.localStorage;
  if (!storage) return;
  const overrides = overrideValues(moduleName);
  const keys = path.split(".");
  let node: Record<string, unknown> = overrides;
  for (const key of keys.slice(0, -1)) {
    if (!isPlainObject(node[key])) node[key] = {};
    node = node[key] as Record<string, unknown>;
  }
  const last = keys[keys.length - 1];
  if (value === null) delete node[last];
  else node[last] = value;
  const storageKey = MODULE_CONFIG_OVERRIDE_PREFIX + moduleName;
  if (Object.keys(overrides).length) storage.setItem(storageKey, JSON.stringify(overrides));
  else storage.removeItem(storageKey);
  notify();
}

/**
 * With developer tools on, `portalConfig` in the browser console:
 * show(module?) prints settings and their sources, set(module, path, value) and
 * reset(module, path) change this browser's overrides, problems() lists ignored values.
 */
function installConsoleHelper() {
  const page = browser() as (Window & { portalConfig?: unknown }) | undefined;
  if (!page || !overridesAllowed() || page.portalConfig) return;
  page.portalConfig = {
    show(moduleName?: string) {
      for (const { module, entries } of getConfigEntries()) {
        if (moduleName && module !== moduleName) continue;
        console.log(module);
        console.table(
          Object.fromEntries(
            entries.map((entry) => [
              entry.path,
              { value: entry.value, source: entry.source, default: entry.default },
            ]),
          ),
        );
      }
    },
    set: (moduleName: string, path: string, value: unknown) =>
      setConfigOverride(moduleName, path, value),
    reset: (moduleName: string, path: string) => setConfigOverride(moduleName, path, null),
    problems: () => getConfigProblems(),
  };
}

/** Calls `listener` when schemas are defined or overrides change. Returns an unsubscribe function. */
export function onConfigChange(listener: () => void): () => void {
  const page = browser();
  if (!page || typeof page.addEventListener !== "function") return () => {};
  page.addEventListener(MODULE_CONFIG_CHANGE_EVENT, listener);
  const storage = (event: StorageEvent) => {
    if (event.key?.startsWith(MODULE_CONFIG_OVERRIDE_PREFIX)) listener();
  };
  page.addEventListener("storage", storage);
  return () => {
    page.removeEventListener(MODULE_CONFIG_CHANGE_EVENT, listener);
    page.removeEventListener("storage", storage);
  };
}
