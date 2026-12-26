# Connect personal accounts to Jarvis

Run `.\connect.ps1 Status` before and after setup. It checks for Go, Brave, saved credentials and playlist nicknames locally. A saved credential does not guarantee that the provider still authorizes access. The status check does not display secrets or contact any provider.

Run these commands from the AgentOS project root in a separate PowerShell window. Leave the API and companion running. Connections are independent and optional. Keep credentials out of chat, Git and screenshots.

## Saved YouTube playlists in Brave

1. In Brave, sign in to the YouTube account that can see the playlist. Open the playlist and start its first song. Copy the browser address containing both `watch?v=` and `&list=`.
2. Run `.\connect.ps1 Playlist`. Enter a nickname such as **Study** and paste the address at the next prompt. Only the starting video ID and playlist ID are retained in a local URL. Repeat for other lists.
3. Say **Hey Jarvis, play my Study playlist on YouTube**. YouTube handles subsequent songs. Playback can require clicking Play if Brave blocks autoplay. Check the playlist queue, account, repeat and shuffle settings in YouTube.

Use `.\connect.ps1 Playlist -Disconnect` to remove a nickname. A nickname takes priority over a matching playlist on your YouTube account.

## Google Calendar and optional YouTube library

1. Create or select a [Google Cloud project](https://console.cloud.google.com/). Enable [Google Calendar API](https://console.cloud.google.com/apis/library/calendar-json.googleapis.com) and, if you want automatic lookup of playlists you own, [YouTube Data API v3](https://console.cloud.google.com/apis/library/youtube.googleapis.com).
2. In Google Auth Platform configure the consent screen and add your Google account as a test user if the app is in testing. Under [Clients](https://console.cloud.google.com/auth/clients), create a **Desktop app** OAuth client and download the JSON outside the repository.
3. Run `.\connect.ps1 Calendar`. Enter the full local path of the downloaded JSON. Approve read-only event access in Brave and wait for PowerShell to report a successful connection.
4. Optionally run `.\connect.ps1 YouTube` with the same JSON and approve read-only YouTube access. Say **Play my Study playlist on YouTube**. Automatic lookup matches an exact playlist name ignoring case and spacing, searching up to 250 playlists you own. For playlists saved from other channels use a nickname instead.

**Good morning**, **Good afternoon** and **Good evening** include up to four all-day, ongoing or upcoming primary-calendar events through midnight India time. Titles marked private are spoken as Busy. People nearby can hear other titles. These titles go to local speech output, outside model chat and conversation memory. If the account is disconnected, the existing briefing still works.

## Spotify

1. Create an app in the [Spotify developer dashboard](https://developer.spotify.com/dashboard). Select Web API and save this exact redirect URI, including the port and path.

   `http://127.0.0.1:18763/callback`

2. Run `.\connect.ps1 Spotify` and enter the **client ID**. No Spotify client secret is required. Approve playlist and playback permissions in Brave.
3. Use Spotify Premium and make the intended computer the active Spotify device by playing a track there. Say **Play Yellow by Coldplay on Spotify**, **Play my Study playlist on Spotify** or **Play music on Spotify** to resume.

The player targets the active unrestricted Spotify computer, which may be another computer signed in to your account. Playlist lookup checks up to 250 entries. Without direct playback, Jarvis opens the track, playlist or search page in Brave. Add **in Chrome** to change the browser fallback. Use **Search Spotify for jazz** for search only.

## Privacy and removal

OAuth uses a temporary loopback callback with state and PKCE. Windows protects refresh credentials under the current Windows account in `%LOCALAPPDATA%\AgentOS\Jarvis`. Playlist nicknames and sanitized URLs are stored there in plain text. Keep unlisted playlist addresses private. Connections are local to this Windows account. Jarvis never asks for a provider password.

Run `.\connect.ps1 Calendar -Disconnect`, `.\connect.ps1 YouTube -Disconnect` or `.\connect.ps1 Spotify -Disconnect` to remove local credentials. Revoke the app in the provider account settings to withdraw remote authorization. Repeat setup if consent expires.

Provider references include [Google desktop OAuth](https://developers.google.com/identity/protocols/oauth2/native-app), [Calendar events](https://developers.google.com/workspace/calendar/api/v3/reference/events/list), [YouTube playlist ownership](https://developers.google.com/youtube/v3/docs/playlists/list), [Spotify PKCE](https://developer.spotify.com/documentation/web-api/tutorials/code-pkce-flow) and [Spotify playback](https://developer.spotify.com/documentation/web-api/reference/start-a-users-playback).

## Scheduled reminders

Use **Remind me to study today at 5 PM**, **Remind me tomorrow at 9 AM to call home** or **Add task revise arrays at 17:30**. Explicit clock times use India time. Without a date the next occurrence wins. Relative requests like **Remind me to stretch in 10 minutes** remain local session timers.

**List my tasks for today** includes overdue and undated work. **List tomorrow's tasks** shows scheduled tasks for tomorrow. **Complete task 2** stops pending alerts. **Reopen task 2** restores the task without repeating an already delivered notification. Tasks persist until completed.

The signed-in Windows companion checks every five seconds and shows a tray alert with a chime when unlocked. It also reads reminder titles aloud, including short session reminders. Nearby people can hear them. Speech waits for active requests and approvals to finish. Jarvis pauses wake listening while speaking and resumes it afterward if it was active. If offline, scheduled reminders catch up after sign-in. Single-session sign-ins expire after eight hours. Remembered sessions renew automatically. Windows notification settings can suppress popups. A lost acknowledgement can result in a repeated alert.

### Two-way Google Calendar sync

Run ` .\connect.ps1 CalendarWrite` with the same Desktop JSON and account used for Calendar. This separately authorizes access to events on calendars you own. Jarvis sends the title and time of new clock reminders to your primary calendar as private, free, ten-minute events with a popup at the start. Quick launch lets nearby voices create and complete these without confirmation. Google notifications depend on device settings.

Completion removes the Jarvis event. Reopening creates a new event. Say **Sync task 2** after connecting or if a sync failed. Run `.\connect.ps1 CalendarWrite -Disconnect` to stop future writes. Existing events remain.

While signed in and unlocked, Jarvis checks the primary calendar about once a minute. The first successful seven-day read establishes a quiet baseline. Later reads announce new events, changes to the title, location or time, and events removed from that window. Private event titles stay hidden. External event titles are spoken locally and excluded from the saved comparison data. Appointments stay separate from tasks. Ask **What's on my calendar tomorrow?** or **Read my schedule for today** for a fresh read of up to four events.

For reminders created by Jarvis, phone edits to the title or time update the local task. A confirmed Google cancellation stops the local reminder. Recurring reminders follow the next available Google occurrence while retaining their original local repeat rule for offline use. Keep timed reminders as timed events. Jarvis checks up to six linked tasks per cycle, oldest checks first. Calendar reads are limited to four pages of 250 events and a partial read never replaces the baseline.

## Repeating reminders, snooze and proactive alerts

- **Remind me to exercise every day at 7 AM**, **Remind me every weekday at 9 AM to check email**, or **Remind me to submit my report every Friday at 5 PM**. Times use India time. Weekly without a named day repeats on the weekday of the first occurrence.
- After an alert, **Snooze for 10 minutes** or **Remind me again in 1 hour** repeats the reminder locally. **Snooze task 3 for 15 minutes** targets an already delivered scheduled reminder. Snooze accepts 1 minute through 24 hours. It does not move Google Calendar events. Short session reminders still need the companion to stay open.
- **Stop reminder 3** or **Complete task 3** ends the entire series and requests removal of its synced Calendar event. Google Calendar write access creates one recurring event per series. A missed series produces one catch-up alert, then advances to the next future occurrence.
- Timed events within the next ten minutes trigger a popup and speech. All-day events can produce change notices but do not get ten-minute warnings. Declined and cancelled events are excluded from meeting alerts. Nearby people can hear spoken titles.
- Between 6 PM and 9 PM IST, Jarvis gives one daily count of unfinished undated and due tasks when any are pending. Weather and news still require a greeting. Alert deduplication stores a per-user occurrence fingerprint and expiry in PostgreSQL, without meeting titles.

## Jarvis at Windows sign-in

Run these commands from the AgentOS directory after completing local setup.

- `.\jarvis-startup.ps1 Enable` installs a shortcut named **AgentOS Jarvis** in the current user's Windows Startup folder.
- `.\jarvis-startup.ps1 Status` checks the shortcut, local API and companion.
- `.\jarvis-startup.ps1 Run` launches now or reuses the running assistant.
- `.\jarvis-startup.ps1 Disable` removes this installation's shortcut and leaves running apps alone.

The launcher waits up to 120 seconds for Docker Desktop and then up to 150 seconds for the native Jarvis API. It uses the same local database setup and migration path as `.\start.ps1 -Jarvis`. The dashboard, worker and Groq key prompt are separate. The companion restores a remembered Jarvis session and listens for the wake phrase, or shows the sign-in screen if enrollment is needed. No operator password is saved by the launcher. Disable startup before moving the repository and enable it again from the new location.

## Google Calendar voice commands

Use the same CalendarWrite connection and sign in to the Windows companion. Enable Unified voice. Try these commands one at a time.

- **Create an event called DSA Practice tomorrow at 5 PM for 45 minutes.**
- **Reschedule DSA Practice to tomorrow at 7 PM.**
- **Cancel the event called DSA Practice tomorrow at 7 PM.**

Wait for the preview to finish. Say **Confirm calendar** within the follow-up window to authorize that change, or **Cancel** to discard it. A typed request uses **Confirm plan**. Quick launch never skips this check. The voice phrase is not speaker authentication. Anyone within microphone range could answer.

New events use the primary calendar, India time and a 30-minute default. Specify today, tomorrow or a weekday. A time alone selects the next occurrence when creating, or keeps the original date when moving. Creation doesn't add guests. Jarvis searches upcoming timed events for the next 30 days by title. Add the original date and time to disambiguate. A unique original time also works without a title. Moving preserves duration. Calendar changes apply to a single occurrence you organize. Google can notify existing guests. All-day edits and whole-series changes should be made in Google Calendar. Manage linked Jarvis reminders with their task numbers.


### Remembered Windows login

Leave **Remember me and listen at startup** selected and enter the operator password once. Windows protects the rotating renewal credential under the current user in `%LOCALAPPDATA%\AgentOS\Jarvis\login.dpapi`. PostgreSQL stores only credential hashes and expiry times. The desktop credential is restricted to Jarvis routes. One remembered desktop is supported per operator. Enrolling again replaces the old device.

Jarvis renews after seven hours, before the eight-hour access limit. After 30 days without renewal, a revoked device or a lost credential file, sign in again. Automatic login starts the microphone on launch. Nearby voices can trigger Quick launch. Keep Windows locked when away. A manual pause stays paused across lock and unlock. Exit keeps your enrollment. **Sign out and forget** removes the local credential and requests revocation. If offline, the server cannot confirm revocation. Re-enroll when online to replace the previous credential.
