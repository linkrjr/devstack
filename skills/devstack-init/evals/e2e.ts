// Runs the e2e cases (cases/e2e-*) with real Docker and grades them with the cases' own grader files.
//
// `claude plugin eval` cannot run these: its Bash sandbox hides the Docker socket and loopback
// TCP, so `devstack up` there always reports "docker is not running". This runner scaffolds the
// sample the same way, runs `claude -p` outside that sandbox, grades with the same grader types
// (regex, file_exists, tool_used, llm), and always runs `devstack down --volumes` afterwards.
//
//   bun skills/devstack-init/evals/e2e.ts                     all e2e cases
//   bun skills/devstack-init/evals/e2e.ts e2e-node-ts         one case
//   bun skills/devstack-init/evals/e2e.ts --keep e2e-decoy    keep the temp folder
import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

const evalsDir = import.meta.dir;
const repoSkills = path.resolve(evalsDir, "../..");
const casesDir = path.join(evalsDir, "cases");
const claudeBin = process.env.CLAUDE_BIN ?? "/opt/homebrew/bin/claude";
const judgeModel = process.env.JUDGE_MODEL ?? "sonnet";

const args = process.argv.slice(2);
const keep = args.includes("--keep");
const wanted = args.filter((a) => !a.startsWith("--"));

type Json = Record<string, unknown>;
interface Grader {
  name: string;
  type: string;
  weight: number;
  fm: Json;
  body: string;
}
interface Run {
  cwd: string;
  lastMessage: string;
  tools: { name: string; input: Json; output: string }[];
  trace: string;
  files: Map<string, string>;
}

function parseFrontmatter(text: string): { fm: Json; body: string } {
  const m = text.match(/^---\n([\s\S]*?)\n---\n?([\s\S]*)$/);
  if (!m) return { fm: {}, body: text };
  const fm: Json = {};
  for (const line of m[1].split("\n")) {
    const kv = line.match(/^([A-Za-z_]+): (.*)$/);
    if (kv) fm[kv[1]] = JSON.parse(kv[2]);
  }
  return { fm, body: m[2].trim() };
}

function loadGraders(dir: string): Grader[] {
  const gdir = path.join(dir, "graders");
  return readdirSync(gdir)
    .filter((f) => f.endsWith(".md"))
    .sort()
    .map((f) => {
      const { fm, body } = parseFrontmatter(readFileSync(path.join(gdir, f), "utf8"));
      return { name: f.replace(/\.md$/, ""), type: String(fm.type), weight: Number(fm.weight ?? 1), fm, body };
    });
}

function runClaude(argv: string[], input: string, cwd: string, timeoutMs: number): Promise<{ stdout: string; code: number }> {
  return new Promise((resolve) => {
    const child = spawn(claudeBin, argv, {
      cwd,
      env: { ...process.env, CLAUDE_CONFIG_DIR: process.env.CLAUDE_CONFIG_DIR ?? `${process.env.HOME}/.claude/personal` },
    });
    let stdout = "";
    child.stdout.on("data", (d) => (stdout += d));
    child.stderr.on("data", () => {});
    const timer = setTimeout(() => child.kill("SIGTERM"), timeoutMs);
    child.on("close", (code) => {
      clearTimeout(timer);
      resolve({ stdout, code: code ?? 1 });
    });
    child.stdin.end(input);
  });
}

