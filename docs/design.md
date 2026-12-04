# Design rules

How Decurix's pages look, read and behave: everything in `web/templates/` and the Electron shell's own pages. Every
change to them follows these rules, whoever writes it.

They are rules, not suggestions: a review can point at a section and ask for a change. If a rule stops you doing the
right thing, change the rule in the same change and say why. Every page meets the checked rules (section 14); the
rest are met page by page, as a page is changed.

Section 14 lists what tests enforce. The rest rests on review and on looking at the page (section 13).

## 1. Principles

1. **Correct before calm.** The page never makes a result look better than the records say. An answer nothing
   checked reads "Not checked", never like a checked one; a state this build does not know is shown as it is, never
   as a success (`tasks.DisplayOutcome` is the one rule for every page). A question or an approval is unmistakable.
2. **Calm by default.** The resting screen is quiet. Nothing moves, counts or competes unless a person needs to act
   or a worker is working. When in doubt, leave it out.
3. **One product.** A new part looks like it was always there: the tokens, components and words in `theme.html`
   already. Plug into the pages that exist (the chat, `screen.html` and its noVNC); never build a parallel page.
4. **Plain words.** Say what a person knows: desktop, worker, screen, task, check, approval. Not harness, soul,
   execution, note, gate request, VM.
5. **Every state is designed.** Empty, working, waiting on a person, failed, asleep, stopped, still being made, long
   text, a phone, light and dark. Nobody ships only the happy path.
6. **Live, never stale.** What is on screen is what is true now: a stream where one can be held, `Decurix.poll`
   otherwise. A page never tells a person to reload.
7. **Everyone can use it.** Keyboard, a visible focus ring, labels on icon-only buttons, touch, reduced motion.

## 2. Where things go

- **The top bar** holds the sections. A new section is the owner's call.
- **A desktop** is a card on Desktops, a chat at `/view/<id>` and a screen at `/desktop/<id>/` in its own tab.
- **The chat page's head** holds the worker's name, its status, its model, **Screen** and **Clear chat**. Nothing
  else goes there; what belongs to one desktop goes on its card.
- **No new settings** where a good default would do. An optional field on something a person sets up is fine.
- **Everyday things are two clicks away** from the Desktops page or the chat, on a phone too.

## 3. Asking a person

Decurix asks before what it cannot undo, and the ask is never made easier to wave through than it is safe to.

- An approval shows the approval gate's own words first, then the worker's. **Approve** and **Deny** appear only under
  the desktop's newest open approval that its gate worded, bound to that approval (`note_id`). A typed yes is taken
  under the draft rule (`draftSeen`, [chat.md](chat.md)).
- There is no "always allow", no approve-all and no default that skips the ask
  ([gate-boundary.md](gate-boundary.md)).
- While a worker waits on a person, the composer says so ("Answer accounts-1…").
- A page asks its own questions (delete this? which one?) with `Decurix.ask`, never the browser's `confirm()`,
  `prompt()` or `alert()`. The title is the question, the body says what is lost or what happens, the button is the
  verb ("Delete", "Disconnect"); something that cannot be undone is `danger` and starts on Cancel. `Decurix.ask` is
  never how an approval is answered: that is the chat's own buttons, under the gate's words.
- A secret is marked as one before it is sent ("This is a secret") and is never shown again as typed.

## 4. Colour

Every colour is a token in `theme.html`, used by name (`var(--surface)`).

