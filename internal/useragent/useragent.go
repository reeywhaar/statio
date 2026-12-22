// Package useragent reads a user agent into what the dashboard lists: a browser, a system, a
// device, and whether it is a bot. See docs/events.md.
//
// Every browser claims to be several others, Chrome to be Safari and Edge to be Chrome, so each
// table below is tried from the most particular claim to the least, and the first that holds
// wins. A user agent is parsed once, when first seen (docs/storage.md), so a table that learns a
// browser later is applied to the old ones by parsing them again.
package useragent

import (
	"regexp"
	"strings"
)

// Devices, as the lists and the `device` filter name them.
const (
	Desktop = "desktop"
	Phone   = "phone"
	Tablet  = "tablet"
	Unknown = "unknown"
)

// Agent is what a user agent says of whoever sent it. Browser and OS are short names for a list,
// "" when unknown; a bot's Browser is its own name, as "Googlebot" or "curl".
type Agent struct {
	Browser string
	OS      string
	Device  string
	Bot     bool
}

// bots is docs/events.md's list of what crawlers, link previews, monitors, feed readers and
// scripts put in their user agents, matched against one lowercased. A contact link, as
// "(+https://…)", is how an automated client says whose it is.
var bots = regexp.MustCompile(`bot|crawl|spider|slurp|archiver|scrape|facebookexternalhit|embedly|preview|headless|lighthouse|pingdom|uptime|monitor|feed|rss|\+https?://|curl/|wget/|python-|go-http-client|okhttp|axios|node-fetch|libwww|httpclient|java/`)

// Parse reads ua. An empty one is nothing known: whether a request without one is a bot depends
// on whether it sent headers at all, which only the caller can tell.
func Parse(ua string) Agent {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return Agent{Device: Unknown}
	}
	if name, ok := botName(ua); ok {
		return Agent{Browser: name, Device: Unknown, Bot: true}
	}
	os := pick(ua, systems)
	return Agent{Browser: pick(ua, browsers), OS: os, Device: device(ua, os)}
}

// botName is whether ua is a bot's, and the product it names itself by: the word the match is
// in, as "Googlebot" in "Mozilla/5.0 (compatible; Googlebot/2.1; …)". A contact link is in no
// word, and a word that is only the match, "RSS" in "NetNewsWire (RSS Reader; …)", names no
// product: then the bot is the first word of ua, "bystander" in "bystander/dev (+https://…)",
// unless that is Mozilla's, and failing that the link's host.
func botName(ua string) (string, bool) {
	// Cubot makes phones. Lowercased byte for byte and the phone's name blanked to its own
	// length, so the match's place in lower is its place in ua.
	b := []byte(ua)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	lower := strings.ReplaceAll(string(b), "cubot", "-----")
	at := bots.FindStringIndex(lower)
	if at == nil {
		return "", false
	}
	start, end := at[0], at[0]
	for start > 0 && !separator(ua[start-1]) {
		start--
	}
	for end < len(ua) && !separator(ua[end]) {
		end++
	}
	word := ua[start:end]
	if word != "" && !strings.EqualFold(word, lower[at[0]:at[1]]) {
		return word, true
	}
	if first := firstWord(ua); first != "" && !strings.EqualFold(first, "mozilla") {
		return first, true
	}
	if word == "" {
		return firstWord(strings.TrimPrefix(strings.TrimPrefix(lower[at[0]:], "+http://"), "+https://")), true
	}
	return word, true
}

// firstWord is s up to its first separator: "bystander" of "bystander/dev (…)".
func firstWord(s string) string {
	for i := 0; i < len(s); i++ {
		if separator(s[i]) {
			return s[:i]
		}
	}
	return s
}

func separator(c byte) bool {
	return strings.IndexByte(" ;()/,+[]{}\"=", c) >= 0
}

type claim struct{ token, name string }

