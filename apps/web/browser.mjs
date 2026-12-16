import { chromium } from "playwright-core";
import { preview } from "vite";
import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";
const { TEST_URL, TEST_PASSWORD, AGENTOS_WORKER_TOKEN, AGENTOS_TEST_PYTHON } =
  process.env;
assert.match(TEST_URL, /^http:\/\/127\.0\.0\.1:\d+$/);
delete process.env.TEST_PASSWORD;
delete process.env.AGENTOS_WORKER_TOKEN;
const server = await preview({
  configFile: false,
  preview: { host: "127.0.0.1", port: 4173, proxy: { "/v1": TEST_URL } },
});
let browser;
try {
  browser = await chromium.launch({ channel: "chrome", headless: true });
  const page = await browser.newPage();
  page.setDefaultTimeout(12000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("response", (r) => {
    if (r.status() >= 400) console.log(r.status(), new URL(r.url()).pathname);
  });
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).click();
  await page.goto(server.resolvedUrls.local[0]);
  await page.getByLabel("Operator password").fill(TEST_PASSWORD);
  await click("Sign in");
  await click("New agent");
  await page.getByLabel("Name", { exact: true }).fill("Incident investigator");
  await page.getByLabel("Instructions").fill("Check the demo backend.");
  await click("Save agent");
  await click("Agents");
  await click("Permissions");
  await click("Use incident lab permissions");
  await click("Save permissions");
  await click("Run");
  await page.getByLabel("Execution").selectOption("incident");
  await click("Submit run");
  await page.getByText("queued", { exact: true }).first().waitFor();
  await page.getByText(/1 · queued/).waitFor();
  execFileSync(
    AGENTOS_TEST_PYTHON,
    ["-m", "gateway.run", "--port", new URL(TEST_URL).port],
    {
      cwd: "../worker",
      timeout: 20000,
      env: { PYTHONUTF8: "1", AGENTOS_WORKER_TOKEN },
    },
  );
  await page.getByText(/· waiting approval/).waitFor();
  await click("Close");
  await page.locator("nav button").filter({ hasText: "Approvals" }).click();
  await page.getByText(/HTTP 503/).waitFor();
  await click("Deny");
  await page.getByRole("dialog").getByRole("button", { name: "Deny" }).click();
  await page.getByText(/No requests/).waitFor();
  await click("Overview");
  await page.locator("tbody").getByText("failed").waitFor();
  await page.mouse.move(0, 0);
  await page.screenshot({ path: "../../tmp/overview.png", fullPage: true });
  await click("API keys");
  await click("New API key");
  await page.getByLabel("Name", { exact: true }).fill("Temporary");
  await page.getByLabel("runs:read").check();
  await click("Generate key");
  await page.getByText("Save your key").waitFor();
  await click("Close");
  await click("Revoke");
  await click("Revoke key");
  await page.getByText("revoked", { exact: true }).waitFor();
  await click("Models");
  await page.getByText("Input tokens").waitFor();
  await click("Observability");
  await page.getByText("Mean timings").waitFor();
  assert.equal(
    await page.getByText("Approval requests").locator("b").textContent(),
    "1",
  );
  assert.match(
    await page.getByText("Tool execution").locator("b").textContent(),
    /ms| s/,
  );
  await click("Overview");
  await page.locator("tbody").getByText("failed").waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  await click("Open menu");
  await click("Sign out");
  await page.getByLabel("Operator password").waitFor();
  assert.deepEqual(errors, []);
} finally {
  await browser?.close();
  server.httpServer.close();
}
