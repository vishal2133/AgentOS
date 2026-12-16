"use strict";
const el = id => document.getElementById(id);
let token = "", run = "", approval = "", timer, busy = false;

async function api(path, method = "GET", data) {
  const headers = token ? {Authorization: "Bearer " + token} : {};
  if (data) headers["Content-Type"] = "application/json";
  const response = await fetch("/v1/" + path, {
    method, headers, body: JSON.stringify(data), signal: AbortSignal.timeout(10000)
  });
  if (!response.ok) {
    if (response.status === 401 && token) location.reload();
    throw Error(response.status === 401 ? "Check the temporary password." :
      response.status === 429 ? "Request limit reached. Wait a moment and sign in again." :
      "Request failed (" + response.status + "). Sign in again to refresh the state.");
  }
  if (response.status !== 204) return response.json();
}

function action(fn) {
  return async event => {
    event.preventDefault();
    if (busy) return;
    busy = true;
    clearTimeout(timer);
    el("error").textContent = "";
    try { await fn(); }
    catch (err) { el("error").textContent = err.message; }
    finally { busy = false; }
  };
}

async function progress() {
  if (!run) return;
  el("start").hidden = true;
  const result = await api("runs/" + run + "/result");
  const history = await api("runs/" + run + "/events");
  el("status").textContent = result.status.replaceAll("_", " ");
  const probes = ["Check the API process", "Read the API health status", "Inspect application logs",
    "Measure resource usage", "Check database health", "Request the approved restart",
    "Recheck database health", "Recheck the API"];
  const steps = history.events.filter(event => event.kind === "tool_result");
  el("events").replaceChildren(...steps.map((event, index) => {
    const item = document.createElement("li");
    const time = document.createElement("time");
    time.dateTime = event.created_at;
    time.textContent = new Date(event.created_at).toLocaleTimeString();
    item.append(time, probes[index] || "Tool observation");
    return item;
  }));
  if (result.status === "waiting_approval") {
    const page = await api("approvals?status=pending");
    const request = page.approvals.find(a => a.run_id === run && a.tool_name === "restart_test_container"
      && a.arguments.service === "demo-db");
    if (request) {
      approval = request.id;
      el("evidence").textContent = request.evidence;
      el("review").hidden = false;
      return;
    }
  }
  if (["completed", "failed"].includes(result.status)) {
    el("report").textContent = result.result.error === "approval_denied"
      ? "Restart denied. The simulated dependency remains unavailable."
      : result.result.answer || result.result.error;
    el("outcome").hidden = false;
    return;
  }
  timer = setTimeout(() => progress().catch(err => el("error").textContent = err.message), 1200);
}

document.querySelector("form").onsubmit = action(async () => {
  token = (await api("auth/login", "POST", {password: el("password").value})).token;
  el("password").value = "";
  const state = await api("dashboard");
  run = state.runs[0]?.id;
  el("login").hidden = true;
  el("room").hidden = el("logout").hidden = false;
  await progress();
});
el("start").onclick = action(async () => {
  run = (await api("demo/run", "POST")).run_id;
  await progress();
});
for (const choice of ["approve", "deny"]) {
  el(choice).onclick = action(async () => {
    await api("approvals/" + approval + "/" + choice, "POST");
    el("review").hidden = true;
    await progress();
  });
}
el("logout").onclick = action(async () => {
  await api("auth/logout", "POST");
  location.reload();
});
