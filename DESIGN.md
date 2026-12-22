---
name: Glimmer
description: A book that reads to you, and shows you where it is. Dark only, one lit word, tinted by the book.
colors:
  ground: "oklch(0.175 0.03 295)"
  panel: "oklch(0.225 0.035 295)"
  raised: "oklch(0.275 0.04 295)"
  lift: "oklch(0.325 0.045 295)"
  line: "oklch(0.45 0.03 295 / 0.3)"
  text: "oklch(0.955 0.01 295)"
  text-2: "oklch(0.77 0.022 295)"
  text-3: "oklch(0.7 0.026 295)"
  chalk: "oklch(0.94 0.01 295)"
  chalk-ink: "oklch(0.2 0.02 295)"
  pill: "oklch(0.82 0.15 80)"
  pill-ink: "oklch(0.2 0.03 80)"
  band: "oklch(0.31 0.05 75)"
  already-read: "oklch(0.25 0.04 295)"
  danger: "oklch(0.77 0.13 25)"
  danger-fill: "oklch(0.74 0.15 25)"
typography:
  wordmark:
    fontFamily: "Asimovian, Lexend, sans-serif"
    fontSize: "1.75rem"
    fontWeight: 400
    lineHeight: 1
  headline:
    fontFamily: "Atkinson Hyperlegible, Iowan Old Style, Georgia, serif"
    fontSize: "2rem"
    fontWeight: 700
    lineHeight: 1.05
  title:
    fontFamily: "Atkinson Hyperlegible, Iowan Old Style, Georgia, serif"
    fontSize: "1.0625rem"
    fontWeight: 700
    lineHeight: 1.2
  reading:
    fontFamily: "Atkinson Hyperlegible, Iowan Old Style, Georgia, serif"
    fontSize: "1.25rem"
    fontWeight: 400
    lineHeight: 1.7
  body:
    fontFamily: "Lexend, -apple-system, BlinkMacSystemFont, Segoe UI, Arial, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Lexend, -apple-system, BlinkMacSystemFont, Segoe UI, Arial, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 500
    lineHeight: 1.3
rounded:
  cover: "12px"
  field: "18px"
  card: "22px"
  hero: "28px"
  sheet: "32px"
  pill: "999px"
spacing:
  gutter: "20px"
  target: "44px"
components:
  button-voice:
    backgroundColor: "{colors.pill}"
    textColor: "{colors.pill-ink}"
    rounded: "{rounded.pill}"
    height: "48px"
    padding: "0 20px"
  button-chalk:
    backgroundColor: "{colors.chalk}"
    textColor: "{colors.chalk-ink}"
    rounded: "{rounded.pill}"
    height: "48px"
    padding: "0 20px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.text}"
    rounded: "{rounded.pill}"
    height: "48px"
    padding: "0 20px"
  button-danger:
    backgroundColor: "{colors.danger-fill}"
    textColor: "{colors.chalk-ink}"
    rounded: "{rounded.pill}"
    height: "48px"
    padding: "0 26px"
  chip:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.text-2}"
    rounded: "{rounded.pill}"
    height: "44px"
    padding: "0 16px"
  chip-selected:
    backgroundColor: "{colors.chalk}"
    textColor: "{colors.chalk-ink}"
    rounded: "{rounded.pill}"
    height: "44px"
    padding: "0 16px"
---

<!-- Direction chosen 2026-12-21 (PLAN D62): C, Tinted by Book. The boards in mockups/directions
(C-tinted-by-book.html and C-complete.html) are the spec for the chrome; A and B stay beside them as the record
of what was not chosen. The reading pane's tokens are unchanged. -->

# Design System: Glimmer

## 1. Overview

**Creative North Star: "The Lit Word"**

Glimmer is a dark room with one thing lit in it. In the reading pane that thing is the current word: already read is
a soft tint, the current sentence is a band, and the current word is a solid pill, the only high-contrast element on
screen. The pill is a setting, amber by default, never a constant. Everything else in the app is the room the word
sits in, and the room exists to get a person back to it.

The chrome around the reader (shelf, settings, shell, sheets) is a calm, neutral violet-navy room that takes its
colour from whatever you are looking at. A book has a hue. Its cover, the Continue card, its own sheet and the
mini player all take it, so opening a book floods the surface with that book's colour and every book feels like
somewhere different to be. Where no book is in focus, as in Settings, the room stays neutral. A document that
arrives from another app carries that app's tint and glyph instead, so a Harbor article is never mistaken for a
book.

The system rejects, by name: **generic SaaS and AI-app polish**, **a podcast-app clone**, **neon and gamer dark
mode**, **cream, serif and terracotta as a reflex**, and **a settings page that is a list of facts**.

