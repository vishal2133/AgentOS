import { chromium } from "playwright-core";
import { X509Certificate, createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import assert from "node:assert/strict";

const { base, password, cert } = JSON.parse(readFileSync(0, "utf8"));
assert.match(base, /^https:\/\/127\.0\.0\.1:\d+$/);
const key = new X509Certificate(cert).publicKey.export({ type: "spki", format: "der" });
const pin = createHash("sha256").update(key).digest("base64");
const browser = await chromium.launch({
  channel: "chrome",
  headless: true,
  args: ["--ignore-certificate-errors-spki-list=" + pin],
});
try {
  const page = await browser.newPage();
  page.setDefaultTimeout(20000);
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  await page.goto(base);
  await page.getByLabel("Temporary demo password").fill(password);
  const click = name => page.getByRole("button", {name, exact:true}).click();
  await click("Sign in");
  await click("Start investigation");
  await page.getByText(/HTTP 503/).waitFor();
  await page.screenshot({ path: "../../tmp/demo-review.png", fullPage: true });
  await click("Approve restart");
  await page.getByText(/Recovery verified/).waitFor();
  await page.setViewportSize({width:390,height:844});
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await click("Sign out");
  await page.getByLabel("Temporary demo password").waitFor();
  assert.deepEqual(errors, []);
  console.log("PASS Chrome sign-in, evidence, approval, recovery, mobile width and logout.");
} finally {
  await browser.close();
}
