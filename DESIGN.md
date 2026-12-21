---
name: Glimmer
description: A book that reads to you, and shows you where it is. Dark only, one lit word.
colors:
  ground: "oklch(0.175 0.03 295)"
  panel: "oklch(0.225 0.035 295)"
  raised: "oklch(0.275 0.04 295)"
  line: "oklch(0.34 0.04 295)"
  text: "oklch(0.96 0.01 295)"
  text-2: "oklch(0.76 0.03 295)"
  text-3: "oklch(0.6 0.035 295)"
  pill: "oklch(0.82 0.15 80)"
  pill-ink: "oklch(0.2 0.03 80)"
  band: "oklch(0.31 0.05 75)"
  already-read: "oklch(0.25 0.04 295)"
  danger: "oklch(0.75 0.14 25)"
typography:
  display:
    fontFamily: "Asimovian, Lexend, sans-serif"
    fontSize: "2.25rem"
    fontWeight: 400
    lineHeight: 1.15
  reading:
    fontFamily: "Atkinson Hyperlegible, Iowan Old Style, Georgia, serif"
    fontSize: "1.25rem"
    fontWeight: 400
    lineHeight: 1.7
  title:
    fontFamily: "Atkinson Hyperlegible, Iowan Old Style, Georgia, serif"
    fontSize: "1.25rem"
    fontWeight: 700
    lineHeight: 1.15
  body:
    fontFamily: "Lexend, -apple-system, BlinkMacSystemFont, Segoe UI, Arial, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Lexend, -apple-system, BlinkMacSystemFont, Segoe UI, Arial, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 600
    letterSpacing: "0.1em"
rounded:
  cover-sm: "0.5rem"
  cover: "0.75rem"
  card: "1.5rem"
  pill: "999px"
spacing:
  gutter: "clamp(1.25rem, 5vw, 3rem)"
  target: "44px"
components:
  button-primary:
    backgroundColor: "{colors.pill}"
    textColor: "{colors.pill-ink}"
    rounded: "{rounded.pill}"
    height: "3rem"
    padding: "0 1.25rem"
  button-quiet:
    backgroundColor: "transparent"
    textColor: "{colors.text}"
    rounded: "{rounded.pill}"
    height: "3rem"
    padding: "0 1.25rem"
  filter-chip-selected:
    backgroundColor: "{colors.text}"
    textColor: "{colors.ground}"
    rounded: "{rounded.pill}"
    height: "44px"
    padding: "0 1.25rem"
---

<!-- TRANSITIONAL. The reading pane's tokens below are settled and stay. The chrome (library, settings, shell,
sheets) is being redesigned; three directions are on the boards in mockups/directions (open index.html)
and none is chosen yet. Rewrite the chrome parts of this file, and bump DESIGN.json if it
exists, in the PR that builds the chosen direction. -->

# Design System: Glimmer

## 1. Overview

**Creative North Star: "The Lit Word"**

Glimmer is a dark room with one thing lit in it. In the reading pane that thing is the current word: already read is
a soft tint, the current sentence is a band, and the current word is a solid pill, the only high-contrast element on
screen. The pill is amber by default and is a setting, never a constant. Everything else in the app is the room the
word sits in, and the room is in service of it.

The reading pane is settled and is not redesigned: reading column, transport, highlight, bookmarks and annotations.
The chrome around it (shelf, settings, shell, sheets) is the part of the system in transition. Today it is built
from one ground, one panel and hairlines, with a single pill shape for every button. That reads as flat and generic
next to Polaris and Ivy, and the redesign exists to give the room real depth, a hierarchy, and an identity of its
own.

The system rejects, by name: **generic SaaS and AI-app polish**, **a podcast-app clone**, **neon and gamer dark
mode**, and **cream, serif and terracotta as a reflex**.

**Key Characteristics:**
- Dark only. No light theme exists, and adding one is its own piece of work.
- Violet-navy ground, never pure black or white, with every neutral tinted toward hue 295.
- One accent, amber, whose job is "now": the current word, and in the chrome, where you are or what is live.
- Atkinson Hyperlegible for reading and titles, Lexend for the interface, Asimovian only for the wordmark.
- Every control is at least 44 px. Focus rings are always visible. Reduced motion is honoured.

## 2. Colors

A violet-navy night with one amber light in it. Neutrals sit on a single hue (295) and climb in small lightness
steps; the accent is the only saturated colour on a screen.

### Primary
- **Lit Amber** (`oklch(0.82 0.15 80)`): the highlight pill, and a setting with eight options (Amber, Coral, Rose,
  Violet, Sky, Teal, Green, Chalk). Everything that draws it reads `--pill`, and the text on it is always **Pill
  Ink** (`oklch(0.2 0.03 80)`).

