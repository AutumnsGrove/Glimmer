# Mockups

The UI spec for the player and the library. `PLAN.md` says what and why; these say what it looks like.
Phone first, and the same pane at three widths.

## What is here

Each `*.dc.html` is one board from the design canvas (a self-contained Design Component page).
They need the canvas runtime (`support.js`) to open, so `previews/` holds a still of each one.
`canvas.json` is the canvas index: board sizes and positions.

## Reopening the boards

The boards are sources for Claude's Design canvas (the Design artifact type, runtime contract 0.2.47).
`support.js` is the canvas runtime and is supplied by the canvas, so it is not committed here, and
opening a `.dc.html` straight in a browser shows raw placeholders. To view or edit them, upload the
`.dc.html` files and `canvas.json` into a Design canvas under `project/`.

The stills were rendered by substituting the default pill color (Amber) and the Appearance board's
initial state into each board, then screenshotting in headless Chromium at the board's own size with
the real Google Fonts. Regenerate them the same way after any change to a board. Reset the body margin
when you do: the stills before 2026-12-13 were captured with the browser's own 8 px margin, so their
content sits 8 px right of the board's geometry and the right edge is clipped. `library-laptop.png` is
the first one re-rendered without it.

| Board | Width | Preview |
|---|---|---|
| `Main.dc.html` | phone, 390 | `previews/reading-phone.png` |
| `iPad.dc.html` | iPad, 1024 | `previews/reading-ipad.png` |
| `Laptop.dc.html` | laptop, 1440 | `previews/reading-laptop.png` |
| `Highlight.dc.html` | the highlight at the phone, iPad and laptop measures (342, 640 and 660 px), and the eight pill colors | `previews/highlight.png` |
| `Focus.dc.html` | phone | `previews/focus-phone.png` |
| `Voice.dc.html` | phone, voice picker and engine chain | `previews/voice-phone.png` |
| `Appearance.dc.html` | phone, pill color, typeface, size (interactive) | `previews/appearance-phone.png` |
| `Library.dc.html` | phone | `previews/library-phone.png` |
| `LibraryLaptop.dc.html` | laptop, with a detail panel | `previews/library-laptop.png` |
| `Add.dc.html` | phone, add text, link or file | `previews/add-phone.png` |
| `Resume.dc.html` | phone, resume prompt | `previews/resume-phone.png` |
| `Annotate.dc.html` | phone, a selection with its chip menu, an existing highlight with a note, the header's bookmark toggle | `previews/annotate-phone.png` |
| `Note.dc.html` | phone, the note sheet: the quote, the note, the color, delete, cancel, save | `previews/note-phone.png` |
| `Marks.dc.html` | phone, the Marks list: bookmarks, highlights and notes by chapter, with export | `previews/marks-phone.png` |
| `Book.dc.html` | phone, the Book tab: what the recording adds up to, the paid voice switch, and the two things she can ask of the whole book | `previews/book-phone.png` |
| `BookNarrating.dc.html` | phone, the same tab while a whole-book job runs: its count, its bar and its Stop | `previews/book-narrating.png` |
| `BookFresh.dc.html` | phone, the same tab while a fresh re-narrate runs: the `New take of chapter N` row, its count and Stop, and the note that the old take keeps playing until the new one finishes | `previews/book-fresh.png` |
| `Settings.dc.html` | phone, the build, updates, voice boxes and appearance | `previews/settings-phone.png` |
| `AnnotateLaptop.dc.html` | laptop, the rail's Marks tab, the edit menu on an existing note, the bookmark button, two new keys | `previews/annotate-laptop.png` |

## The chrome directions

`directions/` holds three candidate redesigns of everything around the reader (the shelf, settings, navigation
and the sheets), drawn with the same content so only the design differs. They are plain HTML that opens
straight in a browser with no canvas runtime, like `Icon.html`: open `directions/index.html`. The reading pane,
transport, word highlight, bookmarks and annotations are not redrawn, because they are settled.

