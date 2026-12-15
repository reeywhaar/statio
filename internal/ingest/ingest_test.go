package ingest

import (
	"net/url"
	"testing"
)

func TestAReferrerIsAnotherSitesPageWithoutItsQuery(t *testing.T) {
	page, _ := url.Parse("https://example.com/posts/hello")
	for _, c := range []struct{ in, url, host string }{
		{"https://Mastodon.Social/@someone?secret=1#top", "https://mastodon.social/@someone", "mastodon.social"},
		{"https://news.ycombinator.com", "https://news.ycombinator.com/", "news.ycombinator.com"},
		{"https://example.com/elsewhere", "", ""},
		{"android-app://com.google.android.gm", "", ""},
		{"", "", ""},
	} {
		u, h := referrer(c.in, page)
		if u != c.url || h != c.host {
			t.Errorf("%q: %q %q, want %q %q", c.in, u, h, c.url, c.host)
		}
	}
	if u, _ := referrer("https://example.com/x", nil); u != "https://example.com/x" {
		t.Errorf("without the page's address any referrer is another site's, got %q", u)
	}
}

func TestACampaignTakesRefWhenThereIsNoSource(t *testing.T) {
	q, _ := url.ParseQuery("utm_medium=email&utm_campaign=winter&ref=newsletter")
	c := campaign(q)
	if c.Source != "newsletter" || c.Medium != "email" || c.Name != "winter" {
		t.Fatalf("%+v", c)
	}
}

func TestAVisitorIsAUUIDOfAnyVersionLowercased(t *testing.T) {
	for in, want := range map[string]string{
		"0193B6E2-7C1A-7D3E-9F00-2B1C4D5E6F70":   "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70",
		"f47ac10b-58cc-4372-a567-0e02b2c3d479":   "f47ac10b-58cc-4372-a567-0e02b2c3d479",
		"f47ac10b58cc4372a5670e02b2c3d479":       "",
		"{f47ac10b-58cc-4372-a567-0e02b2c3d479}": "",
		"not a uuid":                             "",
	} {
		if got, _ := canonicalUUID(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestABotsVisitorIsAVersion8UUIDOfItsUserAgent(t *testing.T) {
	a, b := BotVisitor("Googlebot/2.1"), BotVisitor("Googlebot/2.1")
	if a != b || len(a) != 36 || a[14] != '8' || BotVisitor("bingbot") == a {
		t.Fatalf("%s %s", a, b)
	}
	if _, ok := canonicalUUID(a); !ok {
		t.Fatalf("%s is not a UUID", a)
	}
}

func TestTheLanguageIsTheFirstTag(t *testing.T) {
	for in, want := range map[string]string{"de-DE,de;q=0.9,en;q=0.8": "de-DE", "en": "en", "*": "", "": ""} {
		if got := language(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
