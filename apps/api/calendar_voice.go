package main

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"agentos.local/api/internal/connected"
)

const calendarDay = "(?:today|tomorrow|monday|tuesday|wednesday|thursday|friday|saturday|sunday)"

var eventVerb = regexp.MustCompile("(?i)^(schedule|book|create|add|reschedule|move|cancel|delete|remove) (.+)$")
var eventPrefix = regexp.MustCompile("(?i)^(?:(?:a|an|my|the) )?(?:(?:google )?calendar )?(?:meeting|event|appointment)(?: (?:called|named|titled|for))? ")
var calendarSuffix = regexp.MustCompile("(?i) (?:to|on|from|in) (?:my )?(?:google )?calendar\\b")
var calendarWhen = regexp.MustCompile("(?i)(?:^| )(?:(?:on|for) )?(?:(" + calendarDay + ") )?at " + clockPattern + "(?: (?:on )?(" + calendarDay + "))?$")
var calendarOn = regexp.MustCompile("(?i) (?:on )?(" + calendarDay + ")$")
var durationSuffix = regexp.MustCompile("(?i) for (an?|[1-9][0-9]{0,3}) (minutes?|hours?)$")
var moveTo = regexp.MustCompile("(?i) to ((?:(?:on )?" + calendarDay + " )?(?:at )?[0-9].*)$")
var bareTime = regexp.MustCompile("(?i)^((?:on )?" + calendarDay + " )?([0-9])")
var fromClock = regexp.MustCompile("(?i) from ([0-9])")

const eventHelp = "Try schedule an event called Study tomorrow at 5 PM for 30 minutes."

func dayStart(now time.Time, day string) time.Time {
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, indiaTime)
	if day == "" || strings.EqualFold(day, "today") {
		return d
	}
	if strings.EqualFold(day, "tomorrow") {
		return d.AddDate(0, 0, 1)
	}
	for i := 1; i <= 7; i++ {
		v := d.AddDate(0, 0, i)
		if strings.EqualFold(day, v.Weekday().String()) {
			return v
		}
	}
	return d
}

func eventTime(text string, now time.Time) (string, time.Time, bool) {
	loc := calendarWhen.FindStringIndex(text)
	if loc == nil {
		return text, time.Time{}, false
	}
	m := calendarWhen.FindStringSubmatch(text)
	if m[1] != "" && m[5] != "" {
		return text, time.Time{}, false
	}
	hour, _ := strconv.Atoi(m[2])
	minute, _ := strconv.Atoi(m[3])
	period := strings.ToLower(strings.ReplaceAll(m[4], ".", ""))
	if minute > 59 || hour > 23 || period == "" && m[3] == "" && hour <= 12 {
		return text, time.Time{}, false
	}
	if period != "" {
		if hour < 1 || hour > 12 {
			return text, time.Time{}, false
		}
		hour %= 12
		if period == "pm" {
			hour += 12
		}
	}
	day := m[1] + m[5]
	start := dayStart(now, day).Add(time.Duration(hour*60+minute) * time.Minute)
	if day == "" && !start.After(now) {
		start = start.AddDate(0, 0, 1)
	}
	return strings.TrimSpace(text[:loc[0]]), start, true
}

type eventIntent struct {
	change   connected.CalendarEdit
	from, to time.Time
	exact    bool
}

