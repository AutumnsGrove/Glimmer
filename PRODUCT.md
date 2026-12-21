# Product

## Register

product

## Users

One person, Autumn, on her own Tailscale network. The phone is the primary surface, usually in the evening or in
bed, often with the screen dim and the text going past at the speed of a voice. The laptop is the second surface,
for longer sessions and for adding things. There is no signup and no one else to impress.

Other homelab apps send things in: Harbor submits saved articles, Ink will send notes, Polaris will send answers
worth hearing. She meets those documents on the shelf and in the reader without having visited Glimmer to put them
there.

## Product Purpose

Glimmer turns text into a book that reads to her and shows her where it is. Paste text, give it a link, or drop in
an epub, and it narrates the document while a moving word highlight follows the voice and the page follows the
word. It is also the shared narration service for the rest of the homelab: other apps host their own readers and
borrow Glimmer's audio, timings and highlight.

Success is listening without friction. She opens the app, the thing she was in the middle of is the first thing she
sees, and one tap puts the voice back where she stopped. Everything else (the shelf, settings, sheets, navigation)
exists to get her into the reading pane faster and to keep the machinery out of her way.

## Brand Personality

Quiet, lit, close. The metaphor is one lit thing in a dark room: the current word. The rest of the interface is
the room, and it should feel like a well-made room rather than an absence of one. It should feel like it belongs
to the same house as Polaris and Ivy (calm, warm-leaning, night-sky, nothing shouting) while being recognisably
its own. Premium in the way a good e-reader is, through restraint, hierarchy and careful type, not through effects.

Three words: **lit, calm, bookish.**

## Anti-references

- **A settings page that is a list of facts.** Version stamps, fine print and outlined buttons at equal weight, with
  nothing telling her which line matters.
- **Generic SaaS and AI-app polish.** Purple gradients, glass cards on everything, hero metrics, badge-everything,
  pulsing status dots, marketing verbs.
- **A podcast-app clone.** Glimmer is for reading along. The text is the product, not an episode list with a play
  button.
- **A letter on a coloured square, repeated.** The cover is the shelf's one chance at identity. Tiles that all look
  alike make every document read as the same thing.
- **Cream, serif and terracotta as a reflex.** The "tasteful AI" palette. The identity comes from the evening room
  and the lit word, not from a paper cliché.
- **Neon and gamer dark mode.** High-saturation glows, RGB accents, anything that reads as a hacker tool.

## Design Principles

- **The player is the product; every other screen is in service of it.** The reading pane, transport, word
  highlight, bookmarks and annotations are settled and are not redesigned. Chrome earns its space by getting her
  into them faster.
- **One lit thing per screen.** The amber that belongs to the current word also means "where you are" and "what is
  live" everywhere else, and nothing else. If everything is amber, nothing is lit.
- **The shelf answers one question first: where was I?** The document she is in the middle of is the first and
  largest thing. Browsing comes second, and filtering by who sent it comes after that.
- **Say where it came from.** A document from Harbor, Ink or Polaris is an article, a note or an answer, and the
  shelf shows that honestly instead of dressing every document as a book.
- **Hierarchy before decoration.** Weight, scale and surface depth rank things. A hairline and a pill are not a
  hierarchy.
- **Calm over clever.** Motion shows state and nothing else. Nothing pulses unless something is in flight.
- **Say what it is, in plain words.** Second person, present tense, no em dashes, no emojis, no machine names, no
  explaining the design to the person using it.

## Accessibility & Inclusion

Every control is at least 44 px tall and wide, including the seek bar and sliders. A state is never carried by colour
alone: switches say On or Off, the selected card has a ring, and a source has a name as well as a mark. Focus rings
are always visible. `prefers-reduced-motion` is honoured everywhere. Reading text uses Atkinson Hyperlegible, chosen
for legibility, and text size is a setting. Dark only, with contrast that holds at night on a dim phone. There is no
third-party font, icon or script at runtime: fonts and icons are bundled or absent.
