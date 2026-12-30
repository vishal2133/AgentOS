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

Open [AgentOS](http://127.0.0.1:5173/) in your usual Brave profile. On this local dashboard, **Keep me signed in for 30 days** is checked by default. Uncheck it on a shared browser to use a session that clears on reload. **Sign out** revokes the session. Anyone using a remembered profile can access the operator dashboard.

Say **Hey Jarvis, open AgentOS** for the dashboard in Brave. **Open AgentOS in VS Code** still opens the project. Say **Open DSA Mentor**, **Open my code reviewer** or **Open agent Personal Interview Coach** to open a saved agent's chat in Brave. Add **in Chrome** to choose Chrome. Quick Launch uses the existing confirmation preference. Opening a chat does not submit a task. The Windows sign-in shortcut also starts the worker and dashboard in the background. Run `.\jarvis-startup.ps1 Status` to check them.

## One-click templates

Open **Templates**, filter by category or search for a role, and expand **Template instructions** to read its prompt. **Create & chat** creates a local Qwen agent with no tool permissions and opens its conversation. Edit its instructions later under **Agents**. **Open existing chat** uses a same-name agent without changing it.

## Automatic voice routing

In unified mode, ask directly. “Explain binary search” favors DSA Mentor. “Review my code for race conditions” favors Senior Code Reviewer. “Ask me a mock interview question” favors Personal Interview Coach. “Prepare me for my upcoming backend developer interview” selects Placement Preparation when its three agents are available.

The local router uses topic rules, agent names, instructions and active workflow roles. It looks at up to 200 active entries, asks for clarification on close matches and leaves unmatched requests with ordinary Jarvis chat. Explicit agent names, reports, schedules and desktop actions retain their own handling. Automatically selected runs are saved in AgentOS Chat and have tools disabled. The router itself never sends a prompt to a hosted model. Ordinary Jarvis chat still follows your existing provider settings.

During a conversation try “Give me an example” or “What's its time complexity?” to continue a specialist chat. A workflow follow-up goes to its editor. Start a different topic or use an explicit agent command to switch.

## Talk to AgentOS through Jarvis

Start the Windows API with `.\start.ps1 -Jarvis`, the worker with `.\start.ps1 Watch` and the companion with `.\jarvis.ps1`. Use unified voice. Wake with **Hey Jarvis** or **F8**. The dashboard can stay closed.

| Say | Result |
| --- | --- |
| “List my agents” or “List my workflows” | Hear up to twelve names |
| “Ask my DSA Mentor to explain binary search” | Start a new agent chat |
| “Follow up, give me a C++ example” | Continue the last completed voice chat |
| “Run my Placement Preparation workflow for a backend interview” | Run a saved workflow and hear the editor's answer |
| “Schedule interview practice for SQL every day at 6 PM with DSA Mentor” | Preview a recurring schedule in India time |
| “List my agent schedules” | Hear recent schedules |
| “Read my latest interview report” or “Check my latest job opportunities” | Hear a completed report from Schedules |

Say **confirm schedule** within the 15-second listening window to save a recurring schedule. Any other reply cancels. Voice schedules use Asia/Kolkata. Use the dashboard for other time zones, pausing and deletion. For external searches use public keywords only. Nearby speech can trigger requests and reports are spoken aloud.

Voice requests use local Qwen and the selected agents' knowledge without granting tools. Jarvis waits up to two minutes for a queued answer. Longer jobs continue in AgentOS Chat. Say **follow up** to address the last agent or workflow editor again. It does not rerun the workflow. The Windows device token stays restricted to desktop routes.

## Schedule an agent

Open **Schedules**, choose a task and agent, enter a topic, and set the local time and time zone. Select **Create schedule** to enable it. **Run now** requests an extra report without moving the next future occurrence. Pause or delete to stop subsequent submissions. Already queued jobs can finish.

| Task | Input and output |
| --- | --- |
| Tech news | Google News India receives your topic. The digest cites recent headlines from the past seven days. Verify details in the linked articles. |
| Remote jobs | [Remotive](https://remotive.com/remote-jobs) receives your keyword. Listings can be delayed by 24 hours. Check eligibility and availability at the source. AgentOS never submits applications. |
| Interview practice | Local Qwen generates five questions, short answers and an exercise for the topic. |
| Learning report | Weekly local review of up to ten recent completed chat questions for this agent from the past seven days. Prompts are shortened and included in the stored report input. |

The first three tasks support daily or weekly recurrence. Each web report includes up to four links and skips links in completed reports for the same schedule over the past 30 days. Use public topics for web tasks. The Schedules page shows the latest five reports with Markdown downloads. Longer history is available through Runs.

PostgreSQL stores schedules, dispatch leases and report links. The API polls every 15 seconds when worker authentication is enabled. Keep PostgreSQL, the API, a Watch worker and Ollama running. Closing the dashboard is fine. On restart, one overdue report covers missed occurrences. A schedule pauses after three interrupted submissions. Source outages or empty searches show a message and wait for the next occurrence. Each agent supports up to ten schedules. The time zone database is embedded with Go's standard library for portable wall-clock scheduling.

## Research a public topic

In a solo chat without attachments, open **Research**, enter a public query and choose **Search web**. Preview the results, select up to four from different publishers and click **Use sources**. Edit the report request in chat, then send. Open the numbered W links to check the evidence or use **Download report** for Markdown. Each selection applies to one message.

The API sends the public query to Wikipedia, Google News, Crossref and Europe PMC. Set `BRAVE_SEARCH_API_KEY` in the API process environment and restart it to add general web search. Providers may be unavailable. The API never follows search results. Some results include only a title. Excerpts may be shortened and citations identify sources without proving claims.

Searches require an operator session and allow six queries per agent per minute. Pending results are usable for 30 minutes and cleaned on later searches. PostgreSQL retains the selected excerpts and URLs with the run. Local Qwen receives the report prompt and selected evidence only, with no tools, cloud fallback, chat history or knowledge base. Verify important claims directly before relying on them.

## Run a saved workflow

Choose the final editor in **Chat → Chat agent**. Open **Workflows**, name the workflow, select two other agents for **Draft** and **Review**, then click **Save and use**. Send one self-contained request. The author writes a draft, the reviewer checks that draft against the request, and the editor uses both to produce the deliverable. Expand the workflow in chat to inspect the saved stages. **Download Markdown** exports only the final response.

Each lead can save up to 20 workflows. Use **Turn off** for ordinary follow-ups. In another chat with the same lead, open **Workflows → Use** to select a saved definition. Deleting a definition leaves submitted runs and history intact.

These workflows run locally with tools disabled. The author and reviewer get the current request and their respective references when knowledge is enabled. The reviewer also sees the draft. Only the editor receives thread history and chat attachments. Intermediate text can be shortened for the editor's context window. The lead needs at least three iterations. Allow extra iterations for retries and enough time for three sequential calls. The API snapshots active participants on submission and the worker reuses completed stages on recovery.

## Collaborate in chat

Select a lead in **Chat**, open **Team**, choose one or two other agents and press **Done**. Ask a self-contained question, such as “Create a four-week backend interview plan with daily coding practice and weekly design reviews.” Expand **Team contributions** to compare the individual recommendations with the lead's answer. Use **Use lead only** to return to a solo conversation. Leaving the chat resets the selection. Past messages retain the participants and their completed contributions.

Each specialist gets the current question, its instructions and up to two keyword-ranked passages from its own library when knowledge search is enabled. Only the lead receives the chat history and chat attachments. The lead can quote specialist findings, so only combine agents whose recommendations you want saved in this conversation.

Local Qwen runs the roles sequentially. The API verifies active ownership and snapshots the team for the queued run. The worker saves each recommendation as a revision checkpoint before streaming the lead response. Team runs disable tools and cloud fallback and share the lead's timeout, token budget and iteration limit. Allow at least one iteration per participant, plus room for retries.

## Agent knowledge bases

Open **Chat → Knowledge** to add reference files for the selected agent. The library is private to the operator and agent, with up to 20 distinct filenames. Start a new conversation with the same agent and ask a question. Expand **Knowledge sources** to inspect the retrieved passages, with cited IDs first. Source IDs are local to each answer. A final `[?]` means the model referenced an unavailable passage. Verify the claim against the excerpt.

PostgreSQL stores text chunks and ranks them by English search terms. The worker uses the optional local Ollama model installed with `ollama pull all-minilm` to rerank up to 24 candidates by semantic similarity. This keeps inference local without a vector database. If embeddings are unavailable, keyword ranking still works. Up to six passages fit into the model prompt. Specific keywords help when searching large collections.

Knowledge turns disable tools and hosted fallback. Switch search off in the dialog for the current conversation view, or use chat attachments for a separate thread-specific review. Reopening a chat enables search by default. Removing a file stops future retrieval. Prior runs keep their evidence and conversation history, so start a new chat for a clean context.

## Review documents in chat

Drop up to three files into the chat or use the paperclip. Preview the extracted text before sending. Try asking Resume Reviewer to suggest three edits for a backend role and cite the supporting pages. Follow-ups reuse the latest batch. Sending another batch replaces the active sources. **New chat** starts without attachments.

The browser uses PDF.js in a worker for PDF text and fflate to unpack Word DOCX text. UTF-8 code, Markdown and plain text are also supported. Each file can be up to 10 MiB, with up to 200 pages per PDF and 300,000 bytes of extracted text per batch. Scanned pages need OCR first. Images and visual layout are outside the review.

Original files stay in the browser. Sending saves filenames and extracted text with the run in PostgreSQL, even after you change sources. Remove secrets first. Document turns disable tools and cloud fallback. Local Qwen receives selected excerpts for long files. Ask about specific page numbers or keywords to narrow the review.

## Agent conversations

Open **Chat**, choose an agent and select **New chat**. You can also choose **Chat** on the agent's card. Enter sends a message. Shift + Enter adds a line. The history list is scoped to the signed-in operator and selected agent. Sign back in after reloading to reopen a thread.

Each message creates a normal queued run using the agent's current instructions, limits and tool permissions. Keep the API, Watch worker, web dashboard and local Qwen running. Open **Run details** to inspect the execution or **Approvals** to review a pending action. Wait for one reply to finish before sending the next message. Older standalone runs remain in **Runs**.

PostgreSQL stores chat history alongside the run records. Local Qwen uses up to six recent completed exchanges within the available context budget. Long turns can be shortened for inference. Draft text streams during text-only generation and is replaced by the validated result. Tool-enabled model calls return after validation. Chat does not opt into Groq. Avoid entering secrets in messages.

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

The native Windows companion uses Faster-Whisper Small for both the wake phrase and English commands. A local Windows speech grammar can trigger an early greeting for a short wake phrase. Whisper must still validate the wake phrase before a command is accepted. The microphone stream pauses during the cached greeting. A continuous command skips the greeting. The browser still uses Chrome dictation. The companion works while another application has focus.

### First-time speech setup

From the project root, prepare the [worker Python environment](#local-dashboard) first. Use Windows PowerShell 5.1 or PowerShell 7. The setup uses a separate virtual environment and downloads approximately 486 MB of model files plus dependencies. The model and packages stay out of Git.

```powershell
.\jarvis.ps1 -Setup
.\jarvis.ps1 -Check
```

The setup is already complete on the development laptop. The optional check synthesizes five examples in memory without using the microphone. Use the following optional live test to see what the microphone hears. It displays the transcript in your terminal and never submits a command.

```powershell
.\jarvis.ps1 -TestMic
```

### Use the companion

1. Start the native API with `.\start.ps1 -Jarvis`. Exit any previous listener from its tray menu. Run `.\jarvis.ps1` in a separate terminal. Look for **Jarvis | Faster-Whisper Small**.
2. Leave **Remember me and listen at startup** checked to enroll this Windows account. Enter your AgentOS operator password once and choose **Sign in and listen**. Subsequent launches restore the session and start the wake listener. For a single session, uncheck the box before signing in.
3. Say **Hey Jarvis, open Calculator** in one phrase. Alternatively say **Hey Jarvis**, wait for **Yes, Vishal?**, then say one command. The Windows companion stays in the system tray for routine voice requests. Right-click its icon for **Pause and show**, **Resume listening** or **Exit Jarvis**. It opens for sign-in, manual approvals and errors that need attention. The second stage waits up to 25 seconds and tolerates about 1.4 seconds of silence within a command.
4. Clear voice commands automatically prepare a preview. Press Enter for typed input or Shift+Enter for a new line. Choose **Confirm plan** to run reviewed steps. Optional **Quick launch** skips confirmation for one recognized app, Google or YouTube action, including searches and videos. Nearby speech can launch apps or send queries to those sites. Quick launch also applies to a single supported action proposed automatically by local Qwen. File operations, manually requested plans and multiple steps always require review. A pending voice plan expires after 60 seconds, then unified mode resumes without executing it.
5. Unified mode re-arms automatically. After a manual pause choose **Listen in background** to restart. Double-click the tray icon to pause or use **Exit Jarvis** to quit. Locking Windows pauses listening. A remembered session resumes on unlock only if previously listening. **Sign out and forget** disables future automatic sign-ins. Exiting the app keeps the remembered login.

### Hands-free conversation and automatic replies

After signing in with **Auto routing** checked, select **Test Groq** to compare squares and triangles without sending your draft or prior exchanges. The result names the provider. If you see HTTP 401, check the key in the masked API startup prompt. HTTP 429 indicates rate limiting. A missing key requires restarting the API with `-Jarvis -GroqFallback`.

Start Ollama with qwen3:4b installed. Use two PowerShell windows at the repository root. Start `.\start.ps1 -Jarvis` in one and `.\jarvis.ps1` in the other. Chat calls the local Python provider through Go. The web dashboard and Watch worker can stay closed.

1. Leave **Unified voice + automatic re-listening** enabled. When signed in, press **F8** from any app or say **Hey Jarvis**. F8 starts command capture silently. Pressing it while already listening discards the unfinished utterance and starts a fresh turn. If your keyboard sends media keys, try **Ctrl + Alt + J** or choose **Wake silently** from the tray menu. After a standalone Hey Jarvis, wait for the spoken greeting. On laptops with media keys, try **Fn + F8**. While Jarvis is running, Windows reserves F8 for Jarvis if available. If registration fails, the tray shows a warning and voice wake still works.
2. Say “Hey Jarvis, my project is called Cedar Finch. Suggest a tagline.” Jarvis closes the microphone and reads the answer aloud.
3. After the reply, ask “Can you make it shorter?” without repeating the wake phrase. Successful spoken replies and hands-free commands give you **two minutes** for the next request, renewed after each successful turn. Nearby speech can trigger Quick launch. After two minutes of silence, **Stop listening** or **That's all**, the conversation clears and Jarvis waits for the wake phrase or F8. Calendar approval still requires **Confirm calendar** within 15 seconds. F8 cannot approve a plan.
4. Say **Stop listening** to return to wake-word mode. The microphone remains active for wake detection. Use **Pause and show** in the tray or click **Stop** to switch off the microphone. After unclear speech or a failed command, unified mode drops the failed command and listens for a new request for up to two minutes. Pending approvals are discarded. It never repeats the failed action automatically. Manual stop, a Windows lock, expired authentication and hardware failure pause listening. The one-hour listening limit applies to single-session sign-ins. A new listening session starts with empty context.

Checkbox settings persist per Windows user in `%LOCALAPPDATA%\AgentOS\Jarvis\preferences.json`. Only preferences are saved there. Sign in after launching the companion to begin listening. Quick launch starts off until selected. Local memory disables cloud routing. Unified mode accepts natural wording such as “Could you pull up YouTube for me?”, “I want to watch Sidemen Hide and Seek” and “Turn it down please”. If a recognized desktop request misses the exact command parser, Jarvis asks local Qwen to propose a plan. Only one eligible app, search, video, calculation or media control can run under Quick launch. To force planning manually, disable unified mode and select **Plan with local Qwen**. Ordinary replies show only the answer. Ask “why” or “explain” for more detail. **Test Groq** still shows the provider and route for troubleshooting. Chat has no tools and never confirms a plan. For optional cloud routing, restart the API with `.\start.ps1 -Jarvis -GroqFallback`, enter the key at the masked prompt and enable **Auto routing** in conversation mode. Complex questions may go directly to Groq. Eligible local failures may trigger a hosted retry. The question and up to three previous exchanges can leave your computer. Keep routing off for sensitive conversations. Local chat turns bypass run history. The last visible exchange remains on the form until cleared or replaced.

### Interrupting speech and remembering conversations

### Screen and playback commands

With Quick Launch enabled, press F8 or wake Jarvis and keep the target browser in front. The API authorizes one screen action per request and records the action name. A short-lived Windows UI Automation helper reads the current accessibility tree on demand. No screenshot or page contents go to a model. The spoken summary can reveal page titles, links and button names to people nearby. Hold Escape before a control is selected to cancel. Changing the foreground window or page during an action also stops further interaction.

| Voice command | Result |
| --- | --- |
| What's on my screen? | Reads the foreground app, accessible Brave or Chrome page title, selected visible links and buttons, and available YouTube playback state. Other apps provide limited window information. |
| Pause the video / Resume the video | Controls the Windows active media session, including background playback where supported. |
| Click pause / Click play | Targets the visible YouTube player in Brave or Chrome. |
| Turn on captions / Turn off subtitles | Checks the caption state on the current video. Availability depends on the video. |
| Set quality to 720p / Set quality to Auto / Set quality to highest | Selects an offered resolution or automatic mode. Highest skips Premium options. |
| Enter full screen / Exit full screen | Uses the player control when visible. |
| Go back / Previous page | Uses the active Brave or Chrome browser history. Go back 10 seconds still rewinds the active media player. |\n| Scroll up / Scroll down / Scroll to the top / Scroll to the bottom | Scrolls the active Brave or Chrome webpage where Windows exposes page scrolling. During the same voice conversation, say “again”, “keep scrolling” or “do it again” after a successful scroll up or down. Each request scrolls one page. Another command or standby clears the direction. |
| Play second / Play the third one / Open the fifth video | Selects a standard video from the top of the current YouTube search, even after scrolling. Supports positions 1 through 5. |
| Play the one called Weirdest Place | Looks for a unique matching phrase in visible YouTube search titles. After a voice scroll, you can also say “Play Weirdest Place” or just “Weirdest Place” on the next turn within two minutes. A bare phrase needs at least two words and eight characters. Jarvis checks the screen again before clicking, prefers a full title over a partial match, and asks for more words if multiple titles match. If a title is missing after a voice scroll, use “Search YouTube for …” to start a new search. |
| Close it / Close the video | Closes only the current YouTube watch tab. |
| Type Ludwig in YouTube search | Fills an empty YouTube search field. Say “Click search” separately to submit. YouTube can use typed text for suggestions. |
| Increase brightness / Decrease brightness by 15 percent | Adjusts the supported built-in screen by 10 points by default, within 1–100. |
| Increase volume / Lower volume by 10 percent | Adjusts Windows output by 5 points by default, within 0–100. |

The pointer moves to verified controls, then the helper uses accessibility actions. Supported YouTube controls require English labels. Protected fields, arbitrary mouse coordinates, other websites' forms and general keyboard input are outside this interface. If the control is unavailable or ambiguous, no substitute click is attempted. Changes to the player menu may leave the menu open. If manual approval is enabled, return focus to the intended browser before the screen action runs.

For **Live captions**, right-click the Jarvis tray icon during an active listening session and choose **Live captions**. Press F8 or say the wake phrase, pause for the greeting, then speak. After speech starts, the companion streams local microphone packets roughly every 120 ms into offline Windows English dictation. The status line shows provisional words as Windows recognizes them. Jarvis prepares a local route for each draft and reuses it only on an exact final match. No preview triggers tools, API calls, or browser navigation. Faster-Whisper Small checks the final wording. Windows dictation availability and CPU load affect update speed. Short commands may finish before a preview appears. Audio containing the wake phrase itself and approval prompts do not produce previews. Partial text never enters chat, memory, or the command planner. Jarvis can start its full transcription during a pause and discards that early result if speech resumes. The standalone microphone test uses rolling Whisper previews instead of Windows dictation. Standby keeps audio in the speech process except for the existing local wake probe.

Enable **Listen during speech** before starting unified mode. While Jarvis speaks, a local Windows English recognizer accepts four phrases. **Stop** or **Jarvis stop** cuts off speech and returns to the normal listening cycle without waiting for the remaining chat stream. **Jarvis stop listening** or **Stop listening** ends the conversation and returns to wake-word mode. The **Skip** and **Stop** buttons work without voice interruption enabled. Use headphones if speaker audio interferes. During playback Jarvis requests single-channel acoustic echo cancellation from the Windows Voice Capture DSP, using Windows audio endpoints independently of the selected Whisper microphone. The tray tooltip indicates whether echo cancellation is active or the standard interruption microphone is in use. If DSP setup fails Jarvis tries the ordinary Windows default input. Say **Stop**, then wait for listening to resume before asking your next question. Full questions spoken over the reply are not transcribed.

Run `.\jarvis.ps1 -Check` for synthetic caption and interruption tests without microphone access. `.\jarvis.ps1 -CheckEcho` briefly opens the Windows capture device and checks the audio path to the recognizer. It does not measure echo reduction, save audio or run commands.

Select **Local memory** before listening to store up to 100 successful question and answer pairs in local PostgreSQL. Jarvis uses two recent exchanges and up to two older keyword matches when the history is long. Up to 16 short personal statements stay in a separate profile even when their chats expire. Try “Call me Vishal”, “My favorite programming language is Python”, “I prefer short examples” or “Remember that I study robotics”. A new name or favorite for the same category replaces the previous profile entry. Older statements can remain in chat history until cleared or rotated out. Use **Review** to inspect both. This setting disables Groq and only uses Qwen. The text survives closing the companion and restarting the API. Local memory starts off and remembers your choice after restarting. Unchecking it leaves saved exchanges in place. Avoid entering secrets. Audio and desktop commands are excluded.

Double-click the tray icon to pause. **Review** shows stored text and **Clear** asks before deleting all chats and preferences. Clear does not turn off future saving. Skipping playback leaves the generated answer in memory.

### Daily work and study

See [Connect Calendar, Spotify and YouTube](CONNECTIONS.md) for account setup, saved playlist nicknames, playback requirements and disconnection. Only the three greeting commands request calendar events.

The native companion supports **Add task revise arrays**, **List my tasks**, **Complete task 1** and **Reopen task 1**. Use the number Jarvis reads back. These tasks persist in PostgreSQL independently of chat memory. Jarvis reads up to five pending tasks at a time. Only **Good morning**, **Good afternoon** or **Good evening** trigger a spoken briefing with the date, time and optional weather and India news. **Open my calendar** opens Google Calendar separately.

Optional briefing settings live outside the repository in `%LOCALAPPDATA%\AgentOS\Jarvis\briefing.json`. Set `Current` and `Next` to objects with `Name`, `Latitude`, and `Longitude`. Set `SwitchDate` to a YYYY-MM-DD date at midnight India time and `IndiaNews` to a boolean. On request, [Open-Meteo](https://open-meteo.com/) receives rounded city coordinates and [BBC India](https://feeds.bbci.co.uk/news/world/asia/india/rss.xml) supplies headlines. No task titles are sent to these feeds.

Say **Let's start working**, **Start my workday**, or **Start my morning routine**. Jarvis opens this AgentOS checkout in VS Code and launches GitHub, Google Calendar and LeetCode in Brave. It reads up to five of today's pending tasks, including overdue and undated work, and starts a 25-minute focus timer if the session timer is free. An existing timer stays in place. Say **Check my timer** or **Cancel timer**. Add **in Chrome** to the routine to change browsers for one session. Quick launch skips confirmation only when the full routine matches your settings. Weather and news remain greeting-only.

Run `.\work-routine.ps1` to view the profile. For example, `.\work-routine.ps1 -Minutes 50 -Tabs GitHub,ChatGPT,'Google Calendar'` changes it for the next invocation. Choose 1–180 minutes and one to three distinct tabs from GitHub, Google Calendar, LeetCode, ChatGPT, Gmail, Google Drive, Stack Overflow, Go docs, Python docs or Docker docs. The profile is stored in your Windows account under `%LOCALAPPDATA%\AgentOS\Jarvis\work-routine.json`.

**Search Spotify for jazz** opens Spotify search. **Open my playlists** opens your playlist collection. Use existing media controls for playback.

For practice, ask **Interview me on Go concurrency** and answer during the follow-up window. For debugging, type **Explain this error** followed by the error message. Only share code you intend the selected provider to see. Jarvis cannot see your editor.

### Speech performance

Jarvis automatically tries the local NVIDIA GPU for Faster-Whisper Small using INT8/FP16. It warms the model with silence and falls back to CPU INT8 when acceleration is unavailable. A runtime GPU failure retries the utterance once on CPU. The speech subprocess can use the existing CUDA 12 libraries from the standard per-user Ollama installation. No new packages are required. To prefer CPU for battery life or GPU memory, set `$env:JARVIS_SPEECH_DEVICE='cpu'` before launching Jarvis.

Run `powershell.exe -NoProfile -File .\apps\windows\benchmark-speech.ps1` to measure warm decoder latency for ten synthetic commands at three speaking rates. It opens no microphone and executes no commands. The p50 and p95 exclude microphone endpoint detection, API approval, app startup and speech playback. Use `.\jarvis.ps1 -Check` for offline companion tests. Short, confident controls such as "Scroll down" or "Go back" can finalize after 300 ms of detected quiet. Voice detection, decoding and execution add time. Ordinary live commands allow at least 720 ms when a transcript is available, with longer pauses for long turns. An unfinished phrase like "Search YouTube for" can wait up to 1.5 seconds for more speech. A pause earlier in the turn increases the next wait for that turn only. New speech discards the provisional result. Timing is heuristic and depends on microphone noise, transcription quality and how quickly decoding finishes. Partial transcripts never execute commands.

### Price comparisons and expense history

Say "Set my monthly budget to 10,000 rupees", "How much is left in my budget?" or "Remove my budget". The limit repeats each month. Spending starts fresh at midnight India time on the first day. Recording an expense gives a spoken warning when crossing 80%, reaching the limit or going over. A large purchase gives the highest applicable warning. Removing the limit preserves all expenses.

"Where did my money go this month?" groups recorded descriptions using keywords for food, transport, bills, health, education, entertainment, shopping and other. This includes older expenses. Use specific descriptions such as "metro" or "lunch" for better classification.

"Track the price of Logitech B170" or "Let me know when Logitech B170 gets cheaper" adds a background watch. "List price watches" gives the last matched prices. "Stop tracking Logitech B170" removes the watch. Use the same product name and include a model number. Up to ten watches are supported. Each sends the query to Amazon India and Flipkart, first on a background poll and then about every six hours while signed in. Checks run one at a time. Each store's first matching title becomes its reference. Later lower prices on that title generate a tray notification and a queued spoken alert. Missing results, changed titles and store blocks can delay updates. Last observed prices may be stale. Quick Launch allows nearby voices to change these settings.

With Unified voice enabled, say "Compare prices for Logitech B170". This sends the product query to Amazon India and Flipkart in a disposable Brave session using the existing Playwright installation. Jarvis compares the lowest listed rupee price among up to 40 sampled cards per store containing all requested words. Include a model number and variant. Delivery charges, discounts and exact variant equivalence are unverified. Site changes or access restrictions may leave one or both prices unavailable. No purchase is made.

Say "I spent 150 rupees on lunch", "Log an expense of 25.50 for tea", "How much did I spend today?", "Show my expenses yesterday" or "How much have I spent this month?". Use digits and a short description. Each statement adds a separate entry under your signed-in account in local PostgreSQL. Totals use India time and include up to four recent descriptions in the spoken response. Quick Launch permits nearby voices to log and read expenses. Turn it off to review each request. The ledger is separate from Sheets and bank accounts.

### Personal voice routines

In unified mode, try "Start my day", "Time to relax", "Plan my evening", "Start interview preparation" or "Set up my coding environment". Say "List my routines" or "Show routine start my day" to review them.

Say "When I say start my evening, open Gmail and Chess". Listen to the readback and say "Confirm routine" within 60 seconds or "Cancel routine". Saving does not run the routine. Say "Start my evening" to run it. Teach the same name again to replace it or say "Delete routine start my evening" and confirm.

Use a name beginning with start, set up, time for, time to, plan, prepare, my, begin or get ready for. Use two to five steps beginning with open. Supported destinations include my project, VS Code, AgentOS, GitHub, LeetCode, Google Drive, Google Calendar, Gmail, YouTube, Chess, ChatGPT, news, anime, NetMirror, downloads, Notepad and Calculator. Optionally finish with "review my tasks" and "start a 25 minute focus timer".

Everyday presets also include "Start my morning update" (News and Gmail), "Start entertainment" (YouTube Music and YouTube), "Start shopping" (Amazon India and Flipkart), "Start my workout" (home workout results and Calendar), "Start expense tracking" (Sheets and Calculator), "Plan my trip" (Maps, Travel and Calendar), and "Get ready for bed" (Calendar and today's tasks). These open tools for manual use. Shopping does not compare prices automatically and Sheets does not enter transactions.

The workout and bedtime routines add a one-time local reminder after 20 and 15 minutes respectively. You can end a custom launch list with "and remind me to drink water in 30 minutes", "and remind me to stretch in 10 minutes" or "and remind me to wind down in 15 minutes". Use 1 to 180 minutes. These share the session timer with focus mode. Existing timers stay active and closing Jarvis clears the timer.

Up to 30 routines are stored as device preferences in `%LOCALAPPDATA%\AgentOS\Jarvis\voice-routines.json` after the first edit. They are shared within this Windows profile. Run requests use the authenticated desktop preview and confirmation flow. Quick Launch permits nearby voices to run supported routines.

### Multi-app voice commands

Try "Open VS Code, GitHub and LeetCode" or "Open my project, GitHub, review my pending tasks and start a 25 minute focus timer". Quick Launch supports two to five distinct fixed launch destinations or a combination ending with today's task list. A final focus timer can run for 1 to 180 minutes. It starts after the earlier requests succeed and leaves an existing timer alone.

Keep Quick Launch off to review the steps before execution. Nearby voices can trigger these lists when it is enabled. A launch request confirms Windows accepted the request. The app may still be loading. A failure skips later steps and leaves earlier launches in place.

### Persistent Windows controls

The native Jarvis API warms one hidden Windows PowerShell helper at startup to avoid recompiling UI Automation and audio controls for every request. The API sends only validated controls over private process pipes after authorization and audit. No additional network port is needed. Each action resolves the current foreground window or device again. OCR and vision remain on demand.

If the helper times out or returns an invalid response, the API discards it. A later request starts a fresh helper. Jarvis never automatically repeats an action with an unknown outcome. Inspect the desktop before retrying. Restart the API after changing the Windows helper or its compiled control code.

For a read-only Windows benchmark, run `$env:TEST_WINDOWS_ENGINE='1'` and `go test -run TestWindowsEngine -v -count=1` from `apps/api`. This measures media endpoint checks and pipe recovery without changing playback or volume.

### Verified visual commands

On YouTube search results, say "Scroll down", "Open the third one", "Go back", then "Find something more recent". After Jarvis scrolls or returns to results, positions count visible standard video titles. The recent command keeps the query and selects YouTube's This week filter. Jarvis checks a local fingerprint of the page and visible video order for up to two minutes in the same session. If it changes, review the active tab before trying again.

For a single voice command on Google or YouTube in Brave or Chrome, say "Search here for graph algorithms" or "Type graph algorithms in the search box and click search". This submits the query to the active site. Start with an empty search field. Jarvis checks the field before submitting and checks the resulting URL. If verification fails, check the tab before repeating the request.

With the intended window in front, try "Click the new tab button" in Brave or Chrome. On Google or YouTube, say "Click the search box", "Type graph algorithms in the search box", then separately "Click search". Jarvis checks the results URL against the query. On YouTube, "Click the pause button" and "Click the play button" check the resulting player control. For a blank Windows Notepad editor, try "Type meeting notes in Notepad". Text entry requires a writable Windows accessibility value, accepts a single short line of up to 100 characters with basic English punctuation, and never presses Enter.

Quick Launch lets nearby speech trigger these actions. Keep the target visible. Jarvis moves the pointer to the accessible control and checks for obstructions. Hold Escape during the movement to cancel. If verification fails, inspect the window before retrying because the action may already have occurred. Only supported controls are eligible. Screen analysis cannot supply coordinates or authorize actions.

**Read my entire screen** uses Windows OCR. **What is on my screen?**, **Explain the error on my screen** and **Look at my screen and tell me where to click** also use local Ollama. Install the visual model once with `ollama pull qwen3-vl:2b` and use the native Windows API with the worker virtual environment. This model adds image interpretation to OCR. The first answer can take longer while it loads.

Each explicit request captures the visible desktop across all displays once (40 megapixel limit). Quick Launch allows nearby voices to request it hands-free. Hide sensitive material first. OCR can speak private text aloud. Jarvis shows up to 20,000 characters and reads up to 1,200. Analysis uses a reduced image and the first 1,700 OCR characters. Small text and diagrams can be misread. Zoom in and ask again. Images stay in memory on the laptop. Jarvis excludes screen content from chat history, cloud routing and audit payloads. Screen answers cannot trigger actions. Use a separate supported command for controls.

**Set brightness to 40 percent** uses the built-in display if supported. **Minimize all windows** and **Restore windows** use Windows Explorer. **Take a screenshot** requires confirmation and saves a PNG of the primary screen under Pictures in Jarvis Screenshots. Check the screen for private information first.

In unified mode, say **Hey Jarvis** before a new request. Typed requests work too.

| Example | Result |
| --- | --- |
| Open AgentOS in VS Code | Opens the local project folder |
| Open my downloads | Opens the Downloads folder in Explorer |
| Search GitHub for Go job queues | Searches public repositories |
| Find two sum on LeetCode | Opens the problem search |
| Search Stack Overflow for Python type hints | Opens search results |
| Open Go docs / Python docs / Docker docs / PostgreSQL docs | Opens the documentation |
| Open my calendar / Gmail / Google Drive / ChatGPT | Opens the website in Brave, or add “in Chrome” |
| Check my battery / Check disk space | Reads Windows battery or system drive status locally |
| What time is it / What's today's date | Reads the local clock |
| Start a focus session / Start a short break | Starts a 25-minute or 5-minute timer |
| Remind me to stretch in ten minutes | Sets a local reminder |
| Check my timer / Cancel my timer | Reports time remaining or cancels |

The companion supports one countdown at a time, from one second to 24 hours. It uses a sound and tray notification. Keep the companion running. Closing it discards the countdown, and a locked or sleeping laptop delays alerts. Reminders do not create calendar entries. Website shortcuts only open pages and send any requested search terms to the selected site.

### YouTube and Windows media controls

Say “Open YouTube and play Sidemen Hide and Seek” or “Play the video titled Sidemen Hide and Seek” to search for a title and open the first eligible video. Searches use an isolated profile so the ranking can differ from your signed-in results. “Search YouTube for Sidemen Hide and Seek” displays the results without choosing one. Quick launch allows a spoken play request to send its search terms to YouTube without a second click.

Say “Open Calculator and calculate 6 into 8 plus 4” to launch Windows Calculator and hear the result in unified mode. Jarvis displays the answer in its own window. “Calculate 6 times 8 plus 4” leaves Calculator closed. Use digits with plus, minus, into, times or divided by. Products and divisions are evaluated first.

In unified mode, say “Hey Jarvis, can you open YouTube and play a Sidemen video?” Jarvis looks for the named channel and opens its first eligible upload in Brave. Add “in Chrome” to override. Try “Play a video from @Sidemen” for a precise handle.

Say **Hey Jarvis** before each new control after a launch. With **Quick launch** enabled a single supported control can run without another click. Anyone nearby can trigger it. Otherwise check the preview and confirm. Close competing players if Windows targets the wrong session.

| Request | Effect |
| --- | --- |
| Pause the video / Resume the video | Pause or play the active Windows media session |
| Skip this video / Previous video | Next or previous item if the player supports it |
| Fast forward / Rewind | Seek ten seconds if the player exposes a seek range |
| Volume up / Volume down | Change the default Windows output by five percentage points |
| Set volume to 35 percent | Set the default output level between 0 and 100 |
| Mute / Unmute | Mute or unmute the default Windows output |

Volume changes affect other applications too. Playback commands use Windows media sessions and cannot bypass ads or force a player to support skipping. The companion’s **Skip** button only interrupts Jarvis’s own spoken reply.

### Microphone troubleshooting

Use `.\jarvis.ps1 -ListMics` to see input devices. If the default is wrong, try `.\jarvis.ps1 -TestMic -Microphone 1` with the ID of a microphone from that list. Pass the same ID to `.\jarvis.ps1 -Microphone 1`. Avoid stereo mix and speaker loopback devices. Check Windows microphone permissions, pause other listeners and try again close to the microphone. IDs can change after reconnecting devices.

While armed, voice activity triggers local transcription of nearby speech to check for the wake phrase. The companion discards unrelated transcripts, keeps audio in memory and does not send it to a cloud service. English recognition can still mishear names and accents. Watch the transcript before asking Qwen to plan.

## Optional Groq for agents

Use `.\start.ps1 Watch` by default. For eligible text runs, start the worker instead with `.\start.ps1 Watch -GroqFallback` and enter a key at the masked prompt if one is not already configured. Select **Allow Groq fallback** in the agent run form and review the consent checkbox. The first call remains local. An eligible transient failure or rate limit can trigger one hosted retry. This does not accelerate a slow successful answer, cover timeouts or enable Groq for desktop planning, files, audio or tool calls. See [eligibility and data sent](API.md#optional-groq-fallback).

## Jarvis desktop commands

Use Windows and the [development dashboard](#local-dashboard). Stop the previous native API with Ctrl+C and run `.\start.ps1 -Jarvis` from the repository root. Keep the web terminal running or start it with `.\start.ps1 Web`. Sign in at [localhost](http://127.0.0.1:5173) and select **Jarvis** in the sidebar. These commands work without a worker or Ollama. Start the API without the switch to disable them. Docker, the restricted demo and the Phase 1 ZIP cannot control the desktop.

Type a command, select an example or choose **Enable Hey Jarvis** and say “Hey Jarvis, open Calculator.” Voice input replaces the command in this panel. Select **Preview command**, check the exact app and destination, then **Confirm launch** within one minute. Cancel discards the preview in the dashboard. Use **Agents → Run** for conversations instead.

| Example | What opens |
| --- | --- |
| Open Calculator / Open Notepad / Open Chrome | The named Windows app |
| Search Google for C++ tutorials | Google results in Brave |
| Open YouTube and search for piano lessons | YouTube search results |
| Open YouTube channel @NASA | Videos tab for that handle |
| Search channel @NASA for space walks | Search within that channel |
| Play followed by a YouTube watch, Shorts or youtu.be link | The video page, without tracking or playlist parameters |

Try “Open YouTube and play a video of Khan Academy” for a recent upload or “Open YouTube and play algebra from Khan Academy” for a topic. Jarvis searches public YouTube channel cards by normalized name or handle and checks that channel’s videos or search page. If a channel name fails or is ambiguous, specify its exact @handle. YouTube receives the channel name and any topic. Playback depends on browser autoplay and sign-in settings.

Jarvis uses Brave by default. Add "in Chrome" to request Chrome explicitly. This leaves your Windows default unchanged. Try "Search YouTube for piano lessons then play the second video" or "Play the latest video from @NASA". Review the query and rank before confirmation. Selection requires installed web dependencies (`npm.cmd ci --prefix apps/web`). A temporary browser profile finds eligible videos ranked first through fifth. Results may differ from your signed-in feed. The selected watch page opens in the regular browser. Consent screens and playback settings may require interaction.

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
