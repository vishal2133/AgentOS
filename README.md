# AgentOS

AgentOS runs AI agents locally and records what they did. Define an agent, submit a task, follow execution and review sensitive actions before they run. The default model is Qwen 3 4B through Ollama. New agents start with no tool permissions.

## Choose a workspace

Run commands from the repository root in PowerShell with Docker Desktop running Linux containers.

| Goal | Open | Data lifetime |
| --- | --- | --- |
| [Continue developing with your existing agents](#local-dashboard) | [Development dashboard](http://127.0.0.1:5173) | Persistent development database |
| [Run the packaged application](#run-with-docker-desktop) | [Docker dashboard](http://127.0.0.1:18088) | Separate persistent database and operator |
| [Try a guided investigation without a model](DEMO.md) | [Restricted demo](https://127.0.0.1:18443) | Temporary credentials and disposable data |

Keep all three environments on localhost. For text tasks, start Ollama on the host. Check `ollama list` and run `ollama pull qwen3:4b` if the model is missing.

## Run with Docker Desktop

```powershell
.\stack.ps1 Up
.\stack.ps1 Bootstrap   # Only once on an empty database
```

Save the generated operator password and open the [Docker dashboard](http://127.0.0.1:18088). The worker starts automatically. Use `.\stack.ps1 Status` to inspect services and `.\stack.ps1 Down` to stop them while retaining the database. Keep `.env.stack` with the volume. See [deployment, lab mode and release bundles](DEPLOYMENT.md).

## Local dashboard

For development, install Go 1.27, Python 3.11+, Node.js 22.12+ and npm. On a fresh checkout prepare both environments once.

```powershell
python -m venv apps/worker/.venv
.\apps\worker\.venv\Scripts\python.exe -m pip install -r apps/worker/requirements-dev.txt
npm.cmd ci --prefix apps/web
```

Open three PowerShell terminals at the repository root.

| Terminal | Command | Expected result |
| --- | --- | --- |
| 1 | `.\start.ps1` | Starts PostgreSQL, applies migrations and serves the [readiness probe](http://127.0.0.1:18080/ready) |
| 2 | `.\start.ps1 Watch` | Processes queued jobs and retries |
| 3 | `.\start.ps1 Web` | Serves the [development dashboard](http://127.0.0.1:5173) |

Wait for readiness before starting the worker. **First login only** — run `.\start.ps1 Bootstrap` in terminal 2 before Watch and save the printed password. Keep `.env` and `.env.worker` private. Stop processes with Ctrl+C and run `docker compose stop db` to stop the development database while keeping its data.

## Your first run

1. Sign in and choose **New agent**. Name it **Release notes** and enter “Summarize only the supplied changes in two short bullets. Keep all version numbers.”
2. Save the defaults and leave tool permissions empty. Choose **Agents → Run**.
3. Submit “Version 1.2 added CSV export. Version 1.2 fixed duplicate rows after reconnecting.”
4. Open **Runs** and inspect the answer. Check for both changes, the version and zero tool calls. Wording can vary. The agent only needs the text you supplied.

The dashboard keeps the session token in memory. Refreshing clears it. Use **Sign out** to revoke the session on the server.

## Jarvis voice input

Use the current [development dashboard](#local-dashboard) in desktop Chrome on loopback. The Phase 1 release ZIP predates voice input. To use the current source with Docker, rebuild with `.\stack.ps1 Up` and refresh the dashboard.

1. Sign in and choose **Agents → Run**. Keep **Local · Qwen3 4B** selected.
2. In **Jarvis**, choose **Install English** if shown. Chrome needs internet access for the initial US English language pack. Wait for **Dictate**.
3. Click **Dictate**, allow microphone access for this site and say “Give me three ways to organize my study notes.” Pause or click **Stop**. Each phrase has a 30-second limit. Repeat to append another phrase.
4. Review the **Task** field, edit any errors and click **Submit run** when ready. **Cancel** discards the current phrase. Switching execution modes resets the task.

Chrome performs recognition on device. AgentOS does not upload or store microphone audio. Submitted text enters normal run history. The dashboard requires local speech support and offers typing when unavailable. Check Chrome site permissions, the selected input and Windows microphone privacy settings if recognition fails.

## Jarvis local AI planner

Start Ollama with `qwen3:4b` installed and use the [Windows development setup](#local-dashboard). Stop the old native API and start `.\start.ps1 -Jarvis` at the project root. Run `.\start.ps1 Web` in a second terminal. Sign in to [the dashboard](http://127.0.0.1:5173), open **Jarvis**, check **Plan with local Qwen** and try this request.

> I need a folder named Travel and a note called Packing inside it reminding me to bring a passport.

Choose **Generate plan**. Inspect all proposed paths, note text and web destinations. Cancel an inaccurate proposal or confirm it within 60 seconds. The model can misunderstand a request. Go validates every step against the [same fixed commands](#jarvis-desktop-commands). Uncheck planning to use exact commands without AI. Planning requires the Python worker virtual environment and no separate Watch process.

## Windows background assistant

With the native API running in Jarvis mode, open a PowerShell terminal at the repository root. The companion runs in the signed-in Windows desktop session, independently of Chrome. Use the existing AgentOS operator password.

```powershell
.\jarvis.ps1 -Check
.\jarvis.ps1
```

1. The optional check uses a synthesized phrase and no microphone. The companion requires Windows PowerShell 5.1, Windows English (US) desktop speech recognition and microphone permission.
2. Choose **Sign in and listen**. Keep the terminal running. Use another application while the tray icon indicates listening.
3. Say **Hey Jarvis** separately. Wait for the window and cue. Say one command, for example “Open Calculator”. Dictation stops after one phrase or up to 25 seconds. Edit the text and optionally enable local planning.
4. Choose **Preview command** and read every step before **Confirm plan**. Click **Listen in background** to rearm. A voice alone cannot confirm the plan.
5. Double-click the tray icon to pause, or right-click and choose **Exit Jarvis**. Locking Windows pauses recognition. The wake window is limited to one hour. Closing the companion ends the listener. No startup task, Windows service or audio recording is installed.

Speech runs through the Windows desktop recognizer. It can mishear a wake phrase or command. Avoid running browser dictation and the companion on the same microphone simultaneously. If the session expires, sign in again. The background companion uses the local API on port 18080.

## Optional Groq for agents

Use `.\start.ps1 Watch` by default. For eligible text runs, start the worker instead with `.\start.ps1 Watch -GroqFallback` and enter a key at the masked prompt if one is not already configured. Select **Allow Groq fallback** in the agent run form and review the consent checkbox. The first call remains local. An eligible transient failure or rate limit can trigger one hosted retry. This does not accelerate a slow successful answer, cover timeouts or enable Groq for desktop planning, files, audio or tool calls. See [eligibility and data sent](API.md#optional-groq-fallback).

## Jarvis desktop commands

Use Windows and the [development dashboard](#local-dashboard). Stop the previous native API with Ctrl+C and run `.\start.ps1 -Jarvis` from the repository root. Keep the web terminal running or start it with `.\start.ps1 Web`. Sign in at [localhost](http://127.0.0.1:5173) and select **Jarvis** in the sidebar. These commands work without a worker or Ollama. Start the API without the switch to disable them. Docker, the restricted demo and the Phase 1 ZIP cannot control the desktop.

Type a command, select an example or choose **Enable Hey Jarvis** and say “Hey Jarvis, open Calculator.” Voice input replaces the command in this panel. Select **Preview command**, check the exact app and destination, then **Confirm launch** within one minute. Cancel discards the preview in the dashboard. Use **Agents → Run** for conversations instead.

| Example | What opens |
| --- | --- |
| Open Calculator / Open Notepad / Open Chrome | The named Windows app |
| Search Google for C++ tutorials | Google results in Chrome |
| Open YouTube and search for piano lessons | YouTube search results |
| Open YouTube channel @NASA | Videos tab for that handle |
| Search channel @NASA for space walks | Search within that channel |
| Play followed by a YouTube watch, Shorts or youtu.be link | The video page, without tracking or playlist parameters |

Select a result yourself when searching by title. A successful launch means Windows accepted the request. Browser settings, sign-in or consent may affect playback. Chrome uses its normal profile and the selected site receives the query. AgentOS does not inspect your tabs. The fixed installation paths are `C:\Windows\System32\calc.exe`, `C:\Windows\System32\notepad.exe` and `C:\Program Files\Google\Chrome\Application\chrome.exe`.

## Jarvis files and multi-step commands

Start the native API with `.\start.ps1 -Jarvis` as described [above](#jarvis-desktop-commands). Open **Jarvis**. Type one command per line or say up to five steps separated by “then”. A first example for an empty workspace is

```text
Create folder Study
Create note Plan in Study saying Practice Go
Read note Plan in Study
Open Calculator
```

Select **Preview command**. Check every step, including note text and web destinations, then select **Confirm plan** within 60 seconds. Review each result before trying again. If a step fails, the remaining steps are skipped and earlier changes stay in place. If Study already exists, omit the first step. **Clear results** clears the displayed command and outputs while keeping files.

| Command | Effect |
| --- | --- |
| List files | Show supported entries in the workspace |
| List files in Study | Show notes in one folder |
| Create note Ideas saying Try a new recipe | Create Ideas.txt with the supplied text |
| Copy file Study/Plan.txt to Backup.md | Copy text into a new file |
| Read file Backup.md | Display plain text in Jarvis |

The first confirmed file action creates **%USERPROFILE%\JarvisWorkspace** if needed. Use one folder level and simple names of up to 60 letters (A–Z), numbers, spaces, underscores or hyphens, starting with a letter or number. Use `/` in typed paths. Supported files are UTF-8 .txt and .md up to 16 KiB. Omitted extensions default to .txt. Listings scan up to 50 entries. Existing files cannot be overwritten, moved or deleted.

Each step is limited to 240 characters and the JSON request to 4096 bytes. “Then” between spaces separates steps even in a note or search. Use the preview to catch unintended splits. File contents are displayed in the dashboard and never substituted into another command. Keep the workspace private.

## Hey Jarvis

Open **Agents → Run** in desktop Chrome, keep Local selected and complete [voice setup](#jarvis-voice-input). Choose **Enable Hey Jarvis**. Allow microphone access and keep the form visible. Say “Hey Jarvis, suggest three names for a study group.” You can also pause after “Hey Jarvis” and wait for “Go ahead” before speaking.

Chrome transcribes locally while armed. The form ignores speech until a final phrase starts with the wake words. Listening ends after one task, cancellation, closing the form or hiding the tab. The wake window lasts up to two minutes, followed by up to 30 seconds for a separate task. Chrome may end recognition sooner. Click the button again to rearm. There is no background listener.

By default review the draft and click **Submit run**. For spoken submission use a local agent with **max_tool_calls** set to **0**. Before enabling listening, check **Allow a second spoken phrase to submit this task**. Wait for the confirmation prompt, then say “Jarvis submit run” within 15 seconds. This submits the entire draft including earlier typed text and any attached context. Other phrases and timeouts leave it unsent. Anyone nearby or recorded audio could provide confirmation. Use this option in private.

## Conversational follow-ups

On the latest local run submitted here, open the completed answer and choose **Follow up**. Ask “Which one is shortest?” by voice or typing. The same agent gets up to three earlier exchanges through the existing context field. Preview the exact excerpts under **Review earlier text**. Each question is clipped to 160 characters and each answer to 480, with an ellipsis for omitted text. The full request must fit 4096 UTF-8 bytes.

Choose **Remove context** or **New run** to ask independently. Switching execution mode drops the attached conversation. The follow-up shortcut resets on refresh, sign-out or a new submission. Submitted text and context remain in PostgreSQL run history. Removing context affects the next request only.

## Jarvis spoken responses

Open **Runs**, select a completed run with a text answer and click **Read aloud** under **Result**. When multiple local voices are available, choose one from the dropdown before starting. English voices appear first. Use **Pause**, **Resume**, **Stop** or **Play again**. Closing the run stops playback.

Playback is opt-in for each answer. Only the answer goes to a browser voice marked as local. The player skips usage data, checkpoint details and audit entries. No microphone or dictation language pack is needed. If no local voice appears, check the installed speech voices in Windows settings and restart Chrome. If playback is silent, check the tab mute setting and Windows output device.

Use the current source dashboard or rebuild Docker with `.\stack.ps1 Up`. The Phase 1 ZIP predates playback.

## Live execution and observability

Keep the run dialog open after submitting a task. **Live** means the authenticated event stream is connected. Execution events appear as the worker progresses. The final answer arrives when the run completes. Reopening a run replays its history. A six-second refresh also reconciles visible dashboard data.

Open **Observability** for timings, queue depth, usage and policy decisions. **Models** shows the latest Watch worker report. If no report arrives for 35 seconds the status becomes unknown. A dash means no measurement was recorded. No additional server, credentials or migration are required.

## Run the incident demo

Use Docker Desktop with Linux containers. Stop any previous API process and open three PowerShell terminals in the repository root.

1. Run `.\incident.ps1 Up` then `.\start.ps1 -Incident` in the first terminal.
2. Run `.\start.ps1 Watch` in the second.
3. In the third, run `.\start.ps1 Bootstrap` if you have no operator yet. Run `.\incident.ps1 Start` and sign in with your AgentOS operator credentials. This creates a new demo agent and submits an investigation.

Review the evidence and type `approve` or `deny`. Approval restarts the simulated database dependency and triggers two health probes. Denial leaves the fault in place. The workflow uses no model tokens. The lab listens on localhost ports 18091 and 18092.

To reset the fault, stop the API and worker with Ctrl+C, run `.\incident.ps1 Down` and repeat the steps above. A new lab key requires a fresh API process. AgentOS keeps the run history.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Empty agent list or rejected password | Check the dashboard port and use the operator for that database. Bootstrap runs once per database. |
| A run stays queued | Check Watch in terminal 2 or Docker stack status. Restart Watch if it exited. Inspect the existing run before submitting another. |
| A run waits for approval | Open **Approvals**, inspect the proposed action and evidence, then approve or deny. |
| Model unavailable | Check **Models**, run `ollama list` and verify the worker is running. For Docker, check [host connectivity](DEPLOYMENT.md#operation-and-storage). |
| API unavailable | Check `/ready` on port 18080 for development or 18088 for Docker. Inspect migration output and the matching database credentials before changing anything. |
| Interrupted execution | Allow automatic lease recovery first. Review [checkpoint recovery](API.md#resume-an-interrupted-run) before manual intervention. |

## Test load and recovery

With Docker Desktop running, use `.\tests\queue.ps1 -Load` to benchmark 100 mock runs and recover ten interrupted jobs on an isolated database. See [workload, measurements and limitations](benchmarks/load.md).

## Evaluate incident diagnosis

Run `.\evaluate.ps1` for a scripted offline smoke test. Use `.\evaluate.ps1 -LiveModel` with local Ollama and qwen3:4b for a measured comparison. Reports are written under `tmp/evaluations`. See the [evaluation guide](benchmarks/README.md) for scoring and limitations.

## Documentation

- [Release candidate, verification results and operator handover](HANDOVER.md)

- [Architecture and execution flow](ARCHITECTURE.md) and [engineering decisions](DECISIONS.md)
- [API examples, authentication and tool policies](API.md) and [component development](DEVELOPMENT.md)
- [Testing and recovery](TESTING.md), [deployment](DEPLOYMENT.md) and [restricted demo](DEMO.md)
- [Product scope](PRD.md), [progress](PROGRESS.md) and [roadmap](ROADMAP.md)

Hosted model fallback requires [explicit opt-in](API.md#optional-groq-fallback).