**Key Characteristics:**
- Dark only. No light theme exists, and adding one is its own piece of work.
- Violet-navy ground (hue 295), never pure black or white, with four surface steps.
- **Two jobs for colour.** The pill colour is the voice. A book's hue is its identity. Nothing else is coloured.
- Chalk is every other primary action, so the voice keeps one meaning.
- Atkinson Hyperlegible for titles and reading, Lexend for the interface, Asimovian for the wordmark only.
- Every control is at least 44 px. Focus rings are always visible. Reduced motion is honoured.

## 2. Colors

A violet-navy night with four steps of depth, chalk for action, and colour only where it means something.

### Primary
- **The Voice** (`--pill`, default `oklch(0.82 0.15 80)`, amber): a setting with eight options (Amber, Coral, Rose,
  Violet, Sky, Teal, Green, Chalk). It draws the highlight pill and, in the chrome, exactly four things: the
  main button that starts the voice (Resume), progress, the current chapter, and a book that is narrating.
  Text on it is always **Pill Ink** (`oklch(0.2 0.03 <pill hue>)`).

### Secondary
- **Chalk** (`oklch(0.94 0.01 295)`): every other primary action (Add, Update now, Add and listen, Narrate the
  rest), the selected chip, the sliders, and the selection ring. Text on it is `oklch(0.2 0.02 295)`.

### Tertiary
- **Book Hue** (`coverHue(id)`, a hue 0 to 360): the cover is `oklch(0.52 0.135 h)` to `oklch(0.3 0.09 h)` at 158
  degrees. The Continue card and the mini player are `oklch(0.43 0.115 h)` to `oklch(0.26 0.075 h)`. A book's own
  sheet washes from `oklch(0.4 0.1 h)` through `oklch(0.28 0.075 h)` at 260 px to `oklch(0.22 0.04 h)`.
- **Origin Tints**: Harbor hue 225, Ink hue 335, Polaris hue 165. A tile is `oklch(0.3 0.07 h)` with a glyph in
  `oklch(0.86 0.08 h)`, and an article card is `oklch(0.235 0.05 h)`.

### Neutral
- **Ground** (`oklch(0.175 0.03 295)`): the page, shared with the reader so crossing into it is a settle and not a jump.
- **Panel** (`oklch(0.225 0.035 295)`), **Raised** (`oklch(0.275 0.04 295)`), **Lift** (`oklch(0.325 0.045 295)`):
  cards and fields, then sheets and the nav, then selected states. The boards draw these a hair darker; the build
  keeps the app's existing `--bg`, `--panel` and `--raised`, and adds one step.
- **Page Text** (`oklch(0.955 0.01 295)`), **Soft Text** (`oklch(0.77 0.022 295)`), **Quiet Text** (`oklch(0.7
  0.026 295)`): the three text ranks. Quiet Text carries small labels and metadata, so it is set to clear
  4.5:1 on the lightest step it sits on, Lift (4.69:1), not only on the ground.
- **Hairline** (`oklch(0.45 0.03 295 / 0.3)`): dividers and outlines.
- **Sentence Band** (`oklch(0.31 0.05 75)`) and **Already Read** (`oklch(0.25 0.04 295)`): the highlight's other
  two states, written out. **Danger** (`oklch(0.77 0.13 25)`), and **Danger Fill** (`oklch(0.74 0.15 25)`) for the
  one red button on a delete.

### Named Rules
**The Voice Rule.** The pill colour means the voice and nothing else. A screen's main way to start audio uses it, and a
button that does anything else is chalk. If more than a few things on a screen are the pill colour, something is wrong.

**The Tint-Away Rule.** A book's tint keeps 40 degrees from the pill hue. If its hue lands within 40 degrees, it
steps to 40 degrees past the pill hue, on the side it was already on. Only the tint moves, never the cover. A
Chalk pill is neutral and needs no step.

**The Written-Out Rule.** The band and the already-read tint are written as their own oklch values. Interpolating
amber into violet in oklch passes through magenta.

## 3. Typography

**Wordmark Font:** Asimovian (with Lexend), the literal name "Glimmer" and the rail's G, nothing else.
**Title and Reading Font:** Atkinson Hyperlegible (with Iowan Old Style, Georgia).
**Interface Font:** Lexend (with system sans).

**Character:** a humanist, highly legible face for the words and the titles of things, and a clean geometric sans
for the machinery around them. Asimovian is the house signature shared with Polaris and Ivy.

### Hierarchy
- **Headline** (700, 2rem to 2.25rem, 1.05): screen titles and a book's name on its sheet.
- **Title** (700, 1.0625rem to 1.5rem, 1.2): document names, sheet titles, group headings.
- **Reading** (400, 1.25rem default and a setting, 1.7): the document text. Column width comes from the layout: 342,
  640 or 660 px.
- **Body** (400, 1rem, 1.5): interface text.
- **Label** (500, 0.8125rem, 1.3, sentence case): group labels, metadata, chip counts. No uppercase tracked
  labels in the chrome.

### Named Rules
**The Wordmark Rule.** Asimovian is for the name and nothing else. It is not a heading face.

