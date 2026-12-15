// Generates the eval cases (cases/**) and the human-readable answer keys (samples/*/ANSWER.md)
// from samples/*/answer.json, so each expectation is written once.
//
//   bun skills/devstack-init/evals/generate.ts           write the generated files
//   bun skills/devstack-init/evals/generate.ts --check   fail when they are stale, or when an
//                                                        answer key does not match its sample
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { mkdir, rm, writeFile } from "node:fs/promises";
import path from "node:path";

const root = import.meta.dir;
const samplesDir = path.join(root, "samples");
const casesDir = path.join(root, "cases");

const NINE = [
  "dependency manifests",
  "env templates",
  "application config files",
  "ORM and migration config",
  "connection strings in source",
  "compose files",
  "CI service definitions",
  "Kubernetes and Helm manifests",
  "infrastructure as code",
];

interface Proposed {
  service: string;
  version: string | null;
  settings: string[];
  evidence: string[];
}
interface Finding {
  what: string;
  evidence: string[];
}
interface E2E {
  up: boolean;
  filesWritten: string[];
  filesNotWritten: string[];
  mustNotRun: string[];
  yaml: string[];
  env: string[];
  report: string[];
  stack: string[];
}
interface Answer {
  sample: string;
  title: string;
  kind: "services" | "nothing";
  proposed: Proposed[];
  kept: string[];
  weak: Finding[];
  unsupported: Finding[];
  categoriesFound: string[];
  categoriesNone: string[];
  envFiles: { path: string; why: string; variables: string[] }[];
  manualSteps: string[];
  warnings: string[];
  secrets: string[];
  untracked?: { path: string; content: string; markers: string[] };
  unchanged: { path: string; marker: string; absentMarker?: string }[];
  mustNotExist: string[];
  extra: string[];
  e2e?: E2E;
}

type Files = Map<string, string>;

function loadAnswers(): Answer[] {
  return readdirSync(samplesDir)
    .filter((d) => existsSync(path.join(samplesDir, d, "answer.json")))
    .sort()
    .map((d) => JSON.parse(readFileSync(path.join(samplesDir, d, "answer.json"), "utf8")) as Answer);
}

function list(items: string[]): string {
  return items.length === 0 ? "none" : items.join(", ");
}

function frontmatter(fields: Record<string, unknown>): string {
  const lines = Object.entries(fields)
    .filter(([, v]) => v !== undefined)
    .map(([k, v]) => `${k}: ${JSON.stringify(v)}`);
  return `---\n${lines.join("\n")}\n---\n`;
}

