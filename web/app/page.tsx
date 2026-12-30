"use client";

import { animate } from "animejs";
import { useEffect, useRef, useState } from "react";
import Report from "./report";
import examples from "./examples.json";

const repo = "https://github.com/PrinceXDev/blindspot";
const scenarios = [
  ["run", "Code only"],
  ["regression", "Code + docs"],
  ["skip", "Docs only"],
] as const;

function Iris() {
  const iris = useRef<SVGGElement>(null);
  useEffect(() => {
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    const target = iris.current;
    if (!target) return;
    const spin = animate(target, {
      rotate: 180, duration: 24000, ease: "linear", loop: true,
    });
    const sync = () => motion.matches ? spin.pause() : spin.play();
    sync();
    motion.addEventListener("change", sync);
    return () => {
      motion.removeEventListener("change", sync);
      spin.revert();
    };
  }, []);
  return (
    <svg viewBox="0 0 500 500" aria-hidden="true" className="iris">
      <g fill="none" stroke="currentColor" strokeWidth="1.2">
        <circle cx="250" cy="250" r="232" strokeDasharray="1 6" />
        <path d="M0 250H500M250 0V500" opacity=".28" />
        <g ref={iris} style={{ transformOrigin: "250px 250px" }}>
          {Array.from({ length: 72 }, (_, n) => n * 5).map(angle => (
            <ellipse key={angle} cx="309" cy="250" rx="153" ry="81"
              transform={`rotate(${angle} 250 250)`} />
          ))}
        </g>
      </g>
      <circle cx="250" cy="250" r="69" fill="#ff5024" />
      <circle cx="250" cy="250" r="29" />
      <circle cx="263" cy="236" r="7" fill="white" />
    </svg>
  );
}

function Demo() {
  const [mode, setMode] = useState<keyof typeof examples>("run");
  const example = examples[mode];
  return (
    <section id="demo">
      <div className="wrap grid gap-12 lg:grid-cols-2">
        <div>
          <p className="label">01 / Interactive example</p>
          <h2>One more file.<br />One less test.</h2>
          <p>Payment tests should run whenever payment code changes. Add a documentation edit and watch what the filter does.</p>
          <div className="flex flex-wrap gap-2 mt-8">
            {scenarios.map(([key, label]) => (
              <button key={key} type="button" aria-pressed={mode === key}
                onClick={() => setMode(key)}>{label}</button>
            ))}
          </div>
        </div>
        <div className="console" aria-live="polite">
          <p className="label">payment-tests / sample</p>
          <code>!changed(["docs/**"])</code>
          <ul className="my-8 min-h-16">
            {example.files.map(path => <li key={path}>+ {path}</li>)}
          </ul>
          <div className="flex justify-between border-t border-white/25 pt-5">
            <span>Expected · {mode === "skip" ? "Skip" : "Run"}</span>
            <strong>Actual · {mode === "run" ? "Run" : "Skip"}</strong>
          </div>
          <p className="mt-5">{example.message}</p>
        </div>
      </div>
    </section>
  );
}

export default function Home() {
  return (
    <>
      <header className="wrap flex items-center justify-between">
        <a className="brand" href="#top">◉ blindspot</a>
        <nav className="flex gap-2 sm:gap-10">
          <a href="#demo">Demo</a><a href="#report">Report</a><a href="#cli">CLI</a><a href={repo}>GitHub ↗</a>
        </nav>
      </header>
      <main id="top">
        <div className="hero wrap grid items-center md:grid-cols-2">
          <div>
            <p className="label">CI trigger simulator / Preview 0.1</p>
            <h1>Green CI.<br />Did tests<br /><em>even run?</em></h1>
            <p>Explore how a change to your CI rules can quietly skip tests on the next pull request.</p>
            <a href="#demo" className="cta">Try the simulator ↘</a>
          </div>
          <Iris />
        </div>
        <Demo />
        <Report />
        <section className="wrap" id="cli">
          <p className="label">03 / Local preview</p>
          <h2>Replay it in Go.</h2>
          <p>From the repository root, run the same example with Go 1.24 or newer. The simulator models one filter. Use the check command from your Git root to compare committed workflow changes.</p>
          <pre className="my-8 overflow-auto bg-black text-white p-6">{`cd blindspot
go build -o ../blindspot-cli ./cmd/blindspot
cd ..
./blindspot-cli check --base origin/main --head HEAD --format json
./blindspot-cli simulate --files payments/checkout.go,docs/refunds.md`}</pre>
          <a href={repo + "#readme"} className="underline">Read the CLI guide ↗</a>
        </section>
      </main>
    </>
  );
}
