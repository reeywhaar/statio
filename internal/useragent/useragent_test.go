package useragent

import "testing"

func TestUserAgentsAreReadAsTheBrowsersTheyAre(t *testing.T) {
	for _, c := range []struct {
		ua   string
		want Agent
	}{
		// Desktops.
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			Agent{"Chrome", "Windows", Desktop, false}},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
			Agent{"Edge", "Windows", Desktop, false}},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
			Agent{"Firefox", "Windows", Desktop, false}},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 OPR/115.0.0.0",
			Agent{"Opera", "Windows", Desktop, false}},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 YaBrowser/24.10.0.0 Safari/537.36",
			Agent{"Yandex Browser", "Windows", Desktop, false}},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 Vivaldi/7.0.3495.18",
			Agent{"Vivaldi", "Windows", Desktop, false}},
		{"Mozilla/5.0 (Windows NT 6.1; WOW64; Trident/7.0; rv:11.0) like Gecko",
			Agent{"Internet Explorer", "Windows", Desktop, false}},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Safari/605.1.15",
			Agent{"Safari", "macOS", Desktop, false}},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			Agent{"Chrome", "macOS", Desktop, false}},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 14.7; rv:133.0) Gecko/20100101 Firefox/133.0",
			Agent{"Firefox", "macOS", Desktop, false}},
		{"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			Agent{"Chrome", "Linux", Desktop, false}},
		{"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
			Agent{"Firefox", "Linux", Desktop, false}},
		{"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			Agent{"Chrome", "ChromeOS", Desktop, false}},

		// Phones.
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Mobile/15E148 Safari/604.1",
			Agent{"Safari", "iOS", Phone, false}},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1",
			Agent{"Chrome", "iOS", Phone, false}},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15",
			Agent{"Firefox", "iOS", Phone, false}},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Instagram 357.0.0.25.101 (iPhone15,3; iOS 17_6; en_US; en; scale=3.00; 1290x2796; 653386542)",
			Agent{"Instagram", "iOS", Phone, false}},
		{"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
			Agent{"Chrome", "Android", Phone, false}},
		{"Mozilla/5.0 (Linux; Android 14; SAMSUNG SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/27.0 Chrome/125.0.0.0 Mobile Safari/537.36",
			Agent{"Samsung Internet", "Android", Phone, false}},
		{"Mozilla/5.0 (Android 14; Mobile; rv:133.0) Gecko/133.0 Firefox/133.0",
			Agent{"Firefox", "Android", Phone, false}},
		{"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36 EdgA/131.0.0.0",
			Agent{"Edge", "Android", Phone, false}},
		{"Mozilla/5.0 (Linux; Android 12; M2101K6G) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.6613.146 YaBrowser/24.10.3.105.00 SA/3 Mobile Safari/537.36",
			Agent{"Yandex Browser", "Android", Phone, false}},
		// A phone whose maker's name has "bot" in it.
		{"Mozilla/5.0 (Linux; Android 10; CUBOT X30) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
			Agent{"Chrome", "Android", Phone, false}},

		// Tablets.
		{"Mozilla/5.0 (iPad; CPU OS 17_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.7 Mobile/15E148 Safari/604.1",
			Agent{"Safari", "iPadOS", Tablet, false}},
		{"Mozilla/5.0 (Linux; Android 13; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			Agent{"Chrome", "Android", Tablet, false}},
		{"Mozilla/5.0 (Android 14; Tablet; rv:133.0) Gecko/133.0 Firefox/133.0",
			Agent{"Firefox", "Android", Tablet, false}},

		// Neither.
		{"Mozilla/5.0 (SMART-TV; LINUX; Tizen 6.0) AppleWebKit/537.36 (KHTML, like Gecko) 76.0.3809.146/6.0 TV Safari/537.36",
			Agent{"Safari", "Tizen", Unknown, false}},
		{"", Agent{"", "", Unknown, false}},
		{"something nobody has heard of", Agent{"", "", Unknown, false}},

		// Bots, each by the name it gives.
		{"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
			Agent{"Googlebot", "", Unknown, true}},
		{"Mozilla/5.0 (Linux; Android 6.0.1; Nexus 5X Build/MMB29P) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.6778.69 Mobile Safari/537.36 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
			Agent{"Googlebot", "", Unknown, true}},
		{"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)",
			Agent{"bingbot", "", Unknown, true}},
		{"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; GPTBot/1.2; +https://openai.com/gptbot)",
			Agent{"GPTBot", "", Unknown, true}},
		{"facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)",
			Agent{"facebookexternalhit", "", Unknown, true}},
		{"Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)",
			Agent{"Slackbot-LinkExpanding", "", Unknown, true}},
		{"Mozilla/5.0 (compatible; Yahoo! Slurp; http://help.yahoo.com/help/us/ysearch/slurp)",
			Agent{"Slurp", "", Unknown, true}},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36",
			Agent{"HeadlessChrome", "", Unknown, true}},
		{"Mozilla/5.0 (Linux; Android 11; moto g power (2022)) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Mobile Safari/537.36 Chrome-Lighthouse",
			Agent{"Chrome-Lighthouse", "", Unknown, true}},
		{"curl/8.7.1", Agent{"curl", "", Unknown, true}},
		{"Wget/1.21.4", Agent{"Wget", "", Unknown, true}},
		{"python-requests/2.32.3", Agent{"python-requests", "", Unknown, true}},
		{"Go-http-client/2.0", Agent{"Go-http-client", "", Unknown, true}},
		{"okhttp/4.12.0", Agent{"okhttp", "", Unknown, true}},
		{"axios/1.7.9", Agent{"axios", "", Unknown, true}},
		{"node-fetch/1.0 (+https://github.com/bitinn/node-fetch)", Agent{"node-fetch", "", Unknown, true}},
		{"Apache-HttpClient/4.5.14 (Java/17.0.13)", Agent{"Apache-HttpClient", "", Unknown, true}},
		{"Pingdom.com_bot_version_1.4_(http://www.pingdom.com/)", Agent{"Pingdom.com_bot_version_1.4_", "", Unknown, true}},
		{"Mozilla/5.0+(compatible; UptimeRobot/2.0; http://www.uptimerobot.com/)", Agent{"UptimeRobot", "", Unknown, true}},

		// Feed readers, and whatever leaves a contact link; one named by the link alone, or by a
		// bare RSS, goes by its first word, and failing that by the link's host.
		{"bystander/dev (+https://github.com/reeywhaar/bystander; +https://bystander.vyrtsev.com)",
			Agent{"bystander", "", Unknown, true}},
		{"Feedly/1.0 (+http://www.feedly.com/fetcher.html; 3 subscribers; like FeedFetcher-Google)",
			Agent{"Feedly", "", Unknown, true}},
		{"NetNewsWire (RSS Reader; https://netnewswire.com/)", Agent{"NetNewsWire", "", Unknown, true}},
		{"FreshRSS/1.24.3 (Linux; https://freshrss.org)", Agent{"FreshRSS", "", Unknown, true}},
		{"Miniflux/2.2.4 (+https://miniflux.app)", Agent{"Miniflux", "", Unknown, true}},
		{"Mozilla/5.0 (compatible; +https://fetcher.example.com/about)", Agent{"fetcher.example.com", "", Unknown, true}},
	} {
		if got := Parse(c.ua); got != c.want {
			t.Errorf("%q\n\tread as %+v\n\twanted  %+v", c.ua, got, c.want)
		}
	}
}