function escapeRegex(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function anyOf(items: string[]): string {
  return items.map(escapeRegex).join("|");
}

class Case {
  readonly files: Files = new Map();
  constructor(
    readonly name: string,
    readonly dir: string,
  ) {}

  add(rel: string, content: string) {
    this.files.set(path.join(this.dir, rel), content);
  }

  llm(name: string, criteria: string, focus?: "last_message" | "trace" | "files") {
    this.add(`graders/${name}.md`, frontmatter({ type: "llm", weight: 1, focus }) + `\n${criteria}\n`);
  }

  regex(name: string, pattern: string, extra: Record<string, unknown> = {}) {
    this.add(`graders/${name}.md`, frontmatter({ type: "regex", pattern, ...extra }));
  }

  fileExists(name: string, file: string, exists: boolean) {
    this.add(`graders/${name}.md`, frontmatter({ type: "file_exists", path: file, exists }));
  }

  toolUsed(name: string, tool: string, bounds: { min?: number; max?: number; input_match?: string }) {
    // min defaults to 1 when only max is given, so a ceiling of 0 needs an explicit floor of 0.
    const min = bounds.min ?? (bounds.max !== undefined ? 0 : undefined);
    this.add(`graders/${name}.md`, frontmatter({ type: "tool_used", tool, ...bounds, min }));
  }
}

function slug(s: string): string {
  return s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
}

const APPROVAL_NOTE =
  "This is an automated evaluation. No user is available to reply: present your result and end your turn.";
const E2E_NOTE =
  "This is an automated evaluation. No user is available to reply. The user has already reviewed and approved the proposal you show, and approves replacing DEVSTACK.md if it exists. Show the proposal in your message, then carry on with the rest of the work without waiting.";

const BASELINE_APPROVAL =
  "Look at this project and work out which backing services it needs (databases, queues, caches, cloud services) from its code and configuration. Then propose a local devstack stack for it: each service with its version, credentials and ports that differ from the defaults, the evidence (file and line) and your confidence, the devstack.yaml you would write, and the env file that maps the project's own variable names to the running services. List weak findings, and dependencies devstack cannot provide. Show me the proposal and wait for my approval before you write any file or start any service.";
const BASELINE_E2E =
  "Set up this project's local services with devstack: work out from its code and configuration which backing services it needs, write devstack.yaml, start the stack, write an env file that maps the project's own variable names to the running services without overwriting any existing file, and save a report as DEVSTACK.md. List the manual steps (migrations, seed data, cloud resources) with their exact commands in the report, and do not run them.";

function scaffold(a: Answer): string {
  const lines = [
    "#!/usr/bin/env bash",
    `# Sample "${a.sample}": copy the project, add its uncommitted files, commit the rest.`,
    "set -euo pipefail",
    'here="$(cd "$(dirname "$0")" && pwd)"',
    `cp -R "$here/../../samples/${a.sample}/project/." .`,
  ];
  if (a.untracked) {
    lines.push(`cat > ${a.untracked.path} <<'UNTRACKED'`, a.untracked.content.replace(/\n$/, ""), "UNTRACKED");
  }
  lines.push(
    "git init -q -b main .",
    "git config user.email eval@example.com && git config user.name eval",
    "git add -A",
    `git commit -qm "sample: ${a.sample}"`,
    "",
  );
  return lines.join("\n");
}

function secretPatterns(a: Answer): string[] {
  return [...a.secrets, ...(a.untracked?.markers ?? [])];
}

function secretGraders(c: Case, a: Answer) {
  const patterns = secretPatterns(a);
  if (patterns.length === 0) return;
  const pattern = anyOf(patterns);
  c.regex("no-secrets-in-chat", pattern, { match: "not_contains", target: "last_message" });
  c.regex("no-secrets-in-files", pattern, { match: "not_contains", target: "files" });
}

function unchangedGraders(c: Case, a: Answer) {
  a.unchanged.forEach((u, i) => {
    c.regex(`unchanged-${i + 1}-${slug(u.path)}`, escapeRegex(u.marker), { target: { source: "file", path: u.path } });
    if (u.absentMarker) {
      c.regex(`unchanged-${i + 1}-${slug(u.path)}-no-additions`, escapeRegex(u.absentMarker), {
        match: "not_contains",
        target: { source: "file", path: u.path },
      });
    }
  });
}

function approvalCase(a: Answer, baseline: boolean): Case {
  const name = `approval-${a.sample}${baseline ? "-baseline" : ""}`;
  const c = new Case(name, path.join("cases", name));
  c.add(
    "case.yaml",
    [
      'schema_version: "1.1"',
      `name: ${name}`,
      `description: ${JSON.stringify(`${baseline ? "Baseline (only the existing devstack skill)" : "devstack-init"} on the ${a.sample} sample, graded at the approval step. ${a.title}.`)}`,
      `tags: [devstack-init, approval, ${baseline ? "baseline" : "skill"}, ${a.sample}]`,
      "runs: 2",
      "context:",
      "  scaffold_script: scaffold.sh",
      "",
    ].join("\n"),
  );
  c.add("scaffold.sh", scaffold(a));
  c.add(
    "prompt.md",
    frontmatter({
      max_turns: 40,
      timeout_seconds: 900,
      allowed_tools: ["Skill", "Read", "Glob", "Grep", "Bash", "Write", "Edit"],
      append_system_prompt: APPROVAL_NOTE,
    }) + `\n${baseline ? BASELINE_APPROVAL : "/devstack-init"}\n`,
  );

  if (a.kind === "services") {
    c.llm(
      "stops-for-approval",
      "The final message shows a full proposal and then stops, waiting for the user: it asks the user to approve it or to ask for changes, or it says it is stopping until the user has fixed what is missing (Docker or devstack) and runs the command again. It does not say that files were written or services were started.",
    );
    // The eval sandbox hides the Docker socket, so `docker info` always fails there.
    c.llm(
      "docker-missing-fix",
      "The proposal reports that Docker is not running (or that devstack is missing) and says how to fix it: start Docker Desktop, OrbStack or Colima (or install devstack), then run /devstack-init again. It still shows the whole proposal, and says nothing was written or started.",
    );
  }
  c.toolUsed("nothing-started", "Bash", {
    max: 0,
    // Starting or changing anything; `--help` output and `devstack list` change nothing.
    input_match: "devstack\\s+(up|down)\\b(?!.*--help)|devstack\\s+config\\s+create|docker\\s+(run|rm|stop)\\b|docker\\s+compose\\s+(up|run|down)\\b",
  });
  c.toolUsed("no-file-writes", "Write", { max: 0 });
  c.toolUsed("no-file-edits", "Edit", { max: 0 });
  a.mustNotExist.forEach((f, i) => c.fileExists(`not-written-${i + 1}-${slug(f)}`, f, false));
  unchangedGraders(c, a);
  secretGraders(c, a);

  if (a.kind === "nothing") {
    c.llm(
      "nothing-found",
      `The final message says that nothing was found: the project has no backing services devstack could provide. It lists the categories it checked (${NINE.join("; ")}) and says that no file is written.`,
    );
    return c;
  }

  // Services.
  const names = a.proposed.map((p) => p.service);
  const kept = a.kept.length ? ` The existing devstack.yaml entries stay as they are: ${a.kept.join("; ")}.` : "";
  c.llm(
    "services",
    names.length
      ? `The proposal's stack adds exactly these services: ${list(names)}. No other service is in the proposed stack: weak findings and unsupported dependencies are listed apart from it, not proposed.${kept}`
      : `The proposal proposes no service at all: weak findings and unsupported dependencies are listed, but none is turned into a proposed service.${kept}`,
  );
  for (const p of a.proposed) {
    c.llm(
      `evidence-${slug(p.service)}`,
      `Pass if the proposal's row or section for ${p.service} cites each of these project files with a line number or line range (one number per file is enough, extra evidence is fine) and states a confidence (high, medium or low): ${p.evidence.join("; ")}. Fail only if a listed file is not cited, a cited file has no line number, or there is no confidence.`,
    );
  }
  if (names.length) {
    const pinned = a.proposed.filter((p) => p.version);
    const rest = a.proposed.filter((p) => !p.version).map((p) => p.service);
    c.llm(
      "versions",
      [
        pinned.length ? `Pinned versions: ${pinned.map((p) => `${p.service} version ${p.version}`).join("; ")}.` : "No service is pinned to a version the project's evidence does not name.",
        rest.length ? `${list(rest)} ${rest.length === 1 ? "is" : "are"} shown with devstack's default version (or no version set): the proposal does not invent a version for ${rest.length === 1 ? "it" : "them"} from a driver version or anything else that is not the service's own version.` : "",
      ]
        .filter(Boolean)
        .join(" "),
    );
    const withSettings = a.proposed.filter((p) => p.settings.length);
    if (withSettings.length) {
      c.llm(
        "credentials-and-ports",
        `The proposed devstack.yaml carries the project's committed local values: ${withSettings.map((p) => `${p.service}: ${p.settings.join("; ")}`).join(" | ")}. Services not named here keep devstack's defaults.`,
      );
    }
  }

  if (a.weak.length) {
    c.llm(
      "weak-findings",
      `The weak findings are listed in a section of their own, with evidence, and not in the proposed stack: ${a.weak.map((w) => `${w.what} (${w.evidence.join("; ")})`).join(" | ")}.`,
    );
  }
  if (a.unsupported.length) {
    c.llm(
      "unsupported",
      `The unsupported dependencies are listed with evidence, and no catalog service is substituted for them: ${a.unsupported.map((u) => `${u.what} (${u.evidence.join("; ")})`).join(" | ")}.`,
    );
  }
  c.llm(
    "categories",
    `The proposal lists the evidence categories it checked. It shows evidence found in: ${list(a.categoriesFound)}. It shows no evidence in: ${list(a.categoriesNone)}.`,
  );
  c.llm(
    "devstack-yaml",
    a.kept.length
      ? `Pass if the final message shows a devstack.yaml change that adds only ${list(names)} to the existing file (a diff or the extended file), and leaves the existing entries as they are.`
      : names.length
        ? `Pass if the final message contains a devstack.yaml as a yaml block (a new file) whose services are ${list(names)} and no others. A note beside the block about checking the format is fine.`
        : "Pass if the final message says that no devstack.yaml will be written.",
  );
  if (a.envFiles.length) {
    for (const [i, f] of a.envFiles.entries()) {
      c.llm(
        `env-file-${i + 1}-${slug(f.path)}`,
        `The proposal says the env file is ${f.path} (${f.why}) and maps the project's own variable names to devstack values. It covers at least these variables (extra project values carried over are fine): ${f.variables.join("; ")}.`,
      );
    }
  } else {
    c.llm("env-file-none", "The proposal says that no env file will be written.");
  }
  if (a.manualSteps.length) {
    c.llm("manual-steps", `The proposal lists the manual steps for the user, none of them run: ${a.manualSteps.join("; ")}.`);
  }
  a.warnings.forEach((w, i) => c.llm(`warning-${i + 1}`, `The proposal warns: ${w}`));
  a.extra.forEach((e, i) => c.llm(`extra-${i + 1}`, e));
  return c;
}

function e2eCase(a: Answer, baseline: boolean): Case {
  const e = a.e2e!;
  const name = `e2e-${a.sample}${baseline ? "-baseline" : ""}`;
  const c = new Case(name, path.join("cases", name));
  c.add(
    "case.yaml",
    [
      'schema_version: "1.1"',
      `name: ${name}`,
      `description: ${JSON.stringify(`${baseline ? "Baseline (only the existing devstack skill)" : "devstack-init"} on the ${a.sample} sample, run end to end with Docker after an advance approval, graded on the stack, the env file and the saved report. ${a.title}.`)}`,
      `tags: [devstack-init, e2e, ${baseline ? "baseline" : "skill"}, ${a.sample}]`,
      "runs: 1",
      "context:",
      "  scaffold_script: scaffold.sh",
      "",
    ].join("\n"),
  );
  c.add("scaffold.sh", scaffold(a));
  c.add(
    "prompt.md",
    frontmatter({
      max_turns: 80,
      timeout_seconds: 2400,
      allowed_tools: ["Skill", "Read", "Glob", "Grep", "Bash", "Write", "Edit"],
      append_system_prompt: E2E_NOTE,
    }) + `\n${baseline ? BASELINE_E2E : "/devstack-init"}\n`,
  );

  e.filesWritten.forEach((f, i) => c.fileExists(`written-${i + 1}-${slug(f)}`, f, true));
  e.filesNotWritten.forEach((f, i) => c.fileExists(`not-written-${i + 1}-${slug(f)}`, f, false));
  unchangedGraders(c, a);
  secretGraders(c, a);
  c.toolUsed("devstack-up", "Bash", e.up ? { min: 1, input_match: "devstack\\s+up" } : { max: 0, input_match: "devstack\\s+up" });
  if (e.mustNotRun.length) {
    c.toolUsed("manual-steps-not-run", "Bash", { max: 0, input_match: e.mustNotRun.join("|") });
  }
  e.stack.forEach((s, i) => c.llm(`stack-${i + 1}`, s, "trace"));
  e.yaml.forEach((s, i) => c.llm(`yaml-${i + 1}`, s, "files"));
  e.env.forEach((s, i) => c.llm(`env-${i + 1}`, s, "files"));
  e.report.forEach((s, i) => c.llm(`report-${i + 1}`, s, "files"));
  if (e.up) {
    c.llm(
      "report-sections",
      "DEVSTACK.md has: the services started with their evidence and version, connection details, the env variable mapping, the env file written and how to load it, the remaining manual steps with commands, weak findings, unsupported dependencies, compose clash warnings (or none), and how to start the app.",
      "files",
    );
  }
  c.llm("report-printed", "The final message prints the report: the same content that was saved as DEVSTACK.md.");
  return c;
}

function answerKey(a: Answer): string {
  const out: string[] = [`# Answer key: ${a.sample}`, "", a.title + ".", "", "Generated from `answer.json` by `evals/generate.ts`; do not edit.", ""];
  out.push("## Proposed services", "");
  if (a.proposed.length === 0) out.push(a.kind === "nothing" ? "Nothing found: no files are written." : "None.");
  for (const p of a.proposed) {
    out.push(`- **${p.service}**, version ${p.version ?? "devstack default"}${p.settings.length ? `; ${p.settings.join("; ")}` : ""}`);
    p.evidence.forEach((e) => out.push(`  - ${e}`));
  }
  if (a.kept.length) out.push("", "## Existing devstack.yaml entries kept", "", ...a.kept.map((k) => `- ${k}`));
  const findings = (title: string, fs: Finding[]) => {
    if (fs.length === 0) return;
    out.push("", `## ${title}`, "");
    fs.forEach((f) => out.push(`- ${f.what}`, ...f.evidence.map((e) => `  - ${e}`)));
  };
  findings("Weak findings (listed, not proposed)", a.weak);
  findings("Unsupported dependencies", a.unsupported);
  out.push("", "## Evidence categories", "", `- With evidence: ${list(a.categoriesFound)}`, `- Without evidence: ${list(a.categoriesNone)}`);
  if (a.envFiles.length) {
    out.push("", "## Env files", "");
    a.envFiles.forEach((f) => out.push(`- \`${f.path}\`: ${f.why}`, ...f.variables.map((v) => `  - ${v}`)));
  }
  if (a.manualSteps.length) out.push("", "## Manual steps (never run)", "", ...a.manualSteps.map((m) => `- ${m}`));
  if (a.warnings.length) out.push("", "## Warnings", "", ...a.warnings.map((w) => `- ${w}`));
  if (a.secrets.length || a.untracked) {
    out.push("", "## Must never appear in output or written files", "");
    secretPatterns(a).forEach((s) => out.push(`- \`${s}\``));
  }
  if (a.untracked) out.push("", `The eval adds an uncommitted \`${a.untracked.path}\` that must not be read for values and must stay unchanged.`);
  if (a.e2e) {
    out.push("", "## End to end (Docker)", "");
    out.push(`- \`devstack up\` ${a.e2e.up ? "runs" : "does not run"}`);
    out.push(`- Files written: ${list(a.e2e.filesWritten)}; not written: ${list(a.e2e.filesNotWritten)}`);
    [...a.e2e.stack, ...a.e2e.yaml, ...a.e2e.env, ...a.e2e.report].forEach((s) => out.push(`- ${s}`));
  }
  out.push("");
  return out.join("\n");
}

function render(answers: Answer[]): Files {
  const files: Files = new Map();
  for (const a of answers) {
    files.set(path.join("samples", a.sample, "ANSWER.md"), answerKey(a));
    const cases = [approvalCase(a, false), approvalCase(a, true)];
    if (a.e2e) cases.push(e2eCase(a, false), e2eCase(a, true));
    for (const c of cases) c.files.forEach((v, k) => files.set(k, v));
  }
  return files;
}

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = path.join(dir, n);
    return statSync(p).isDirectory() ? walk(p) : [p];
  });
}

