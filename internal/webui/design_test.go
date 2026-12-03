// Checks for docs/design.md: the theme's two dark palettes agree, every text colour clears 4.5:1 on the surfaces it
// sits on in both modes, and raw colours and the browser's own dialogs only ever go down in the page templates.
package webui

import (
	"io/fs"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/YKoustubhRao/decurix/web"
)

// themeBlocks returns theme.html's three token blocks (light, dark by the system, dark by the toggle) and the file
// with those blocks taken out.
func themeBlocks(t *testing.T) (light, systemDark, toggleDark map[string]string, rest string) {
	t.Helper()
	raw, err := fs.ReadFile(web.TemplatesFS, path.Join("templates", "theme.html"))
	if err != nil {
		t.Fatal(err)
	}
	rest = string(raw)

	take := func(opener string) map[string]string {
		start := strings.Index(rest, opener)
		if start < 0 {
			t.Fatalf("theme.html has no %q block", opener)
		}
		end := strings.Index(rest[start:], "}")
		block := rest[start+len(opener) : start+end]
		rest = rest[:start] + rest[start+end+1:]
		return tokens(block)
	}
	light = take(":root{")
	systemDark = take(`:root:not([data-theme="light"]){`)
	toggleDark = take(`:root[data-theme="dark"]{`)
	return light, systemDark, toggleDark, rest
}

var tokenRe = regexp.MustCompile(`(?s)--([a-z0-9-]+)\s*:\s*([^;]+);`)

// tokens reads the --name:value; pairs of one block, comments left out.
func tokens(block string) map[string]string {
	block = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(block, "")
	out := map[string]string{}
	for _, m := range tokenRe.FindAllStringSubmatch(block, -1) {
		out[m[1]] = strings.Join(strings.Fields(m[2]), " ")
	}
	return out
}

// The dark palette is written twice (for the system setting and for the toggle): the two must be the same palette,
// and neither may name a token the light palette lacks.
func TestDarkPalettesAgree(t *testing.T) {
	light, systemDark, toggleDark, _ := themeBlocks(t)
	if len(systemDark) == 0 {
		t.Fatal("no dark tokens read")
	}
	for name, value := range systemDark {
		if toggleDark[name] != value {
			t.Errorf("--%s is %q in the system dark palette but %q in the toggled one", name, value, toggleDark[name])
		}
		if _, ok := light[name]; !ok {
			t.Errorf("--%s is dark-only: give it a light value in :root too", name)
		}
	}
	for name := range toggleDark {
		if _, ok := systemDark[name]; !ok {
			t.Errorf("--%s is in the toggled dark palette only", name)
		}
	}
}

// Every text colour clears WCAG AA (4.5:1) on each surface it sits on, in light and in dark (docs/design.md, Colour).
func TestTextContrast(t *testing.T) {
	light, dark, _, _ := themeBlocks(t)
	palettes := map[string]map[string]string{"light": light, "dark": merged(light, dark)}

	for mode, p := range palettes {
		check := func(fg, bg string, onto string) {
			f := mustColour(t, mode, fg, p[fg], "")
			b := mustColour(t, mode, bg, p[bg], p[onto]) // a translucent fill is seen over the surface onto
			if ratio := contrast(f, b); ratio < 4.5 {
				where := "--" + bg
				if onto != "" {
					where += " over --" + onto
				}
				t.Errorf("%s: --%s on %s is %.2f:1, under 4.5:1", mode, fg, where, ratio)
			}
		}
		for _, fg := range []string{"text", "text-2", "text-3", "accent", "live", "danger", "busy"} {
			for _, bg := range []string{"paper", "surface", "surface-2"} {
				check(fg, bg, "")
			}
		}
		check("btn-text", "btn", "")
		check("accent-ink", "accent", "")
		for _, status := range []string{"live", "danger", "busy", "asleep", "accent"} {
			check(status, status+"-soft", "surface")
		}
	}
}