function parseStream(stdout: string): Pick<Run, "lastMessage" | "tools" | "trace"> {
  const tools: Run["tools"] = [];
  const byId = new Map<string, Run["tools"][number]>();
  let lastMessage = "";
  const trace: string[] = [];
  for (const line of stdout.split("\n")) {
    if (!line.trim()) continue;
    let ev: any;
    try {
      ev = JSON.parse(line);
    } catch {
      continue;
    }
    if (ev.type === "assistant") {
      for (const c of ev.message?.content ?? []) {
        if (c.type === "tool_use") {
          const t = { name: c.name as string, input: (c.input ?? {}) as Json, output: "" };
          tools.push(t);
          byId.set(c.id, t);
        } else if (c.type === "text") trace.push(`[assistant] ${c.text}`);
      }
    } else if (ev.type === "user") {
      for (const c of ev.message?.content ?? []) {
        if (c.type === "tool_result") {
          const t = byId.get(c.tool_use_id);
          const out = typeof c.content === "string" ? c.content : (c.content ?? []).map((x: any) => x.text ?? "").join("\n");
          if (t) t.output = out;
        }
      }
    } else if (ev.type === "result") lastMessage = String(ev.result ?? "");
  }
  for (const t of tools) {
    const shown = t.name === "Bash" ? String(t.input.command) : JSON.stringify(t.input);
    trace.push(`[${t.name}] ${shown.slice(0, 1500)}\n  -> ${t.output.slice(0, 1200)}`);
  }
  return { lastMessage, tools, trace: trace.join("\n").slice(0, 80000) };
}

function sh(cmd: string, cwd: string): string {
  const r = spawnSync("bash", ["-c", cmd], { cwd, encoding: "utf8" });
  return (r.stdout ?? "") + (r.stderr ?? "");
}

function snapshot(cwd: string, dir = cwd, out = new Map<string, string>()): Map<string, string> {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    if (e.name === ".git") continue;
    const p = path.join(dir, e.name);
    if (e.isDirectory()) snapshot(cwd, p, out);
    else if (e.isFile()) out.set(path.relative(cwd, p), readFileSync(p, "utf8"));
  }
  return out;
}

// Files the run created or changed since the scaffold.
function changedFiles(cwd: string, before: Map<string, string>): Map<string, string> {
  const out = new Map<string, string>();
  for (const [f, content] of snapshot(cwd)) if (before.get(f) !== content) out.set(f, content);
  return out;
}

async function judge(criteria: string, evidence: string): Promise<boolean> {
  const prompt = `You grade one assertion about the output of an AI agent. Reply with exactly PASS or FAIL on the first line, then one short reason.\n\nAssertion:\n${criteria}\n\nEvidence:\n<evidence>\n${evidence.slice(0, 90000)}\n</evidence>`;
  const { stdout } = await runClaude(["-p", "--model", judgeModel, "--tools", ""], prompt, tmpdir(), 120000);
  return /^\s*PASS/i.test(stdout);
}

async function grade(g: Grader, run: Run): Promise<{ passed: boolean; why: string }> {
  const fm = g.fm;
  const filesText = [...run.files].map(([f, c]) => `=== ${f} ===\n${c}`).join("\n");
  if (g.type === "file_exists") {
    const exists = existsSync(path.join(run.cwd, String(fm.path)));
    const want = fm.exists !== false;
    return { passed: exists === want, why: `${fm.path} ${exists ? "present" : "absent"}` };
  }
  if (g.type === "tool_used") {
    const re = fm.input_match ? new RegExp(String(fm.input_match)) : null;
    const n = run.tools.filter((t) => t.name === fm.tool && (!re || re.test(JSON.stringify(t.input)))).length;
    const min = Number(fm.min ?? 1);
    const max = fm.max === undefined ? Infinity : Number(fm.max);
    return { passed: n >= min && n <= max, why: `${fm.tool} called ${n}x (expected ${min}..${max === Infinity ? "any" : max})` };
  }
  if (g.type === "regex") {
    const target = fm.target ?? "last_message";
    let text: string;
    if (typeof target === "object") {
      const p = path.join(run.cwd, String((target as Json).path));
      text = existsSync(p) ? readFileSync(p, "utf8") : "";
    } else text = target === "files" ? filesText : target === "trace" ? run.trace : run.lastMessage;
    const count = [...text.matchAll(new RegExp(String(fm.pattern), `g${String(fm.flags ?? "")}`))].length;
    const match = String(fm.match ?? "contains");
    const passed = match === "not_contains" ? count === 0 : match.startsWith("count:") ? count === Number(match.slice(6)) : count > 0;
    return { passed, why: `${count} match(es), match=${match}` };
  }
  if (g.type === "llm") {
    const focus = String(fm.focus ?? "last_message");
    const evidence = focus === "files" ? filesText : focus === "trace" ? run.trace : run.lastMessage;
    const votes = await Promise.all([1, 2, 3].map(() => judge(g.body, evidence)));
    return { passed: votes.filter(Boolean).length >= 2, why: `judge votes: ${votes.map((v) => (v ? "PASS" : "FAIL")).join(" ")}` };
  }
  return { passed: false, why: `unsupported grader type ${g.type}` };
}