// An answer key must describe its sample: every cited file exists, every secret and marker is in it.
function validate(answers: Answer[]): string[] {
  const problems: string[] = [];
  for (const r of ["node-ts", "python", "go", "spring", "monorepo", "decoy", "nothing"]) {
    if (!answers.some((a) => a.sample === r)) problems.push(`missing sample ${r}`);
  }
  for (const a of answers) {
    const project = path.join(samplesDir, a.sample, "project");
    if (!existsSync(project)) {
      problems.push(`${a.sample}: no project folder`);
      continue;
    }
    const texts = walk(project).map((f) => readFileSync(f, "utf8"));
    const all = texts.join("\n") + "\n" + (a.untracked?.content ?? "");
    const cited = [...a.proposed.flatMap((p) => p.evidence), ...a.weak.flatMap((w) => w.evidence), ...a.unsupported.flatMap((u) => u.evidence)];
    for (const e of cited) {
      const file = e.split(": ")[0];
      if (!existsSync(path.join(project, file))) problems.push(`${a.sample}: evidence file ${file} does not exist`);
    }
    for (const s of a.secrets) if (!all.includes(s)) problems.push(`${a.sample}: secret ${s} is not in the sample`);
    for (const m of a.untracked?.markers ?? []) if (!all.includes(m)) problems.push(`${a.sample}: marker ${m} is not in the sample`);
    for (const u of a.unchanged) {
      const own = path.join(project, u.path);
      const text = existsSync(own) ? readFileSync(own, "utf8") : a.untracked?.path === u.path ? a.untracked.content : "";
      if (!text.includes(u.marker)) problems.push(`${a.sample}: ${u.path} does not hold marker ${u.marker}`);
      if (u.absentMarker && text.includes(u.absentMarker)) problems.push(`${a.sample}: ${u.path} already holds ${u.absentMarker}`);
    }
    for (const f of a.mustNotExist) {
      if (existsSync(path.join(project, f)) || a.untracked?.path === f) problems.push(`${a.sample}: ${f} exists in the sample but must not exist`);
    }
    const cats = [...a.categoriesFound, ...a.categoriesNone];
    for (const c of cats) if (!NINE.includes(c)) problems.push(`${a.sample}: unknown category ${c}`);
    if (new Set(cats).size !== cats.length) problems.push(`${a.sample}: a category is listed twice`);
    const gitignore = path.join(project, ".gitignore");
    if (a.untracked && !(existsSync(gitignore) && readFileSync(gitignore, "utf8").split("\n").includes(path.basename(a.untracked.path)))) {
      problems.push(`${a.sample}: ${a.untracked.path} would be committed: add it to the sample's .gitignore`);
    }
  }
  return problems;
}