// merged is base with over's values on top.
func merged(base, over map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

type rgb struct{ r, g, b float64 }

var rgbaRe = regexp.MustCompile(`^rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)\s*(?:,\s*([\d.]+)\s*)?\)$`)

// mustColour reads a token's #hex or rgb()/rgba() value; a translucent one is laid over the colour `over`.
func mustColour(t *testing.T, mode, name, value, over string) rgb {
	t.Helper()
	if value == "" {
		t.Fatalf("%s: no --%s", mode, name)
	}
	if strings.HasPrefix(value, "#") && (len(value) == 7 || len(value) == 4) {
		hex := value[1:]
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		n, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			t.Fatalf("%s: --%s %q: %v", mode, name, value, err)
		}
		return rgb{float64(n >> 16 & 255), float64(n >> 8 & 255), float64(n & 255)}
	}
	m := rgbaRe.FindStringSubmatch(value)
	if m == nil {
		t.Fatalf("%s: --%s %q is not a colour this check reads", mode, name, value)
	}
	parse := func(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f }
	c := rgb{parse(m[1]), parse(m[2]), parse(m[3])}
	alpha := 1.0
	if m[4] != "" {
		alpha = parse(m[4])
	}
	if alpha < 1 {
		if over == "" {
			t.Fatalf("%s: --%s is translucent; check it over a surface", mode, name)
		}
		under := mustColour(t, mode, "(under)", over, "")
		c = rgb{c.r*alpha + under.r*(1-alpha), c.g*alpha + under.g*(1-alpha), c.b*alpha + under.b*(1-alpha)}
	}
	return c
}

// contrast is the WCAG 2 contrast ratio of two colours.
func contrast(a, b rgb) float64 {
	lum := func(c rgb) float64 {
		ch := func(v float64) float64 {
			v /= 255
			if v <= 0.03928 {
				return v / 12.92
			}
			return math.Pow((v+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(c.r) + 0.7152*ch(c.g) + 0.0722*ch(c.b)
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// A raw colour is a #hex or rgb()/rgba() literal. The theme's token blocks are where colours are made; a page uses
// them by name. Hex that names something else (#i-check, #req-12) is not a colour: it is never 3, 4, 6 or 8 hex
// digits alone.
var rawColourRe = regexp.MustCompile(`(?:^|[^&a-zA-Z0-9_-])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|rgba?\(`)

// A page that does not take the theme (the screen, the phone pages) names its colours once, in its own :root token
// blocks, and uses them by name like every other page. The browser's theme-color must be a literal.
var (
	rootBlockRe  = regexp.MustCompile(`:root[^{};]*\{[^}]*\}`)
	themeColorRe = regexp.MustCompile(`<meta name="theme-color"[^>]*>`)
)

// rawColoursAllowed is how many raw colours a template may still have. A count may only go down: lower it here when
// a page is cleaned up. A template not listed may have none.
var rawColoursAllowed = map[string]int{}

func TestRawColoursOnlyGoDown(t *testing.T) {
	_, _, _, themeRest := themeBlocks(t)
	ratchet(t, "raw colour", "name it as a token (theme.html, or the page's own :root block if it does not take the theme)", rawColoursAllowed, func(name, text string) int {
		switch {
		case name == "theme.html":
			text = themeRest
		case !strings.Contains(text, `{{template "theme"`):
			text = rootBlockRe.ReplaceAllString(text, "")
		}
		text = themeColorRe.ReplaceAllString(text, "")
		return len(rawColourRe.FindAllString(text, -1))
	})
}

// Pages ask with the app's own dialogs and toasts, not the browser's confirm(), prompt() or alert(), which look like
// another program's and cannot be styled or read the same on a phone.
var browserDialogRe = regexp.MustCompile(`\b(?:window\.)?(?:alert|confirm|prompt)\(`)

// browserDialogsAllowed is how many a template may still have; none now: ask with Decurix.ask.
var browserDialogsAllowed = map[string]int{}

func TestBrowserDialogsOnlyGoDown(t *testing.T) {
	ratchet(t, "browser dialog", "ask with Decurix.ask", browserDialogsAllowed, func(_, text string) int {
		return len(browserDialogRe.FindAllString(text, -1))
	})
}

// ratchet counts something in every template and holds each to its allowance, asking for the allowance to be
// lowered once a page has fewer.
func ratchet(t *testing.T, what, fix string, allowed map[string]int, count func(name, text string) int) {
	t.Helper()
	entries, err := fs.ReadDir(web.TemplatesFS, "templates")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		raw, err := fs.ReadFile(web.TemplatesFS, path.Join("templates", name))
		if err != nil {
			t.Fatal(err)
		}
		seen[name] = true
		got, limit := count(name, string(raw)), allowed[name]
		switch {
		case got > limit:
			t.Errorf("%s has %d %ss, allowed %d: %s (docs/design.md)", name, got, what, limit, fix)
		case got < limit:
			t.Errorf("%s is down to %d %ss: lower its allowance from %d to %d", name, got, what, limit, got)
		}
	}
	for name := range allowed {
		if !seen[name] {
			t.Errorf("%s is gone: take it out of the %s allowances", name, what)
		}
	}
}
