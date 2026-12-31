import { expect, test } from "@playwright/test";

test("replay all three CLI examples", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Try the simulator" }).click();
  await expect(page.getByText("Actual · Run")).toBeVisible();
  await page.getByRole("button", { name: "Code + docs" }).click();
  await expect(page.getByText("Expected · Run")).toBeVisible();
  await expect(page.getByText("Actual · Skip")).toBeVisible();
  await expect(page.getByText(/mixed change/)).toBeVisible();
  await page.getByRole("button", { name: "Docs only" }).click();
  await expect(page.getByText("Expected · Skip")).toBeVisible();
  await page.getByRole("button", { name: "Code only" }).click();
  await expect(page.getByText("Actual · Run")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test("keyboard navigation with reduced motion", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/");
  await page.getByRole("button", { name: "Code + docs" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByText("Actual · Skip")).toBeVisible();
  await expect(page.locator("html")).toHaveCSS("scroll-behavior", "auto");
});

test("navigation and result labels retain their symbols", async ({ page }) => {
  await page.goto("/");
  await expect(page.locator(".brand")).toHaveText("\u25c9 blindspot");
  await expect(page.locator(".cta")).toHaveText("Try the simulator \u2198");
  await expect(page.locator("#demo .console strong")).toHaveText("Actual \u00b7 Run");
  await expect(page.locator("body")).not.toContainText("\ufffd");
});

test("inspect evidence and reject malformed reports locally", async ({ page }) => {
  await page.goto("/");
  const report = page.locator("#report");
  await expect(report.getByRole("row")).toHaveCount(3);
  await expect(report.getByText("skip", { exact: true })).toBeVisible();
  const picker = report.getByLabel("Open a local report");
  await picker.setInputFiles({
    name: "broken.json", mimeType: "application/json",
    buffer: Buffer.from('{"status":"warning","issues":[null],"message":"bad"}'),
  });
  await expect(report.getByRole("alert")).toBeVisible();
  await picker.setInputFiles({
    name: "clean.json", mimeType: "application/json",
    buffer: Buffer.from('{"status":"empty","message":"No relevant trigger changes"}'),
  });
  await expect(report.getByText("No relevant trigger changes")).toBeVisible();
  await expect(report.getByRole("alert")).toHaveCount(0);
  await expect(report.getByRole("row")).toHaveCount(0);
});

test("switch between two imported findings without sending the report", async ({ page }) => {
  await page.goto("/");
  const report = page.locator("#report");
  const issues = ["orders-private", "shipping-private"].map((check) => ({
    rule: "BS005", severity: "warning", file: ".chainguard/ci.yaml",
    line: 8, check, message: "Check became advisory",
  }));
  const requests: string[] = [];
  page.on("request", (request) => {
    if ((request.url() + request.postData()).includes("-private")) {
      requests.push(request.url());
    }
  });
  await report.getByLabel("Open a local report").setInputFiles({
    name: "review.json", mimeType: "application/json",
    buffer: Buffer.from(JSON.stringify({ status: "warning", message: "Review", issues })),
  });
  await expect(report.getByText("BS005 / orders-private / warning")).toBeVisible();
  await report.getByLabel("Finding", { exact: true }).selectOption("1");
  await expect(report.getByText("BS005 / shipping-private / warning")).toBeVisible();
  expect(requests).toEqual([]);
});

test("trace an indirect skip and reject cyclic report data", async ({ page }) => {
  await page.goto("/");
  const panel = page.locator("#report");
  const upload = (chain: string[]) => panel.getByLabel("Open a local report").setInputFiles({
    name: "chain.json", mimeType: "application/json",
    buffer: Buffer.from(JSON.stringify({
      status: "regression", message: "Missing input", issues: [{
        rule: "BS007", severity: "error", file: ".chainguard/ci.yaml", line: 32,
        check: "cli-tests", message: "Missing input", chain, witness: ["LICENSE", "main.go"],
      }],
    })),
  });
  await upload(["build", "package", "cli-tests"]);
  const steps = panel.getByRole("list", { name: "Dependency chain" }).getByRole("listitem");
  await expect(steps).toHaveCount(3);
  await expect(steps.first()).toContainText("build");
  await expect(steps.last()).toContainText("cli-tests");
  await upload(["build", "build", "cli-tests"]);
  await expect(panel.getByRole("alert")).toBeVisible();
});

test("show a repair only for its matching report", async ({ page }) => {
  await page.goto("/");
  const panel = page.locator("#report");
  const upload = (first: number) => panel.getByLabel("Open a local report").setInputFiles({
    name: "repair.json", mimeType: "application/json",
    buffer: Buffer.from(JSON.stringify({
      status: "regression", message: "Skipped",
      issues: [{ rule: "BS001", severity: "error", file: "ci.yaml", line: 4, check: "unit", message: "Skipped" }],
      repair: { file: "ci.yaml", check: "unit", first_line: first, line_count: 1, restored: 1, head: "a".repeat(40) },
    })),
  });
  await upload(5);
  await expect(panel.getByLabel("Repair suggestion")).toContainText("Remove line 5 in ci.yaml");
  await upload(-1);
  await expect(panel.getByRole("alert")).toBeVisible();
});