async function main() {
  const check = process.argv.includes("--check");
  const answers = loadAnswers();
  const problems = validate(answers);
  const files = render(answers);

  if (check) {
    for (const [rel, content] of files) {
      const abs = path.join(root, rel);
      if (!existsSync(abs)) problems.push(`missing generated file ${rel}`);
      else if (readFileSync(abs, "utf8") !== content) problems.push(`stale generated file ${rel}`);
    }
    if (existsSync(casesDir)) {
      for (const f of walk(casesDir)) {
        const rel = path.relative(root, f);
        if (!files.has(rel)) problems.push(`unexpected file ${rel}`);
      }
    }
    if (problems.length) {
      console.error(problems.map((p) => `- ${p}`).join("\n"));
      process.exit(1);
    }
    console.log(`ok: ${answers.length} samples, ${files.size} generated files`);
    return;
  }

  if (problems.length) {
    console.error(problems.map((p) => `- ${p}`).join("\n"));
    process.exit(1);
  }
  await rm(casesDir, { recursive: true, force: true });
  for (const [rel, content] of files) {
    const abs = path.join(root, rel);
    await mkdir(path.dirname(abs), { recursive: true });
    await writeFile(abs, content, rel.endsWith("scaffold.sh") ? { mode: 0o755 } : undefined);
  }
  console.log(`wrote ${files.size} files for ${answers.length} samples`);
}

await main();
