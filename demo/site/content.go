package main

import (
	"encoding/binary"
	"html/template"
	"math"
	"slices"
)

// Harbor Tapes is invented: a small label's notebook, a few posts and a few tracks.

type post struct {
	Slug, Title, Date string
	Tags              []string
	Body              []string
}

var posts = []post{
	{"hello-harbor", "Hello from the harbor", "2026-09-02", []string{"news"}, []string{
		"Harbor Tapes is two people, a borrowed tape machine and a boathouse that floods every spring.",
		"We put out small records by people we like, and write here about how they get made.",
	}},
	{"recording-in-a-boathouse", "Recording in a boathouse", "2026-10-11", []string{"studio", "notes"}, []string{
		"Water under the floor is the best reverb we own. The worst is the ferry at ten past the hour.",
		"We record between ferries now, and keep one take with the horn in it for luck.",
	}},
	{"tape-loops", "What tape loops taught us", "2026-11-03", []string{"notes", "gear"}, []string{
		"A loop of quarter-inch tape round a mic stand plays the same four seconds until it wears out.",
		"It wears out in about a week, and that week is the sound of the record.",
	}},
	{"winter-shows", "Three winter shows", "2026-12-01", []string{"news", "live"}, []string{
		"Three evenings in December, in the boathouse, with tea and forty chairs.",
		"Bring a coat. The heater is mostly for the tape machine.",
	}},
}

func findPost(slug string) (post, bool) {
	i := slices.IndexFunc(posts, func(p post) bool { return p.Slug == slug })
	if i < 0 {
		return post{}, false
	}
	return posts[i], true
}

func postsTagged(tag string) []post {
	var out []post
	for _, p := range posts {
		if slices.Contains(p.Tags, tag) {
			out = append(out, p)
		}
	}
	return out
}

type track struct {
	Slug, Title, Album string
	Notes              []float64 // in hertz, played in turn
}

var tracks = []track{
	{"low-tide", "Low Tide", "low-water", []float64{220, 261.63, 329.63, 440}},
	{"lantern", "Lantern", "low-water", []float64{293.66, 369.99, 440, 587.33}},
	{"fog-signal", "Fog Signal", "fog-signal", []float64{196, 196, 293.66, 196}},
}

func findTrack(slug string) (track, bool) {
	i := slices.IndexFunc(tracks, func(t track) bool { return t.Slug == slug })
	if i < 0 {
		return track{}, false
	}
	return tracks[i], true
}

// wav is three seconds of notes as a mono 16-bit WAV, made here so the site is code alone.
func wav(notes []float64) []byte {
	const rate, samples = 8000, 3 * 8000
	b := []byte("RIFF")
	b = binary.LittleEndian.AppendUint32(b, 36+2*samples)
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)     // the format's size
	b = binary.LittleEndian.AppendUint16(b, 1)      // PCM
	b = binary.LittleEndian.AppendUint16(b, 1)      // one channel
	b = binary.LittleEndian.AppendUint32(b, rate)   // samples a second
	b = binary.LittleEndian.AppendUint32(b, rate*2) // bytes a second
	b = binary.LittleEndian.AppendUint16(b, 2)      // bytes a sample
	b = binary.LittleEndian.AppendUint16(b, 16)     // bits a sample
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, 2*samples)
	each := samples / len(notes)
	for i := range samples {
		note := notes[min(i/each, len(notes)-1)]
		at := float64(i%each) / float64(each)
		// Each note fades in and out, so it starts and stops softly.
		fade := math.Min(1, 10*math.Min(at, 1-at))
		v := 0.3 * fade * math.Sin(2*math.Pi*note*float64(i)/rate)
		b = binary.LittleEndian.AppendUint16(b, uint16(int16(v*math.MaxInt16)))
	}
	return b
}

var pages = template.Must(template.New("").Parse(`
{{define "top"}}<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · Harbor Tapes</title>
<style>
  body { font: 17px/1.55 Georgia, serif; max-width: 38rem; margin: 2rem auto; padding: 0 1rem; color: #1d2a33; background: #f6f3ec; }
  header { display: flex; gap: 1rem; align-items: baseline; border-bottom: 1px solid #c9c2b2; margin-bottom: 1.5rem; }
  header a { color: inherit; }
  a { color: #2a5d84; }
  small, .tags { color: #6b6658; font-size: .85em; }
  button { font: inherit; padding: .3rem .9rem; border: 1px solid #2a5d84; border-radius: 1rem; background: none; color: #2a5d84; cursor: pointer; }
  button:disabled { opacity: .6; cursor: default; }
  audio { width: 100%; }
  header form { margin-left: auto; display: flex; gap: .4rem; align-items: baseline; }
  header input { font: inherit; font-size: .85em; width: 8rem; padding: .2rem .5rem; border: 1px solid #c9c2b2; border-radius: .3rem; background: #fffdf8; }
  header button { font-size: .85em; padding: .15rem .7rem; }
</style>
</head>
<body>
<header><strong><a href="/">Harbor Tapes</a></strong> <a href="/music">Music</a>
{{if .Member}}<form method="post" action="/sign-out"><small>{{.Member}}</small> <button>Sign out</button></form>
{{else}}<form method="post" action="/sign-in"><input name="name" placeholder="Your name" aria-label="Your name" required maxlength="40"> <button>Sign in</button></form>
{{end}}</header>
{{end}}

{{define "bottom"}}</body>
</html>
{{end}}

{{define "list"}}<ul>
{{range .}}  <li><a href="/posts/{{.Slug}}">{{.Title}}</a> <small>{{.Date}}</small></li>
{{end}}</ul>
{{end}}

{{define "home"}}{{template "top" .}}
<p>A small label's notebook.</p>
{{template "list" .Data}}
{{template "bottom"}}{{end}}

{{define "tag"}}{{template "top" .}}{{with .Data}}
<h1>Tagged {{.Tag}}</h1>
{{template "list" .Posts}}{{end}}
{{template "bottom"}}{{end}}

{{define "post"}}{{template "top" .}}{{with .Data}}
<article>
<h1>{{.Title}}</h1>
<p class="tags">{{.Date}} · {{range $i, $t := .Tags}}{{if $i}}, {{end}}<a href="/tags/{{$t}}">{{$t}}</a>{{end}}</p>
{{range .Body}}<p>{{.}}</p>
{{end}}
</article>
<button data-like="/like/{{.Slug}}">♥ Like</button>{{end}}
<script>
  document.querySelectorAll('[data-like]').forEach((button) => {
    button.addEventListener('click', () => {
      fetch(button.dataset.like, { method: 'POST', keepalive: true })
      button.textContent = '♥ Liked'
      button.disabled = true
    })
  })
</script>
{{template "bottom"}}{{end}}

{{define "music"}}{{template "top" .}}
<h1>Music</h1>
{{range .Data}}<figure>
  <figcaption>{{.Title}} <small>{{.Album}}</small></figcaption>
  <audio controls preload="none" src="/audio/{{.Slug}}" data-play="/play/{{.Slug}}"></audio>
</figure>
{{end}}
<script>
  // A play is a start: a pause and a resume are the same play, and a track played to its end and
  // started again is another.
  document.querySelectorAll('audio[data-play]').forEach((audio) => {
    let playing = false
    audio.addEventListener('play', () => {
      if (playing) return
      playing = true
      fetch(audio.dataset.play, { method: 'POST', keepalive: true })
    })
    audio.addEventListener('ended', () => {
      playing = false
    })
  })
</script>
{{template "bottom"}}{{end}}
`))