### Neutral
- **Night Ground** (`oklch(0.175 0.03 295)`): the page.
- **Panel** (`oklch(0.225 0.035 295)`): one step up, for the Continue card and the laptop's detail panel.
- **Raised** (`oklch(0.275 0.04 295)`): hover and pressed fills.
- **Hairline** (`oklch(0.34 0.04 295)`): dividers and outlines.
- **Page Text** (`oklch(0.96 0.01 295)`), **Soft Text** (`oklch(0.76 0.03 295)`), **Quiet Text** (`oklch(0.6 0.035
  295)`): the three text ranks.
- **Sentence Band** (`oklch(0.31 0.05 75)`) and **Already Read** (`oklch(0.25 0.04 295)`): the highlight's other two
  states, written out rather than mixed from the pill.
- **Danger** (`oklch(0.75 0.14 25)`): delete and errors.

### Named Rules
**The One Light Rule.** Amber means the current word and, in the chrome, where you are or what is live. It is never
decoration and never a default button fill for everything. Today it is used on seven different jobs across the
shelf and settings, which is a known problem the redesign fixes.

**The Written-Out Rule.** The band and the already-read tint are written as their own oklch values. Interpolating
amber into violet in oklch passes through magenta.

## 3. Typography

**Display Font:** Asimovian (with Lexend), the wordmark only in the target system. Today it also sets every screen
title, which is a known problem.
**Body Font:** Lexend (with system sans), for the whole interface.
**Reading Font:** Atkinson Hyperlegible (with Iowan Old Style, Georgia), for document text and for titles.

**Character:** a humanist, highly legible reading face for the words, and a clean geometric sans for the machinery
around them. Asimovian is the house signature shared with Polaris and Ivy.

### Hierarchy
- **Reading** (400, 1.25rem default and a setting, 1.7): the document text. Column width comes from the layout, not
  one number: 342, 640 or 660 px.
- **Title** (700, 1.25rem, 1.15): document and sheet titles, balanced with `text-wrap: balance`.
- **Body** (400, 1rem, 1.5): interface text.
- **Label** (600, 0.75rem, 0.1em, uppercase): section labels in settings and the detail panel.

### Named Rules
**The Wordmark Rule.** Asimovian is for the literal name "Glimmer" and nothing else. It is not a heading face.

## 4. Elevation

Flat and tonal today. Depth is a single step from Night Ground to Panel, plus hairlines. There are no shadows. The
sheets are native `dialog` elements that carry their own styling, which is why they read as bolted on. The redesign
introduces real surface steps and a shared sheet anatomy; this section is rewritten when the direction is chosen.

### Named Rules
**The No-Reflow Rule.** The pill, never padding, draws the current word: it uses a box shadow so the text never reflows.

## 5. Components

### Buttons
- **Shape:** full pill (999 px) for every button, filter, field and chip. Role is told apart only by fill.
- **Primary:** Lit Amber fill, Pill Ink text, weight 600, 48 px tall. Used for Add, Resume, Update now and every
  sheet's main action.
- **Quiet:** transparent, one hairline, Page Text. Used for everything secondary.
- **Danger:** transparent, one Danger outline and Danger text.

### Chips
- **Style:** hairline outline, 44 px tall, transparent.
- **State:** the selected chip inverts to Page Text fill with Night Ground text. The state filters mix status (Reading,
  Narrated) with origin (Pasted), which the redesign separates.

### Cards / Containers
- **Cover:** a letter on a flat tint of the document's own hue (`oklch(0.52 0.1 <hue>)`), radius 12 px, or 8 px small.
- **Continue card:** Panel fill, one hairline, 24 px radius. The only card on the shelf.

### Navigation
- **Phone:** a fixed bottom bar of Library, Reading and Settings, Panel fill, one top hairline. Reading appears only
  while a document is loaded. A mini player sits above it.
- **iPad and laptop:** no bar. Settings moves into the library header, and the laptop adds a detail panel at 380 px.

### The Word Pill (signature)
The current word is a solid pill on a band, on the sentence, on a tint of everything already read. It is the only
high-contrast thing in the reading pane. It is settled.

## 6. Do's and Don'ts

### Do:
- **Do** keep every control at least 44 px, and draw a slider's 16 px thumb inside a 44 px hit row.
- **Do** let the pill colour be a setting: read `--pill`, never a hard-coded amber.
- **Do** tell state with more than colour: an On or Off label, a ring on the selected card, a name beside a mark.
- **Do** bundle fonts and icons. The CSP is `font-src 'self'` and nothing loads from a third party at runtime.
- **Do** write UI copy in second person, present tense, plain words.

### Don't:
- **Don't** use generic SaaS and AI-app polish: purple gradients, glass cards on everything, hero metrics,
  badge-everything, pulsing dots.
- **Don't** build a podcast-app clone. The text is the product.
- **Don't** reach for cream, serif and terracotta as a reflex, or for neon and gamer dark mode.
- **Don't** use em dashes or emojis in UI copy.
- **Don't** set screen titles in Asimovian.
- **Don't** use amber on more than one thing per screen apart from the current word and its state.
- **Don't** name a machine in the UI, or explain a design rule to the person using it.
- **Don't** use a side-stripe border wider than 1 px as an accent, or gradient text.
