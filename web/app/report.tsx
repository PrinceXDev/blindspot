"use client";

import { useState } from "react";
import sample from "./evidence.json";

type Scenario = { paths: string[]; before: string; after: string };
type Issue = {
  rule: string;
  severity: string;
  check: string;
  file: string;
  line: number;
  message: string;
  revision?: string;
  evidence?: Scenario[];
  witness?: string[];
  chain?: string[];
};

function record(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function paths(value: unknown): value is string[] {
  return Array.isArray(value) && value.length <= 128 &&
    value.every((p) => typeof p === "string");
}

function validIssue(value: unknown): value is Issue {
  if (!record(value)) return false;
  return ["rule", "severity", "check", "file", "message"].every(
    (key) => typeof value[key] === "string",
  ) && Number.isSafeInteger(value.line) &&
    (value.revision === undefined || typeof value.revision === "string") &&
    (value.chain === undefined || (paths(value.chain) && value.chain.length >= 2 &&
      new Set(value.chain).size === value.chain.length && value.chain.at(-1) === value.check)) &&
    (value.witness === undefined || paths(value.witness)) &&
    (value.evidence === undefined ||
      (Array.isArray(value.evidence) && value.evidence.length <= 2 &&
        value.evidence.every((row) =>
          record(row) && paths(row.paths) &&
          typeof row.before === "string" && typeof row.after === "string")));
}

function parse(text: string): { message: string; issues: Issue[] } {
  const data: unknown = JSON.parse(text);
  if (!record(data) || typeof data.message !== "string" ||
    typeof data.status !== "string" ||
    !["empty", "warning", "regression", "error"].includes(data.status)) {
    throw new Error("Invalid check report");
  }
  const issues: unknown = data.issues ?? [];
  if (!Array.isArray(issues) || issues.length > 200 || !issues.every(validIssue) ||
    (["warning", "regression"].includes(data.status) && !issues.length)) {
    throw new Error("Invalid issue list");
  }
  return { message: data.message, issues };
}

export default function Report() {
  const [report, setReport] = useState<{ message: string; issues: Issue[] }>(sample);
  const [index, setIndex] = useState(0);
  const [source, setSource] = useState("Sample report");
  const [error, setError] = useState("");
  const issue = report.issues[index];

  async function openReport(file: File) {
    try {
      if (file.size > 1024 * 1024) throw new Error("Too large");
      const parsed = parse(await file.text());
      setIndex(0);
      setReport(parsed);
      setSource(file.name);
      setError("");
    } catch {
      setError("Choose a Blindspot check JSON report under 1 MB with at most 200 findings.");
    }
  }

  return (
    <section className="wrap border-b border-black/20" id="report">
      <p className="label">02 / Evidence</p>
      <h2>What changed?</h2>
      <div className="grid gap-8 lg:grid-cols-[2fr_3fr]">
        <div className="min-w-0">
          <p>Inspect the sample or open your own CLI report. Your file stays in this browser.</p>
          <pre className="my-5 overflow-auto text-sm">./blindspot-cli check --format json &gt; report.json</pre>
          <label className="block font-bold">
            Open a local report
            <input type="file" accept=".json,application/json"
              className="mt-3 block w-full text-sm file:mr-3 file:rounded-full file:bg-black file:px-4 file:py-3 file:text-white"
              onChange={(event) => {
                const file = event.target.files?.[0];
                if (file) void openReport(file);
              }} />
          </label>
          {error && <p className="mt-4 text-red-800" role="alert">{error}</p>}
        </div>
        <div className="console min-w-0 text-white" aria-live="polite">
          <p className="label">{source} / {report.issues.length} findings</p>
          {report.issues.length > 1 && (
            <select aria-label="Finding" className="mb-5 w-full bg-white p-2 text-black"
              value={index} onChange={(e) => setIndex(Number(e.target.value))}>
              {report.issues.map((entry, n) => (
                <option key={JSON.stringify([entry.rule, entry.file, entry.check, entry.witness])} value={n}>
                  {entry.rule} / {entry.check}
                </option>
              ))}
            </select>
          )}
          {issue ? (
            <>
              <strong>{issue.rule} / {issue.check} / {issue.severity}</strong>
              <p className="mt-2 mb-6">{issue.revision && issue.revision.slice(0, 8) + " / "}{issue.file}:{issue.line}</p>
              {issue.chain && (
                <ol aria-label="Dependency chain" className="mb-5 flex flex-wrap gap-2 text-sm">
                  {issue.chain.map((check, position) => (
                    <li className="max-w-full break-all rounded border border-white/30 px-3 py-2" key={check}>
                      <span className="mr-2 text-xs opacity-75">{position + 1}</span>{check}
                    </li>
                  ))}
                </ol>
              )}
              {issue.evidence?.length ? (
                <table className="w-full table-fixed text-left text-sm">
                  <thead><tr><th className="w-1/2">Files</th><th>Base</th><th>Head</th></tr></thead>
                  <tbody>{issue.evidence.map((row) => (
                    <tr key={JSON.stringify(row.paths)} className="border-t border-white/20">
                      <td className="py-4 pr-2">{row.paths.map((p) => <div key={p}>{p}</div>)}</td>
                      <td>{row.before}</td><td><strong>{row.after}</strong></td>
                    </tr>
                  ))}</tbody>
                </table>
              ) : <p>{issue.witness?.join(" · ")}</p>}
              <p className="mt-5">{issue.message}</p>
            </>
          ) : <p>{report.message}</p>}
        </div>
      </div>
    </section>
  );
}