## 4. Elevation

Layered, with a quiet light from above. Depth is four tonal steps (Ground, Panel, Raised, Lift), each lit by a
1 px inner top edge (`inset 0 1px 0 oklch(1 0 0 / 0.07)`). Fields are flat Panel fills. Things that float get a
long soft shadow, and a gradient appears in only two places: a book's colour, and the fade under the floating bar.

### Shadow Vocabulary
- **Floating** (`0 22px 34px -14px oklch(0 0 0 / 0.9)`): the nav island and the mini player.
- **Hero** (`0 22px 34px -22px oklch(0 0 0 / 0.9)`): the Continue card.
- **Cover** (`0 14px 22px -10px oklch(0 0 0 / 0.75)`): a cover on the shelf.
- **Sheet** (`0 -30px 60px -20px oklch(0 0 0 / 0.7)`): a bottom sheet, with a `oklch(0 0 0 / 0.55)` scrim behind it.

### Named Rules
**The No-Reflow Rule.** The pill, never padding, draws the current word: it uses a box shadow so the text never reflows.

**The Still Rule.** Motion shows state and nothing else: a sheet rising, a bar filling. Nothing loops, and skeleton
blocks hold still.

## 5. Components

### Buttons
- **Shape:** full pill (999 px), 48 px tall, 15 px Lexend at 600.
- **Voice:** the pill colour with Pill Ink and a filled play glyph. It is a screen's one main way to start the voice (Resume, Start reading). A row's small play control in a list is quiet chalk on its tint, so a list of articles is not a column of lit buttons.
- **Chalk:** every other primary action.
- **Ghost:** one Hairline outline, Page Text.
- **Danger:** a Danger Fill button, only on a delete confirmation, and the only red on that screen.

### Chips
- **Style:** Panel fill, one Hairline outline, 44 px, with a glyph for an origin.
- **State:** selected is Chalk with its ink. They are the origin filter: Mine and All always show, and an app
  appears only when the library holds one of its documents (known apps Harbor, Ink, Polaris; any other gets a
  neutral glyph and tint).

### Covers and Tiles
- **Cover:** the title set in Atkinson on a lit gradient of the book's hue, radius 12 px, with an author line. A pasted
  text has a neutral Lift cover with a text glyph.
- **Tile:** an app's glyph on its tint where a cover would be, so a book and an article line up in the mixed view.

### The Continue Card
- Drenched in the current book's hue, 28 px radius, the cover on the left, the voice button at the bottom right.
  It is the one decision on the shelf.

### Navigation
- **Phone:** a floating island of Library, Reading and Settings, Raised fill, 64 px tall, 32 px radius. Reading
  is always there and opens the last document. The mini player floats above it in the playing book's colour, with
  the pill colour as its progress line.
- **Laptop:** an icon rail of 84 px with the wordmark's G, and a 400 px detail panel washed in the selected book's hue.
- **iPad:** no rail and no bar. Settings sits in the header and the mini player floats at the bottom centre.
  Because there is no bar or rail there, Settings keeps a back arrow to the library in its own header.

### Sheets
- One anatomy for every sheet: a grabber, a title row with Close, a body, and a footer pinned to the thumb.
  Raised fill and 32 px top corners on a phone; a centred 560 px dialog on a wide screen. A book's own sheet takes
  its wash. A confirmation names the document first and says exactly what goes and what stays.

### Inputs and Controls
- **Fields:** flat Panel fill, 18 px radius, a label above. **Switch:** keeps its On or Off word. **Sliders:** chalk,
  a 16 px thumb in a 44 px row.

## 6. Do's and Don'ts

### Do:
- **Do** keep every control at least 44 px, and draw a slider's 16 px thumb inside a 44 px hit row.
- **Do** read `--pill` for the voice and never hard-code amber.
- **Do** tell state with more than colour: an On or Off label, a ring on the selected card, a name beside a glyph.
- **Do** label a voice box only when it is asleep. Online is the normal state.
- **Do** bundle fonts and icons. The CSP is `font-src 'self'` and nothing loads from a third party at runtime.
- **Do** write UI copy in second person, present tense, plain words.

### Don't:
- **Don't** use generic SaaS and AI-app polish: purple gradients, glass cards on everything, hero metrics,
  badge-everything, pulsing dots.
- **Don't** build a podcast-app clone. The text is the product.
- **Don't** reach for cream, serif and terracotta as a reflex, or for neon and gamer dark mode.
- **Don't** let a settings page become a list of facts. The one thing to act on leads.
- **Don't** use em dashes or emojis in UI copy, and don't name a machine or explain a design rule to the person.
- **Don't** set screen titles in Asimovian.
- **Don't** make a button the pill colour unless it is the screen's main way to start the voice.
- **Don't** dress an article as a book. An origin has its own tint and glyph.
- **Don't** use a side-stripe border wider than 1 px as an accent, or gradient text.