func parseEvent(raw string, now time.Time) (eventIntent, string, bool) {
	now = now.In(indiaTime)
	var intent eventIntent
	s := strings.TrimRight(spokenRequest.ReplaceAllString(strings.TrimSpace(raw), ""), ".!?")
	v := eventVerb.FindStringSubmatch(s)
	if v == nil {
		return intent, "", false
	}
	verb, rest := strings.ToLower(v[1]), v[2]
	marked := eventPrefix.MatchString(rest) || calendarSuffix.MatchString(rest)
	if !marked && verb != "schedule" && verb != "book" && verb != "reschedule" && !(verb == "move" && moveTo.MatchString(rest)) {
		return intent, "", false
	}
	if utf8.RuneCountInString(s) > 240 || strings.IndexFunc(s, unicode.IsControl) >= 0 || separator.MatchString(s) {
		return intent, eventHelp, true
	}
	rest = eventPrefix.ReplaceAllString(calendarSuffix.ReplaceAllString(rest, ""), "")
	c := &intent.change
	intent.from = now
	intent.to = now.AddDate(0, 0, 30)
	switch verb {
	case "schedule", "book", "create", "add":
		c.Action = "create"
		minutes := 30
		if m := durationSuffix.FindStringSubmatch(rest); m != nil {
			minutes, _ = strconv.Atoi(m[1])
			if minutes == 0 {
				minutes = 1
			}
			if strings.HasPrefix(strings.ToLower(m[2]), "hour") {
				minutes *= 60
			}
			rest = durationSuffix.ReplaceAllString(rest, "")
		}
		var ok bool
		rest, c.Start, ok = eventTime(rest, now)
		if !ok || minutes > 1440 || !c.Start.After(now) {
			return intent, eventHelp, true
		}
		if rest == "" {
			switch {
			case strings.Contains(strings.ToLower(v[2]), "appointment"):
				rest = "Appointment"
			case strings.Contains(strings.ToLower(v[2]), "meeting"):
				rest = "Meeting"
			default:
				rest = "Event"
			}
		}
		c.End = c.Start.Add(time.Duration(minutes) * time.Minute)
	case "move", "reschedule":
		c.Action = "move"
		dest := moveTo.FindStringSubmatch(rest)
		if dest == nil {
			return intent, "Try reschedule Study to tomorrow at 6 PM.", true
		}
		target := bareTime.ReplaceAllString(dest[1], "${1}at $2")
		prefix, start, valid := eventTime(target, now)
		if !valid || prefix != "" {
			return intent, "Give a future day and start time for the new slot.", true
		}
		c.Start = start
		parts := calendarWhen.FindStringSubmatch(target)
		c.SameDay = parts[1] == "" && parts[5] == ""
		if !c.SameDay && !start.After(now) {
			return intent, "Choose a future start time.", true
		}
		rest = fromClock.ReplaceAllString(moveTo.ReplaceAllString(rest, ""), " at $1")
	default:
		c.Action = "cancel"
	}
	if c.Action != "create" {
		if title, when, ok := eventTime(rest, now); ok {
			rest = title
			intent.from = when
			intent.to = when.Add(time.Minute)
			intent.exact = true
		} else if m := calendarOn.FindStringSubmatch(rest); m != nil {
			intent.from = dayStart(now, m[1])
			intent.to = intent.from.AddDate(0, 0, 1)
			rest = calendarOn.ReplaceAllString(rest, "")
		}
		if intent.from.Before(now) {
			intent.from = now
		}
	}
	c.Title = strings.Join(strings.Fields(strings.Trim(rest, " ,\"")), " ")
	if (c.Title == "" && !intent.exact) || utf8.RuneCountInString(c.Title) > 120 || strings.Contains(strings.ToLower(c.Title), "hey jarvis") {
		return intent, eventHelp, true
	}
	return intent, "", true
}

func prepareEvent(ctx context.Context, i eventIntent) (desktopStep, string) {
	c := &i.change
	if c.Action != "create" {
		timed, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if message := connected.FindEdit(timed, c, i.from, i.to, i.exact); message != "" {
			return desktopStep{}, message
		}
	}
	const layout = "Monday, 2 January at 3:04 PM"
	var text string
	switch c.Action {
	case "create":
		text = fmt.Sprintf("Create %s on %s IST for %d minutes.", c.Title, c.Start.Format(layout), int(c.End.Sub(c.Start).Minutes()))
	case "move":
		text = fmt.Sprintf("Move %s from %s to %s IST, keeping its duration.", c.Title, c.Original.Format(layout), c.Start.Format(layout))
	case "cancel":
		text = fmt.Sprintf("Cancel %s on %s IST.", c.Title, c.Original.Format(layout))
	}
	if c.Guests {
		text += " Google will notify the guests."
	}
	return desktopStep{Operation: "calendar", Control: c.Action, Text: text, edit: c}, ""
}