| Job | Tokens |
|---|---|
| Surfaces | `paper` (page), `surface` (cards, the chat), `surface-2` (the worker's bubbles, rows, hover), `surface-3` (code, chips) |
| Lines | `line`, `line-2` (stronger: fields, outlined buttons) |
| Ink | `text`, `text-2` (supporting), `text-3` (times, hints, placeholders) |
| Accent | `accent`, `accent-hover`, `accent-soft`, `accent-ink` (text on an accent fill), `ring` (focus) |
| Status | `live` (running, checked), `busy` (working, needs you, not checked), `danger` (failed, destructive), `idle`, `asleep` (paused); each with `-soft` for its fill |
| Buttons | `btn`, `btn-hover`, `btn-text` (the primary button) |
| Backdrop | `backdrop`, `on-backdrop` (the chat page's backdrop, after the desktops' wallpaper, and text on it) |
| Scrim | `scrim` (the dim behind a dialog) |

- **No raw colours** in a page: no hex, `rgb()` or `rgba()` outside the token blocks. Hover and pressed fills are
  tokens or `color-mix()` of tokens. A page that does not take the theme (the screen, the phone pages) names its
  colours once in its own `:root` block and uses them by name the same way; `<meta name="theme-color">` is the one
  literal.
- **A new token** goes in `:root`, and in both dark blocks when dark differs; the two dark blocks are the same palette.
- **Text clears 4.5:1** on every surface it sits on, in light and in dark.
- **Colour means something.** Green is live or checked, amber is working, waiting or not checked, red is failed or
  destructive, blue is asleep. The accent is for links, focus and the person's own messages. Never colour for
  decoration.
- **Hierarchy comes from the three ink levels** and size, not new greys or opacity.
- **Look at both modes.** Light is the base; dark follows the system or the toggle.

## 5. Type

- `--sans` (the system's own face) for text, `--mono` for code, paths, keys and model names. Pages add no fonts.
- Body 14px/1.5, chat 14px/1.6, small 12–13px, captions 11–11.5px. Nothing under 10.5px.
- Weights 400 to 650. `h1` 25px, `h2` 17px.
- Sentence case everywhere. Upper case only in the existing `.eyebrow` and the chat's flags.

## 6. Shape, space and depth

- Radius: `--r-sm` 6 (chips), `--r-md` 9 (buttons, fields), `--r-lg` 12 (bubbles, menus), `--r-xl` 16 (cards,
  dialogs, the chat), 999 for pills.
- Controls: `.btn` 34px, `.btn-sm` 29px, icon buttons 31px.
- Depth: `--shadow-1` a resting card, `--shadow-2` on hover, `--shadow-3` floating (menus, dialogs, toasts).

## 7. Motion

- Hovers 120–160ms; things arriving 160–250ms, never from nothing (a short rise and fade).
- A loop only for live work: the spinner and the pulsing dot while working or recording.
- `prefers-reduced-motion` is honoured for the whole app in `theme.html`.

## 8. Icons

The sprite in `theme.html` (`<use href="#i-check"/>`), 12–18px, stroke about 2. An icon-only button has an
`aria-label` and a `title`. A new icon goes in the sprite, drawn in the same hand.

## 9. Words

- Plain, calm and exact. Sentence case, no exclamation marks, no promises.
- Say what happened and what to do next: "Stopped: the bank page asked for an OTP and none came within 5 minutes.
  Nothing was downloaded."
- Exact numbers and names, never "some" or "a few".
- The same thing has the same name on every page: a task is "Done" or "Done, not checked"; an answer in the chat is
  "Checked" or "Not checked"; a waiting worker "Needs your approval" or "Needs your answer".

## 10. The worker's own words

The chat renders the little markdown a worker writes: paragraphs, `-` and `1.` lists, `**bold**`, `*italics*`,
`` `code` ``, fenced code, `#` headings as a bold line, and links. Text is only ever written as text (`textContent`),
so markup a worker echoes is shown, never run. A link is made only to `http(s)` or to a path on this control plane,
and opens in a new tab.

## 11. Working, shown

While a worker works, the chat shows one line, what it is doing now, with the time so far. Beside it is the newest
screen it acted on, which opens the live screen. Every step is behind an "N steps" fold, closed unless a person opens
it.

A finished answer says whether the worker's final check judged it ("Checked" or "Not checked") beside the person's
own **Correct** / **Wrong**. Only a finished answer carries that mark: a question, a failure or a still-working
receipt has none.

## 12. Phones

Every page works at 390px wide:
- the top bar's sections scroll on their own;
- the chat head keeps the name and drops the model chip;
- keyboard hints are hidden.

Touch targets are 29px or more.

## 13. Seeing it

`go run ./cmd/decurix-uipreview` serves the real templates with made-up data, one link per state, at
`http://127.0.0.1:8199/`. It needs no desktop or Docker. Before and after a UI change, look at every state it
touches in light and dark, at desktop and phone width; put the screenshots in the change's description. A new state
of a page gets a fixture: the chat page's in `cmd/decurix-uipreview/fixtures.go`, the Desktops page's (`/desktops`:
a card working, needing you, paused, resting to save memory, crashed and stopped, one resource alert, and the create
dialog's host apps) in `cmd/decurix-uipreview/desktops.go`.

## 14. What the checks enforce

| Rule | Check |
|---|---|
| The two dark palettes agree; no dark-only token | `internal/webui/design_test.go` `TestDarkPalettesAgree` |
| Text at 4.5:1 on its surfaces, both modes (ink, accent, status on surfaces and on their own fills, `btn-text`, `accent-ink`) | `TestTextContrast` |
| No raw colour outside a token block, on any page | `TestRawColoursOnlyGoDown` |
| No browser `confirm()` / `prompt()` / `alert()` on any page | `TestBrowserDialogsOnlyGoDown` |
| The chat's markdown makes only safe markup; only finished answers carry the checked mark | `web/templates.test.js` |
| Every page renders; every preview state renders | `render_test.go`, `cmd/decurix-uipreview/main_test.go` |

Both lists of allowances in `design_test.go` are empty. An allowance is a debt with a reason, never a way round.