func pick(ua string, claims []claim) string {
	for _, c := range claims {
		if strings.Contains(ua, c.token) {
			return c.name
		}
	}
	return ""
}

// browsers names each by the token only it sends. Chrome's own comes after everything built on
// Chromium, and Safari's after everything built on WebKit.
var browsers = []claim{
	{"SamsungBrowser/", "Samsung Internet"},
	{"YaBrowser/", "Yandex Browser"},
	{"YaSearchBrowser/", "Yandex Browser"},
	{"Edg/", "Edge"},
	{"EdgA/", "Edge"},
	{"EdgiOS/", "Edge"},
	{"Edge/", "Edge"},
	{"OPR/", "Opera"},
	{"OPT/", "Opera"},
	{"OPiOS/", "Opera"},
	{"Opera", "Opera"},
	{"Vivaldi/", "Vivaldi"},
	{"DuckDuckGo/", "DuckDuckGo"},
	{"Ddg/", "DuckDuckGo"},
	{"UCBrowser/", "UC Browser"},
	{"MiuiBrowser/", "Mi Browser"},
	{"HuaweiBrowser/", "Huawei Browser"},
	{"Whale/", "Whale"},
	{"Instagram", "Instagram"},
	{"FBAN/", "Facebook"},
	{"FBAV/", "Facebook"},
	{"FxiOS/", "Firefox"},
	{"Firefox/", "Firefox"},
	{"CriOS/", "Chrome"},
	{"Chrome/", "Chrome"},
	{"Chromium/", "Chrome"},
	{"Safari/", "Safari"},
	{"MSIE ", "Internet Explorer"},
	{"Trident/", "Internet Explorer"},
}

// systems names each by its own token. An iPad's and a KaiOS phone's come before the systems
// they also claim to be, and Android before the Linux it runs on.
var systems = []claim{
	{"Windows Phone", "Windows Phone"},
	{"Windows", "Windows"},
	{"iPad", "iPadOS"},
	{"iPhone", "iOS"},
	{"iPod", "iOS"},
	{"KAIOS", "KaiOS"},
	{"HarmonyOS", "HarmonyOS"},
	{"Android", "Android"},
	{"CrOS", "ChromeOS"},
	{"Mac OS X", "macOS"},
	{"Macintosh", "macOS"},
	{"Tizen", "Tizen"},
	{"Web0S", "webOS"},
	{"FreeBSD", "FreeBSD"},
	{"OpenBSD", "OpenBSD"},
	{"Linux", "Linux"},
}

// device is told by the system, and on Android by "Mobile", which phones send and tablets leave
// out. Televisions run Linux and say so in ways of their own, and are none of the three.
func device(ua, os string) string {
	if strings.Contains(ua, "SMART-TV") || strings.Contains(ua, "SmartTV") || os == "Tizen" || os == "webOS" {
		return Unknown
	}
	switch os {
	case "iPadOS":
		return Tablet
	case "iOS", "Windows Phone", "KaiOS":
		return Phone
	case "Android", "HarmonyOS":
		if strings.Contains(ua, "Mobile") {
			return Phone
		}
		return Tablet
	case "Windows", "macOS", "ChromeOS", "Linux", "FreeBSD", "OpenBSD":
		if strings.Contains(ua, "Mobi") {
			return Phone
		}
		return Desktop
	}
	if strings.Contains(ua, "Mobi") {
		return Phone
	}
	return Unknown
}

// Describe sums ua up for a list of sessions, as "Safari on iPhone" or "Firefox on Windows": the
// browser, the platform, or both, and "" when it says neither.
func Describe(ua string) string {
	a := Parse(ua)
	platform := a.OS
	switch a.OS {
	case "iOS":
		platform = "iPhone"
	case "iPadOS":
		platform = "iPad"
	case "macOS":
		platform = "a Mac"
	}
	switch {
	case a.Browser != "" && platform != "":
		return a.Browser + " on " + platform
	case a.Browser != "":
		return a.Browser
	}
	return platform
}