| Board | Direction | Stills |
|---|---|---|
| `directions/A-night-shelf.html` | A. Real surface depth, amber for the voice and chalk for every other action | `previews/directions/A1.png` to `A6.png` |
| `directions/B-reading-room.html` | B. An index set in type, almost no boxes, the title is the source switcher | `previews/directions/B1.png` to `B7.png` |
| `directions/C-tinted-by-book.html` | C. A neutral room with colour from the book in focus | `previews/directions/C1.png` to `C7.png` |
| `directions/C-complete.html` | C, second pass: the shelf in All, empty, loading, error and no-match states, the Appearance and delete sheets, settings and Add on a laptop, the iPad, and the eight pill colours on tinted surfaces | `previews/directions/C8.png` to `C18.png` |

Each frame has an id (A1, B3, C6) shown on the board, so a comment can name it. **C is chosen (PLAN D62)** and
`C-tinted-by-book.html` with `C-complete.html` are the spec for every screen outside the reading pane; A and B are
kept as the record. The older boards for the same screens (`Library`, `LibraryLaptop`, `Add`, `Settings`, `Resume`,
`Appearance`) are superseded and are removed in the PR that builds the screen they covered.

`fonts/` holds the six bundled font files the boards use (Atkinson Hyperlegible 400 and 700, Lexend 400, 500
and 600, Asimovian 400), so the boards open offline and need no install. They are the same files the app bundles
from `@fontsource`. The stills were rendered in headless Chromium at each frame's own size, one `.frame` per
image.

## The icon board

`Icon.html` is not a canvas board. It is a plain page that opens straight in a browser with no runtime
and nothing fetched, because the Home Screen icon is judged under a launcher's crop and at 32 px rather
than drawn on a board at three widths. It holds the direction for #99: a cream open book with six gold
sparks drifting up over it, three small and low, two between, one twinkle at the crown, shown from 512
down to 32, under the circle and squircle masks, and on a light and a dark Home Screen. The two masters it
shows are `web/static/icon.svg` and `web/static/icon-maskable.svg`; the rest of the file set comes from
`homelab/scripts/make_icons.sh`.

