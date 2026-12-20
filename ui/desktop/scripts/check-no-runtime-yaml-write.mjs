/**
 * Guard: the desktop UI must not write runtime YAML.
 *
 * Intent changes go through the in-process API. config.yaml is compiled
 * output. This scan fails if any ui/desktop/src file posts config.yaml,
 * calls apply with a YAML body, or writes a runtime config path.
 * POST /api/import/yaml (subscription YAML as a source) stays allowed.
 * Local YAML preview strings stay allowed until page PRs remove them.
 */
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const srcRoot = join(root, "src");

const RUNTIME_CONFIG_PATH =
  /(?:^|[^A-Za-z0-9_])(?:(?:[A-Za-z]:)?(?:[\\/][^\\/\s"'`]+)*[\\/])?config\.ya?ml(?:\.bak|\.check)?(?:$|[^A-Za-z0-9_])/i;

const WRITE_CALL =
  /\b(?:writeFileSync|writeFile|appendFileSync|appendFile|createWriteStream|writeTextFile|SaveConfig|saveConfig|putConfig|WriteConfig|createWritable)\s*\(/g;

const SAVE_PICKER = /\b(?:showSaveFilePicker|getFileHandle)\s*\(/g;

const HTTP_CALL = /\b(?:fetch|req|axios\.(?:post|put|patch)|XMLHttpRequest)\s*\(/g;

const YAML_CONTENT_TYPE = /(?:application|text)\/(?:x-)?ya?ml/i;

const YAML_BODY_KEY = /\b(?:yaml|yml|config_ya?ml|runtime_ya?ml|configYaml|runtimeYaml|fullYaml|compiledYaml)\b/;

const RAW_YAML_DOC = /(?:^|[\n"'`])\s*(?:mixed-port|allow-lan|proxies|proxy-groups|rules)\s*:/m;

const IMPORT_YAML_PATH = /\/api\/import\/yaml\b/;
const IMPORT_LOCAL_PATH = /\/api\/import\/local\b/;
const APPLY_PATH = /\/api\/apply(?:["'`?\s]|$)/;
const CONFIG_POST_PATH =
  /(?:\/api\/(?:runtime\/)?config(?:\.ya?ml)?\b|\/configs\b|\/api\/reload\b)/i;

function stripComments(source) {
  let out = "";
  let i = 0;
  const n = source.length;
  while (i < n) {
    const c = source[i];
    const next = source[i + 1];
    if (c === "'" || c === '"' || c === "`") {
      const quote = c;
      out += c;
      i += 1;
      while (i < n) {
        const ch = source[i];
        out += ch;
        if (ch === "\\") {
          if (i + 1 < n) {
            out += source[i + 1];
            i += 2;
            continue;
          }
        }
        i += 1;
        if (ch === quote) break;
      }
      continue;
    }
    if (c === "/" && next === "/") {
      out += "  ";
      i += 2;
      while (i < n && source[i] !== "\n") {
        out += " ";
        i += 1;
      }
      continue;
    }
    if (c === "/" && next === "*") {
      out += "  ";
      i += 2;
      while (i < n && !(source[i] === "*" && source[i + 1] === "/")) {
        out += source[i] === "\n" ? "\n" : " ";
        i += 1;
      }
      if (i < n) {
        out += "  ";
        i += 2;
      }
      continue;
    }
    out += c;
    i += 1;
  }
  return out;
}

function lineNumber(source, index) {
  let line = 1;
  for (let i = 0; i < index && i < source.length; i += 1) {
    if (source[i] === "\n") line += 1;
  }
  return line;
}

function extractCall(source, openParenIndex) {
  let i = openParenIndex;
  if (source[i] !== "(") return "";
  let depth = 0;
  const start = i;
  while (i < source.length) {
    const ch = source[i];
    if (ch === "'" || ch === '"' || ch === "`") {
      const quote = ch;
      i += 1;
      while (i < source.length) {
        if (source[i] === "\\") {
          i += 2;
          continue;
        }
        if (source[i] === quote) {
          i += 1;
          break;
        }
        i += 1;
      }
      continue;
    }
    if (ch === "(") depth += 1;
    if (ch === ")") {
      depth -= 1;
      if (depth === 0) return source.slice(start, i + 1);
    }
    i += 1;
  }
  return source.slice(start, Math.min(source.length, start + 800));
}

function assignedRuntimeConfigNames(source) {
  const names = new Set();
  const assign =
    /\b(?:const|let|var)?\s*([A-Za-z_$][\w$]*)\s*=\s*["'`][^"'`]*config\.ya?ml(?:\.bak|\.check)?["'`]/gi;
  let m;
  while ((m = assign.exec(source))) {
    names.add(m[1]);
  }
  return names;
}

function callWritesRuntimeConfig(callText, assignedNames) {
  if (RUNTIME_CONFIG_PATH.test(callText)) return true;
  for (const name of assignedNames) {
    const ident = new RegExp(`\\b${name}\\b`);
    if (ident.test(callText)) return true;
  }
  return false;
}

function isImportYamlCall(callText) {
  return IMPORT_YAML_PATH.test(callText);
}

function isImportLocalCall(callText) {
  return IMPORT_LOCAL_PATH.test(callText);
}

function isApplyCall(callText) {
  return APPLY_PATH.test(callText);
}

function isEmptyApplyBody(callText) {
  if (!/\bbody\s*:/.test(callText)) return true;
  if (/\bbody\s*:\s*(?:["'`]{\s*}["'`]|JSON\.stringify\(\s*\{\s*\}\s*\))/.test(callText)) {
    return true;
  }
  return false;
}

function bodyLooksLikeYaml(callText) {
  if (YAML_CONTENT_TYPE.test(callText)) return true;
  if (RAW_YAML_DOC.test(callText)) return true;
  const bodyMatch = callText.match(/\bbody\s*:\s*([^,}\n]+)/);
  if (!bodyMatch) return false;
  const body = bodyMatch[1].trim();
  if (/^(?:yaml|yml|fullYaml|configYaml|runtimeYaml|compiledYaml|payload)\b/.test(body)) {
    return true;
  }
  if (/JSON\.stringify\(\s*\{[^}]*\b(?:yaml|yml|config|payload)\b/.test(callText)) {
    return true;
  }
  return YAML_BODY_KEY.test(body);
}

function scanSource(fileLabel, source) {
  const findings = [];
  const stripped = stripComments(source);
  const assignedNames = assignedRuntimeConfigNames(stripped);

  function add(index, reason) {
    findings.push({
      file: fileLabel,
      line: lineNumber(source, index),
      reason,
    });
  }

  WRITE_CALL.lastIndex = 0;
  let m;
  while ((m = WRITE_CALL.exec(stripped))) {
    const call = extractCall(stripped, m.index + m[0].length - 1);
    if (callWritesRuntimeConfig(call, assignedNames)) {
      add(m.index, "writes a runtime config path");
    }
  }

  SAVE_PICKER.lastIndex = 0;
  while ((m = SAVE_PICKER.exec(stripped))) {
    const call = extractCall(stripped, m.index + m[0].length - 1);
    if (callWritesRuntimeConfig(call, assignedNames)) {
      add(m.index, "writes a runtime config path");
    }
  }

  const downloadAssign = /\.download\s*=\s*["'`][^"'`]*config\.ya?ml/gi;
  while ((m = downloadAssign.exec(stripped))) {
    add(m.index, "writes a runtime config path");
  }

  HTTP_CALL.lastIndex = 0;
  while ((m = HTTP_CALL.exec(stripped))) {
    const call = extractCall(stripped, m.index + m[0].length - 1);
    if (isImportYamlCall(call) || isImportLocalCall(call)) {
      continue;
    }
    if (RUNTIME_CONFIG_PATH.test(call) || CONFIG_POST_PATH.test(call)) {
      add(m.index, "posts config.yaml");
      continue;
    }
    if (isApplyCall(call)) {
      if (!isEmptyApplyBody(call) || bodyLooksLikeYaml(call)) {
        add(m.index, "calls apply with a YAML body");
      }
      continue;
    }
    if (YAML_CONTENT_TYPE.test(call) || (/\bmethod\s*:\s*["'`](?:POST|PUT|PATCH)/i.test(call) && bodyLooksLikeYaml(call))) {
      add(m.index, "posts config.yaml");
    }
  }

  const applyFn = /\bapi\.apply\s*\(([^)]*)\)/g;
  while ((m = applyFn.exec(stripped))) {
    if (m[1].trim() !== "") {
      add(m.index, "calls apply with a YAML body");
    }
  }

  const xhrOpen = /\.open\s*\(\s*["'`](?:POST|PUT|PATCH)["'`]\s*,\s*["'`][^"'`]*(?:config\.ya?ml|\/api\/apply|\/configs)\b/gi;
  while ((m = xhrOpen.exec(stripped))) {
    const snippet = stripped.slice(m.index, m.index + 240);
    if (IMPORT_YAML_PATH.test(snippet) || IMPORT_LOCAL_PATH.test(snippet)) continue;
    if (/\/api\/apply/.test(snippet)) add(m.index, "calls apply with a YAML body");
    else add(m.index, "posts config.yaml");
  }

  return findings;
}

function walk(dir, files = []) {
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    const st = statSync(full);
    if (st.isDirectory()) {
      walk(full, files);
      continue;
    }
    files.push(full);
  }
  return files;
}

function assertFixture(name, source, expectFail, expectReason) {
  const findings = scanSource(name, source);
  if (expectFail && findings.length === 0) {
    throw new Error(`reverse fixture ${name} should fail (${expectReason})`);
  }
  if (expectFail && expectReason && !findings.some((f) => f.reason === expectReason)) {
    throw new Error(
      `reverse fixture ${name} failed for ${findings.map((f) => f.reason).join(", ")}, want ${expectReason}`,
    );
  }
  if (!expectFail && findings.length > 0) {
    throw new Error(
      `allow fixture ${name} should pass, got ${findings.map((f) => `${f.reason} @${f.line}`).join("; ")}`,
    );
  }
}

function runSelfTests() {
  assertFixture(
    "apply-empty",
    `export const api = { apply: () => req("/api/apply", { method: "POST", body: "{}" }) };`,
    false,
  );
  assertFixture(
    "import-yaml",
    `req("/api/import/yaml", { method: "POST", body: JSON.stringify({ name, content }) });`,
    false,
  );
  assertFixture(
    "import-local-config-path",
    `req("/api/import/local", { method: "POST", body: JSON.stringify({ path: "C:\\\\clash\\\\config.yaml" }) });`,
    false,
  );
  assertFixture(
    "yaml-preview",
    `const yaml = buildFullYamlPreview(draft); await navigator.clipboard.writeText(yaml);`,
    false,
  );
  assertFixture(
    "ui-copy-mentions-config",
    `const hint = "apply 后写入 config.yaml；mixed 端口仍可用";`,
    false,
  );
  assertFixture(
    "apply-rules-fast",
    `req("/api/diagnostics/rules/apply", { method: "POST", body: JSON.stringify(body) });`,
    false,
  );
  assertFixture(
    "page-apply-call",
    `await api.apply();`,
    false,
  );
  assertFixture(
    "post-config-yaml",
    `await fetch("/config.yaml", { method: "POST", body: yaml });`,
    true,
    "posts config.yaml",
  );
  assertFixture(
    "post-runtime-config",
    `await req("/api/runtime/config.yaml", { method: "PUT", body: fullYaml });`,
    true,
    "posts config.yaml",
  );
  assertFixture(
    "apply-yaml-body",
    `await req("/api/apply", { method: "POST", body: fullYaml });`,
    true,
    "calls apply with a YAML body",
  );
  assertFixture(
    "apply-json-yaml-key",
    `await fetch("/api/apply", { method: "POST", body: JSON.stringify({ yaml: fullYaml }) });`,
    true,
    "calls apply with a YAML body",
  );
  assertFixture(
    "apply-with-arg",
    `await api.apply(fullYaml);`,
    true,
    "calls apply with a YAML body",
  );
  assertFixture(
    "write-runtime-config",
    `writeFileSync("runtime/config.yaml", yaml);`,
    true,
    "writes a runtime config path",
  );
  assertFixture(
    "write-config-bak",
    `const configPath = "config.yaml.bak"; fs.writeFile(configPath, yaml);`,
    true,
    "writes a runtime config path",
  );
}

function main() {
  runSelfTests();

  let files;
  try {
    files = walk(srcRoot);
  } catch (err) {
    console.error(`check-no-runtime-yaml-write: cannot read ${srcRoot}: ${err}`);
    process.exit(1);
  }
  if (files.length === 0) {
    console.error("check-no-runtime-yaml-write: no src files scanned");
    process.exit(1);
  }

  const findings = [];
  for (const file of files) {
    const buf = readFileSync(file);
    if (buf.includes(0)) continue;
    findings.push(...scanSource(relative(root, file).replaceAll("\\", "/"), buf.toString("utf8")));
  }

  if (findings.length > 0) {
    for (const f of findings) {
      console.error(`${f.file}:${f.line}: ${f.reason}`);
    }
    console.error(`check-no-runtime-yaml-write: ${findings.length} violation(s)`);
    process.exit(1);
  }
  console.log(`check-no-runtime-yaml-write: scanned ${files.length} src files, no runtime YAML writes`);
}

main();
