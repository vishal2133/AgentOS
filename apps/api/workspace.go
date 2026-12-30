package main

import (
	"agentos.local/api/internal/connected"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const workspaceName = "JarvisWorkspace"
const maxNote = 16 * 1024

type desktopStep struct {
	edit       *connected.CalendarEdit
	Recurrence string `json:"recurrence,omitempty"`
	Minutes    int    `json:"minutes,omitempty"`
	Due        string `json:"due,omitempty"`
	desktopAction
	Control   string `json:"control,omitempty"`
	Channel   string `json:"channel,omitempty"`
	Topic     string `json:"topic,omitempty"`
	Pick      int    `json:"pick,omitempty"`
	Operation string `json:"operation,omitempty"`
	Path      string `json:"path,omitempty"`
	To        string `json:"to,omitempty"`
	Text      string `json:"text,omitempty"`
}
type stepReport struct {
	Status string `json:"status"`
	Output string `json:"output,omitempty"`
}

var separator = regexp.MustCompile(`(?i),? +(?:and +)?then,? +|\r?\n`)
var greeting = regexp.MustCompile(`(?i)^hey jarvis,? +`)
var simpleName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9 _-]{0,59}$`)
var fileCommand = regexp.MustCompile(`(?i)^(create folder|list files in|create note|create file|read file|read note|copy file|copy note) (.+)$`)
var contentSep = regexp.MustCompile(`(?i) (?:saying|with text) `)
var copySep = regexp.MustCompile(`(?i) to `)
var spokenFolder = regexp.MustCompile(`(?i) in (?:folder )?`)
var spokenCreate = regexp.MustCompile(`(?i)^create (?:a )?(folder|file|note) (?:called |named )?`)

func safeName(name string) bool {
	return simpleName.MatchString(name) && filepath.IsLocal(name) && strings.TrimSpace(name) == name
}

func notePath(input string) (string, bool) {
	if !strings.ContainsAny(input, "/.") {
		if pair := spokenFolder.Split(input, 2); len(pair) == 2 {
			input = pair[1] + "/" + pair[0]
		}
	}
	parts := strings.Split(input, "/")
	if len(parts) > 2 || len(parts) == 2 && !safeName(parts[0]) {
		return "", false
	}
	name := parts[len(parts)-1]
	ext := filepath.Ext(name)
	if ext == "" {
		input += ".txt"
	} else if !strings.EqualFold(ext, ".txt") && !strings.EqualFold(ext, ".md") {
		return "", false
	}
	return input, safeName(strings.TrimSuffix(name, ext))
}

func parseStep(s string) (desktopStep, bool) {
	var step desktopStep
	if s == "" || utf8.RuneCountInString(s) > 240 || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return step, false
	}
	s = greeting.ReplaceAllString(s, "")
	s = animeRequest.ReplaceAllString(s, "Open anime$1")
	s = spokenCreate.ReplaceAllString(s, "create $1 ")
	if !contentSep.MatchString(s) {
		s = strings.TrimSuffix(s, ".")
	}
	if strings.EqualFold(s, "list files") {
		return desktopStep{Operation: "list"}, true
	}
	if step, ok := visionStep(s); ok {
		return step, true
	}
	if step, ok := taskStep(s); ok {
		return step, true
	}
	m := fileCommand.FindStringSubmatch(s)
	if m == nil {
		if step, ok := screenStep(s); ok {
			return step, true
		}
		if activeSearch.MatchString(spokenRequest.ReplaceAllString(strings.TrimRight(s, ".?!"), "")) {
			return desktopStep{}, false
		}
		if step, ok := musicStep(s); ok {
			return step, true
		}
		if step, ok := systemStep(s); ok {
			return step, true
		}
		if step, ok := calculationStep(s); ok {
			return step, true
		}
		if step, ok := mediaStep(s); ok {
			return step, true
		}
		if step, ok := videoStep(s); ok {
			return step, true
		}
		app, ok := parseDesktop(s)
		return desktopStep{desktopAction: app}, ok
	}
	arg := m[2]
	switch strings.ToLower(m[1]) {
	case "create folder":
		return desktopStep{Operation: "mkdir", Path: arg}, safeName(arg)
	case "list files in":
		return desktopStep{Operation: "list", Path: arg}, safeName(arg)
	case "create note", "create file":
		step.Operation = "create"
		parts := contentSep.Split(arg, 2)
		arg = parts[0]
		if len(parts) == 2 {
			step.Text = parts[1]
		}
	case "copy file", "copy note":
		step.Operation = "copy"
		parts := copySep.Split(arg, 2)
		if len(parts) != 2 {
			return step, false
		}
		arg = parts[0]
		var ok bool
		if step.To, ok = notePath(parts[1]); !ok {
			return step, false
		}
	default:
		step.Operation = "read"
	}
	var ok bool
	step.Path, ok = notePath(arg)
	return step, ok
}

// Only expand omitted launch verbs in lists of fixed destinations.
// Free-form text, queries and file contents retain their original grammar.
var launchListSplit = regexp.MustCompile("(?i)(?:, *| +(?:and +then|and|then|also) +)(?:(?:and|then|also) +)*")
var launchTarget = regexp.MustCompile("(?i)^(?:(?:open|launch|start|bring up) +)?(?:my project|agent ?os(?: in vs ?code)?|vs ?code|visual studio code|notepad|calculator|downloads|github|leet ?code|gmail|google calendar|google drive|youtube|chess|chatgpt|news|anime|netmirror|amazon|flipkart|google sheets|google maps|google travel|youtube music|workouts)(?: (?:in|from) (?:brave|chrome))?$")
var launchVerb = regexp.MustCompile("(?i)^(?:open|launch|start|bring up) +")

func launchList(command string) ([]desktopStep, bool) {
	s := spokenRequest.ReplaceAllString(strings.TrimRight(strings.TrimSpace(command), ".?!"), "")
	if !launchVerb.MatchString(s) {
		return nil, false
	}
	parts := launchListSplit.Split(s, 6)
	if len(parts) < 2 || len(parts) > 5 {
		return nil, false
	}
	var steps []desktopStep
	for i, part := range parts {
		if i == len(parts)-1 && regexpTaskList.MatchString(part) {
			step, ok := parseStep("List my tasks for today")
			if !ok || step.Operation != "task" || step.Control != "today" {
				return nil, false
			}
			steps = append(steps, step)
			continue
		}
		if !launchTarget.MatchString(part) {
			return nil, false
		}
		name := launchVerb.ReplaceAllString(part, "")
		if strings.EqualFold(name, "leet code") {
			name = "leetcode"
		}
		step, ok := parseStep("Open " + name)
		if !ok || step.Operation != "" || step.Pick != 0 {
			return nil, false
		}
		steps = append(steps, step)
	}
	return steps, true
}

var regexpTaskList = regexp.MustCompile("(?i)^(?:show|list|read|review) (?:my )?(?:pending )?tasks(?: for today)?$")

func parsePlan(command string) ([]desktopStep, bool) {
	if steps, ok := launchList(command); ok {
		return steps, true
	}
	parts := separator.Split(strings.TrimSpace(command), 6)
	if len(parts) == 2 && strings.EqualFold(parts[0], "open youtube") && strings.HasPrefix(strings.ToLower(parts[1]), "play ") {
		if step, ok := parseStep(parts[0] + " and " + parts[1]); ok && step.Pick > 0 {
			return []desktopStep{step}, true
		}
	}
	if len(parts) == 2 && strings.Contains(strings.ToLower(parts[0]), "youtube") {
		combined := parts[0] + " and " + parts[1]
		if _, phrase := browserChoice(combined); searchAndPlay.MatchString(phrase) || firstSearch.MatchString(phrase) {
			parts = []string{combined}
		}
	}
	if len(parts) > 5 {
		return nil, false
	}
	steps := make([]desktopStep, 0, len(parts))
	for _, part := range parts {
		step, ok := parseStep(strings.TrimSpace(part))
		if !ok || ((step.Operation == "screen" || step.Operation == "vision" || (step.Operation == "task" && (strings.HasPrefix(step.Control, "expense") || step.Control == "prices"))) && len(parts) != 1) {
			return nil, false
		}
		steps = append(steps, step)
	}
	return steps, true
}

// Resolve relative to directory handles. Never follow a workspace or child
// directory link supplied in place of a folder.
func workspace(home string) (*os.Root, error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err = root.Mkdir(workspaceName, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	return childDirectory(root, workspaceName)
}

func childDirectory(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, os.ErrInvalid
	}
	return root.OpenRoot(name)
}

func readNote(root *os.Root, path string) (string, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxNote {
		return "", os.ErrInvalid
	}
	f, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if !singleLink(f) {
		return "", os.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, maxNote+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxNote || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return "", os.ErrInvalid
	}
	return string(data), nil
}

func createNote(root *os.Root, path, text string) error {
	f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

func fileStep(home string, step desktopStep) (string, error) {
	root, err := workspace(home)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if step.Operation == "mkdir" {
		return "", root.Mkdir(step.Path, 0700)
	}
	if step.Operation == "list" {
		if step.Path != "" {
			sub, err := childDirectory(root, step.Path)
			if err != nil {
				return "", err
			}
			defer sub.Close()
			root = sub
		}
		dir, err := root.Open(".")
		if err != nil {
			return "", err
		}
		defer dir.Close()
		entries, err := dir.ReadDir(51)
		if err != nil && err != io.EOF {
			return "", err
		}
		names := []string{}
		for i, e := range entries {
			if i == 50 {
				names = append(names, "… listing limited to 50 entries")
				break
			}
			name := e.Name()
			if e.IsDir() && step.Path == "" && safeName(name) {
				names = append(names, name+"/")
			} else if path, ok := notePath(name); ok && path == name && e.Type().IsRegular() {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return "No supported files found.", nil
		}
		return strings.Join(names, "\n"), nil
	}
	for _, p := range []string{step.Path, step.To} {
		if parent, _, ok := strings.Cut(p, "/"); ok {
			dir, err := childDirectory(root, parent)
			if err != nil {
				return "", err
			}
			dir.Close()
		}
	}
	switch step.Operation {
	case "create":
		return "", createNote(root, step.Path, step.Text)
	case "read":
		return readNote(root, step.Path)
	case "copy":
		text, err := readNote(root, step.Path)
		if err != nil {
			return "", err
		}
		return "", createNote(root, step.To, text)
	}
	return "", os.ErrInvalid
}

func failureReason(err error) string {
	switch {
	case errors.Is(err, connected.ErrChanged):
		return "The event changed or the time passed. Please check Calendar and ask again."
	case errors.Is(err, connected.ErrConnect):
		return "Calendar could not confirm the change. Check Google Calendar before retrying."
	case errors.Is(err, playlistUnavailable):
		return "Couldn't find a unique playlist. Connect YouTube or save a playlist nickname with connect.ps1."
	case errors.Is(err, stalePage):
		return "The page or video order changed. Check the results and ask again."
	case errors.Is(err, recentUnavailable):
		return "I could not verify the This week filter. Check YouTube search results."
	case errors.Is(err, resultMissing):
		return "I could not find that video in the current YouTube results. Try scrolling or say more of the title."
	case errors.Is(err, resultAmbiguous):
		return "More than one visible video matches. Please say more of the title."
	case errors.Is(err, captionsMissing):
		return "YouTube does not offer captions for this video."
	case errors.Is(err, visionUnavailable):
		return "Screen analysis failed. Check Windows OCR and local Ollama, or try read my screen."
	case errors.Is(err, visualUnverified):
		return "I could not verify that action. Check the active window before retrying. Typing requires an empty field."
	case errors.Is(err, screenUnavailable):
		return "Could not verify the active screen or control. Keep the YouTube tab visible in Brave or Chrome and check the result."
	case errors.Is(err, systemUnavailable):
		return "Windows could not apply this action. Brightness requires a supported built-in display."
	case errors.Is(err, mediaUnavailable):
		return "Windows could not apply this control. Check the active media player and default audio output. Some videos do not support skipping or seeking."
	case errors.Is(err, videoUnavailable):
		return "Could not verify that video. Try Search YouTube for the topic instead, or paste a watch link."
	case errors.Is(err, os.ErrExist):
		return "Destination already exists. Nothing was overwritten."
	case errors.Is(err, os.ErrNotExist):
		return "File, folder or app not found."
	case errors.Is(err, os.ErrInvalid):
		return "Unsupported file, link or size."
	default:
		return "Action failed. Check permissions and workspace contents."
	}
}