func TestASessionIsDescribedAsABrowserOnAPlatform(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Mobile/15E148 Safari/604.1": "Safari on iPhone",
		"Mozilla/5.0 (iPad; CPU OS 17_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.7 Mobile/15E148 Safari/604.1":          "Safari on iPad",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0":                                                        "Firefox on Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36":                   "Chrome on a Mac",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36":                         "Chrome on Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148":                           "iPhone",
		"curl/8.7.1":                    "curl",
		"":                              "",
		"something nobody has heard of": "",
	} {
		if got := Describe(ua); got != want {
			t.Errorf("%q described as %q, wanted %q", ua, got, want)
		}
	}
}

// The phone's name is blanked where it stands, so a bot named after it is still found whole.
func TestABotIsNamedWhateverCaseItsUserAgentIsIn(t *testing.T) {
	for ua, want := range map[string]string{
		"MOZILLA/5.0 (COMPATIBLE; GOOGLEBOT/2.1)":                                 "GOOGLEBOT",
		"Mozilla/5.0 (Linux; Android 10; CUBOT X30; compatible; SomeCrawler/1.0)": "SomeCrawler",
		"Mozilla/5.0 (İstanbul; compatible; Googlebot/2.1)":                       "Googlebot",
	} {
		got := Parse(ua)
		if !got.Bot || got.Browser != want {
			t.Errorf("%q read as %+v, wanted the bot %q", ua, got, want)
		}
	}
}