The mark retires the evening star and the dashed text with the highlighted word (#101), which never read
as anything but a label on a book. There is no lettering in the icon now, so the rename to Glimmer or to
anything else never touches the art.

## Decisions the boards encode

- **Dark only.** There is no light theme. If one is ever wanted it is its own piece of work.
- **Type.** Atkinson Hyperlegible for reading and titles, Lexend for the interface, Asimovian as an
  occasional accent (the wordmark and a few screen titles). The mockups load them from Google Fonts;
  the app must bundle them, per `AGENTS.md`.
- **The highlight.** Already read is a soft tint, the current sentence is a band, the current word is
  a solid pill and the only high-contrast thing on screen. The pill uses a box shadow, not padding,
  so it never reflows.
- **Pill color is a setting.** Eight options (Amber, Coral, Rose, Violet, Sky, Teal, Green, Chalk),
  the same dark text on each, chosen once or per document. The default is Amber.
- **Voice.** Heart is the default (D16). The picker shows the engine chain in order with its state
  and cost, and says that a new voice renders new audio rather than replacing the old.
- **Targets.** Every control is at least 44 px, including the seek bar and the sliders, which draw a 16 px thumb inside a 44 px hit row. The switch has a moving thumb, a check when on, and an On or Off label, so state never rests on color.
- **Layout.** The current line sits in the middle of the screen, and the screen stays awake while audio plays. Phone has the transport in the thumb zone, iPad
  a floating transport, laptop a contents rail, the pane, and transport and voice on the right.
- **The breakpoints are the design's, not the boards'.** 768 and 1280 (`web/src/lib/viewport.ts`). 1280 is the
  laptop reader's own arithmetic: 280 px of contents, the 660 px text column and 340 px of marks and
  transport add up to it. A window narrower than that gets the iPad shape, with its 640 px measure, because
  the laptop shape has nowhere to go below it (#79). The boards are drawn at 1440; nothing is measured from
  that number.
- **Every layout has a door to Settings.** The phone's is the bottom navigation. The iPad and the laptop draw
  no navigation at all, so the door is a button in the library's header row, beside search and add (#78). A
  screen nobody can open is not done, however good it looks. `LibraryLaptop.dc.html` draws it, and its still
  is rendered from it; the iPad's library is the phone board's single column with this header in place of the
  nav, and it still has no board of its own.
- **Placeholders.** The sample book is Moby-Dick (public domain). Titles, durations and percentages
  in the library are made up. The typeface choices on the Appearance board are not final.

- **Marks (S7, `PLAN.md`).** A mark is a bookmark, a highlight, or a highlight with a note. Selecting text
  opens a floating menu of three controls: Highlight (applies the last color), Note, Copy. Tapping an
  existing highlight opens Note, the four colors, Copy and Remove. A highlight is a tint with a 2 px
  underline in its own color, so it never looks like the read tint or the pill, and a note adds a small
  speech-bubble glyph after the text: the state is the underline and the glyph, and the color only says which.
  The four mark colors (Sky, Rose, Green, Violet) are separate from the pill color and do not change with it.
- **Marks list.** One sheet on a phone, the rail's second tab on a laptop (Contents | Marks | Book). Filters are
  All, Bookmarks, Highlights, Notes, with the selected one carrying a check as well as its fill. Each row
  seeks on tap. Export is two buttons: Copy Markdown and Download .md.
- **The book's own tab (S-slice, #83).** The third tab is what she can ask of the book rather than of the chapter in
  front of her: four rows of fact (chapters, recorded length, what is left, and what the paid voice charged,
  that last one only when it charged anything) and two actions. "Narrate the rest" is the whole book and is
  the one action that asks first, in the numbers it will spend: a book is hours of synthesis and possibly
  money. "Re-narrate chapter N" is the chapter on screen and takes one tap, because one chapter is not a
  decision. While a job runs the first of those becomes "Stop narrating", which asks nothing: stopping is the
  safe direction. Neither action is a one-item menu pretending to be one, and the tab has room for the
  whole-book voice pass when that lands. While anything is recording, the actions are replaced by one row per
  running job (what it covers, how far it has got, a bar, a Stop each), because the queue runs two and a
  whole-book job used to run with no sign of it anywhere (`BookNarrating.dc.html`, #48).
- **The header.** A phone's header has the bookmark toggle, Aa and More, as before; More opens the sheet, whose
  tabs are Contents, Marks and Book, the same trio as the laptop rail. The laptop pane's header has the
  bookmark toggle beside Focus and Aa. The bookmark toggle is the one new control the bookmark slice builds,
  and the book's actions cost no control at all: they went into the tab rather than into a sixth button the
  phone's header row has no room for.
- **Keys on a laptop.** `H` highlights the selection and `N` opens the note.
- **A chapter row is a door (#84).** The detail panel's chapters open the reader at that chapter, as every
  other chapter row does: the reader carries `?chapter=3`, so a chapter can be linked to, bookmarked or pasted
  into a note. The address bar keeps it true as she moves between chapters, without a history entry per chapter,
  which is what makes the URL of a book worth copying. Junk in the query, or an index the book does not have,
  falls back to where she left off. Rows are 44 px targets. The address also names the sentence she is on
  (`&chunk=146`, and `&word=2` for a word in it), and a link carrying one opens on that word without playing and
  without moving her saved position (D46). A `chunk` with no `chapter` is looked for in her saved chapter only.
- **Confirmation.** Remove (the edit menu) and Delete (the note sheet) are destructive, so each asks first, with the
  same dialog the library's delete uses. That dialog is not part of these boards.
- **Not drawn here.** The on-screen keyboard (the note sheet lifts above it), selection handles' hit areas
  beyond the system's own, and what a mark looks like on text the narration has not reached (it is the same).
- **Icons.** The glyphs drawn on these boards are placeholders. The app uses Lucide (`@lucide/svelte`, bundled at
  build time, D51), so where a board's drawing and the built icon differ, the built icon is the spec. The map is in
  D51. The skip buttons keep their "15" as text over the icon.

## Not drawn yet

Settings and the update handshake (D20), and the cold-fetch spinner for a chapter that has
to come back from the vault.