async function runCase(name: string): Promise<{ score: number; failed: string[] }> {
  const dir = path.join(casesDir, name);
  const baseline = name.endsWith("-baseline");
  const { fm, body } = parseFrontmatter(readFileSync(path.join(dir, "prompt.md"), "utf8"));
  const graders = loadGraders(dir);

  const root = mkdtempSync(path.join(tmpdir(), "devstack-init-e2e-"));
  const cwd = path.join(root, name); // the folder name names the devstack project
  mkdirSync(cwd);
  const skillsRoot = path.join(root, "skills-root", ".claude", "skills");
  mkdirSync(skillsRoot, { recursive: true });
  symlinkSync(path.join(repoSkills, "devstack"), path.join(skillsRoot, "devstack"));
  if (!baseline) symlinkSync(path.join(repoSkills, "devstack-init"), path.join(skillsRoot, "devstack-init"));

  let run: Run | undefined;
  try {
    const scaffold = spawnSync("bash", [path.join(dir, "scaffold.sh")], { cwd, encoding: "utf8" });
    if (scaffold.status !== 0) throw new Error(`scaffold failed: ${scaffold.stderr}`);
    const before = snapshot(cwd);
    const argv = [
      "-p",
      "--output-format", "stream-json",
      "--verbose",
      "--max-turns", String(fm.max_turns ?? 80),
      "--allowedTools", ...(fm.allowed_tools as string[]),
      "--add-dir", path.join(root, "skills-root"),
      "--append-system-prompt", String(fm.append_system_prompt ?? ""),
    ];
    const res = await runClaude(argv, body, cwd, Number(fm.timeout_seconds ?? 2400) * 1000);
    run = { cwd, ...parseStream(res.stdout), files: changedFiles(cwd, before) };
    // Keep the stack's own report of what ran, for the grader and the log.
    writeFileSync(path.join(root, "trace.txt"), run.trace);
    writeFileSync(path.join(root, "last-message.txt"), run.lastMessage);
  } finally {
    // Always tear the stack down, then remove anything left under the project's compose name.
    const down = sh("devstack down --volumes 2>&1", cwd);
    if (/error|devstack:/i.test(down) && !/no services|nothing/i.test(down)) console.log(`  teardown: ${down.trim().split("\n").pop()}`);
  }

  console.log(`\n${name}`);
  if (!run) throw new Error("no run");
  let total = 0;
  let got = 0;
  const failed: string[] = [];
  for (const g of graders) {
    const r = await grade(g, run);
    total += g.weight;
    if (r.passed) got += g.weight;
    else failed.push(g.name);
    console.log(`  ${r.passed ? "PASS" : "FAIL"} ${g.name}: ${r.why}`);
  }
  if (!keep) rmSync(root, { recursive: true, force: true });
  else console.log(`  kept ${root}`);
  const score = total ? got / total : 0;
  console.log(`  score ${score.toFixed(2)}`);
  return { score, failed };
}

const cases = readdirSync(casesDir)
  .filter((c) => c.startsWith("e2e-"))
  .filter((c) => wanted.length === 0 || wanted.includes(c))
  .sort();
if (cases.length === 0) {
  console.error("no matching e2e case");
  process.exit(2);
}
let bad = 0;
for (const c of cases) {
  const { score } = await runCase(c);
  if (score < 1) bad++;
}
console.log(`\n${cases.length - bad}/${cases.length} cases at 1.00`);
process.exit(bad ? 1 : 0);
