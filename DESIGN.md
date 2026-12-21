---
name: Pocketmark
description: A calm personal workspace for a bookmark library.
colors:
  ink: "#12161f"
  muted: "#5f6b7d"
  paper: "#fff"
  bg: "#f2f4f8"
  sidebar: "#f2f4f8"
  surface: "#f7f8fb"
  line: "#e4e8ef"
  control-line: "#7f8a9d"
  control-line-dark: "#6b778b"
  accent: "#0b7a6b"
  accent-hover: "#096b5d"
  accent-soft: "#e2f4f1"
  on-accent: "#fff"
  danger: "#b42318"
  danger-solid: "#b42318"
  danger-solid-hover: "#912018"
  success: "#0a6d60"
  focus: "#0b7a6b"
  status-ready: "#0a6d60"
  status-ready-soft: "#e2f4f1"
  status-failed: "#b42318"
  status-failed-soft: "#fee4e2"
  status-pending: "#8a5300"
  status-pending-soft: "#fff3d6"
  status-neutral: "#5f6b7d"
  status-neutral-soft: "#eef1f6"
  favorite: "#d1491f"
typography:
  headline:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "34px"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-.8px"
  title:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "14px"
    fontWeight: 600
    lineHeight: 1.5
  body:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "14px"
    lineHeight: 1.5
  subheading:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "15px"
    fontWeight: 600
    lineHeight: 1.4
  label:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "12px"
    fontWeight: 550
    lineHeight: 1.5
  reader:
    fontFamily: "Figtree, -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "17px"
    lineHeight: 1.95
rounded:
  small: "4px"
  control: "6px"
  field: "10px"
  menu: "10px"
  button: "12px"
  toast: "16px"
  card: "18px"
  panel: "20px"
  dialog: "24px"
spacing:
  compact: "8px"
  row: "12px"
  standard: "16px"
  section: "24px"
  workspace: "32px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.control}"
    padding: "8px 12px"
    typography: "{typography.label}"
  button-primary-hover:
    backgroundColor: "{colors.accent-hover}"
  button-subtle:
    backgroundColor: "{colors.paper}"
    textColor: "#475467"
    rounded: "{rounded.control}"
    padding: "8px 12px"
    typography: "{typography.label}"
  input:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "10px 12px"
  bookmark-card:
    backgroundColor: "{colors.paper}"
    rounded: "{rounded.card}"
  capture-status:
    backgroundColor: "{colors.status-neutral-soft}"
    textColor: "{colors.status-neutral}"
    rounded: "999px"
    padding: "4px 10px 4px 8px"
    typography: "{typography.label}"
  tag:
    backgroundColor: "#eef1f6"
    textColor: "#475467"
    rounded: "{rounded.small}"
    padding: "2px 6px"
---

# Design System: Pocketmark

This document is the source of truth for current interface design rules.
Record validation evidence and its testing limits in the PR; keep generated
artifacts outside version control as described in [AGENTS.md](AGENTS.md).

## Overview

**Creative North Star: "The Calm Personal Library"**

A calm workspace for a strictly personal library. Soft panels float on a tinted ground, with teal controls that keep attention on saved material and practical actions. The interface uses Figtree, authored outline SVG icons and restrained borders.

Density serves finding and organizing; reading deliberately opens into a larger type size and generous measure. The React interface uses locally compiled shadcn/ui primitives styled with Pocketmark’s semantic CSS tokens. Assets, including the Figtree font files, remain embedded in Go; no font is fetched from another origin.

**Key Characteristics:**
- Compact library rows with visible actions and labeled capture states.
- Teal selection and action cues on floating panels over a cool tinted ground.
- Responsive navigation and a comfortable reader in the same visual language.

## Component consistency and identity

Each component type keeps its own visual identity within the shared palette,
typography, spacing rhythm and icon system. Toasts, popovers, menus, dialogs,
buttons and fields remain recognizable as distinct components. Every instance
of the same component and documented variant follows one canonical treatment
throughout the application, including inside other components and overlays.

Before adding or changing an instance, identify its existing implementation,
owning styles and component rules below. Reuse its shared primitive and base
styles. Preserve its identity across screens:

- **Color:** semantic roles for surfaces, text, icons, borders, accents and status.
- **Shape:** corner radii, border treatment, shadow and component proportions.
- **Typography:** font family, size, weight, line height and text hierarchy.
- **Composition:** padding, gaps, icon sizing and alignment, content hierarchy
  and placement of actions.
- **Interaction:** hover, active, focus, disabled and loading treatments, plus
  the component's motion and dismissal behavior where applicable.

Light and dark themes express the same identity with their respective semantic
tokens. Responsive layouts may wrap, resize or reposition content while keeping
the component's visual signature and reachable controls. Existing documented
variants, such as primary/subtle buttons or status icons, retain their explicit
differences. A screen, feature or nesting context alone does not create a new
variant. For example, every toast uses the shared toast panel and action styling;
every instance of a given popover uses its established popover treatment.

Keep common rules in the owning component or shared stylesheet. Scope secondary
surface refinements as defined under Layout; local overrides must preserve the
base component identity. When a new variant or a deliberate identity change is
needed, document its purpose, defining properties and allowed differences here,
then update all affected instances and states together.

For interface changes, compare the affected component with existing instances
of the same type and variant across its relevant screens and nesting contexts.
Check desktop and phone layouts, both themes, theme switching while visible and
the affected interaction/status states. Assess visual consistency, palette
conformity and accessibility separately; record coverage and limits in the PR
as required by the design review policy.

## Colors

The palette is cool and restrained; the frontmatter records the reusable CSS color properties.

### Primary
- **Teal:** accent identifies primary actions and selected controls; accent-hover darkens interactive emphasis, accent-soft supports selected or hovered surfaces, and focus supplies keyboard outlines. The same accent anchors the bookmark mark and installable icon.

### Neutral
- **Ink and muted gray-blue:** ink carries titles and body text; muted carries secondary descriptions and metadata.
- **White paper and cool surfaces:** bg is the page ground behind floating panels, paper is the panel and content surface, and surface supports result headers, menus and secondary containers. Line defines quiet dividers.
- **Semantic status:** success marks ready/read states; danger marks failed states and destructive affordances. Capture status has its own `status-*` ink and `status-*-soft` tint pairs (ready, failed, pending, neutral) so badges and the reader state panel stay in step across themes; pending and processing use amber with explicit labels.
- **Favorite:** a warm `favorite` orange fills the selected favorite star on cards, rows and the favorite toast, with the same value in both themes.

**The Action Accent Rule.** Use teal for primary actions, selection and focus. Success shares the teal family and is always paired with a label and icon; failure uses red, pending uses amber.

## Themes

Dark is the default for new browsers. A toggle in the workspace header and on the sign-in screen switches between dark and light; `pocketmark-theme` stores the explicit choice locally. `/theme.js` applies it before the stylesheet loads. Blocked storage falls back to dark without preventing use.

The frontmatter colors describe the light palette. [The semantic stylesheet](internal/webui/static/style.css) defines the light and dark token values used by the interface.

Dark controls, dialogs, cards, metadata, highlights and selection share the theme; original saved-page layouts keep their source appearance. Primary-button foregrounds use `--on-accent`: white on the light accent and deep green (`#05231f`) on the dark accent. Native controls follow `color-scheme`; browser theme color follows the selected page ground. Print uses a white reader surface and black text.

Every added or modified component must match both the design system and the active theme's palette. Use semantic tokens for surfaces, text, icons, borders, hover, focus and status; resolve their light and dark values independently. A matching layout or readable contrast alone does not establish theme conformity. Check the rendered component in both themes, including its interactive states, before delivery. Approved accent surfaces retain their accent treatment in both themes, with foreground colors chosen for that surface rather than the page ground.

Entered search text uses `ink`; mobile action labels use the readable `muted` token rather than the desktop icon gray. The sign-in theme toggle keeps a translucent hover surface over its deep teal introduction panel. Programmatically focused Settings headings use the same teal outline as other keyboard targets. Quiet Delete actions in files and annotations use `danger` on hover and focus, independently of their position among other actions.

API documentation operation blocks take their frame, tint and summary border from the method hue mixed into `line` and `paper`; the active tab underline uses `accent`. Method badges keep fixed white-labelled hues in both themes (GET `#245e9b`, POST `#0a6d60`, PUT `#875412`, DELETE `#b42318`, others `#5f6b7d`), declared once as `--method-*` in the API docs stylesheet. API documentation applies theme tokens to expanded response headers, examples and SVG paths as well as the collapsed overview; forced colors retain system icon colors. Operation permalinks are separate, labeled keyboard targets beside the summary buttons. Generated parameter fields have accessible names, and scrollable code examples can receive keyboard focus. On phones, each response stacks its status code above its description, and each schema property stacks its name above its type and description, so descriptions keep the full width; the response column headings and the empty "No links" cell are hidden.

<a id="approved-secondary-refinements--1-november-2026"></a>

The app, API documentation and extension share an interruption-safe theme controller. The extension supplements its original dark palette with a locally stored light theme, keeping the field order and bottom save action. Shared local theme/name modules are checked by `scripts/sync_ui_assets.py`; no runtime dependency is added.

Secondary surfaces use the existing palette and field boundary tokens.

### Floating selection bar

The selection bar is a floating panel in the active theme: `paper` fill, `ink` labels and outline icons, a 1px `control-line` border and `danger` for the Delete icon. Hover tints the button with a translucent `ink` wash; keyboard focus uses the shared `focus` outline. With a hover-capable fine pointer the actions are icon-only 44px buttons with a tooltip on hover and keyboard focus, while touch devices keep visible labels. The actions are Move, Tags, Favorites, Read/Unread and Refresh captures, then Delete and the clear-selection icon, which is always icon-only. The visible label stays in each button's accessible name. There is no More menu. The bar wraps only when space requires it, without hiding actions. Read uses the circle-check icon whenever at least one selected bookmark is unread; Unread uses the clock icon when every selected bookmark is read, including selections outside the current results.

Action panels use the active theme's `paper`, `ink`, `line`, `control-line` and `accent-soft` tokens. They open above their desktop trigger with protected keyboard focus. Move offers a searchable collection list and Move here; Tags retains the wrapping tag picker and explicitly replaces existing tags. Favorites and reading status offer two explicit commands without an extra apply step. Capture refreshes have a confirmation, and deletion has one destructive confirmation with Cancel focused first. Bulk actions preserve the full frozen selection. Status changes offer Undo, preserving newer metadata and status changes.

On phones, a compact selection count, Actions launcher and clear-selection control leave room to select more bookmarks. Actions opens a bottom sheet with labeled full-width rows. Choosing an action replaces the sheet contents; Back returns to the action list without stacking dialogs. Controls have at least 44px targets, the sheet scrolls on short screens and its footer remains reachable. Actions and clear-selection use the same panel colors as the desktop bar, and the sheet matches the active theme.

## Typography

**Body and interface font:** Figtree, one embedded variable font (weights 300 to 900, Latin and Latin Extended subsets, SIL Open Font License in `internal/webui/static/fonts/OFL.txt`), with the system sans stack as fallback while it loads. There is no separate display face; titles use the semi-bold to bold weights of the same family. The Chrome extension does not load the font and keeps the system sans stack, because its toast runs inside arbitrary pages. Monospace is used for generated credentials, including API keys, authenticator setup keys and recovery codes.

The hierarchy is compact: headline for library headings, title for bookmark names, body for the base interface, and label for buttons and field labels. Subheading (15px, weight 600) titles sections and cards inside a page: Settings section and guide headings, Settings card titles, the reader notebook and state panel headings, API documentation access, and list-view bookmark titles on phones. Secondary metadata commonly uses (11px–13px); 11px is the smallest interface text, including keyboard hints. The workspace wordmark is 18px at weight 700. The API documentation title follows the headline (34px, 26px on phones); the sign-in card heading uses 26px at weight 700. Settings theme-preview thumbnails draw miniature text (5px–7px) as illustration, not interface type. Dialog headings use 22px at weight 700; the selection action panel heading is 18px. The article reader title scales from 28px to 41px on desktop and from 27px to 34px on compact screens. The sign-in introduction uses (42px) on desktop and (30px) on phones; this is an entrance-specific treatment, not a general display scale.

Login/MFA, settings, help and API documentation use 13px labels/hints and 14px body copy on desktop. Phone fields use 16px.

**The Reading Measure Rule.** Keep reading text within 70ch and give it more leading than workspace metadata.

## Layout

The main column uses the full workspace width unless navigation is pinned. Desktop navigation is a floating 280px panel inset 16px from the viewport edges, with a 20px radius, a border and the card shadow; pinning it reserves 312px. On smaller screens and touch devices, navigation opens in a full-height native dialog drawer up to 320px wide. The workspace header is (64px) tall (58px at 900px and below) and has no bottom rule at rest; library content has (32px) horizontal padding and a maximum width of (1680px). Between (901px) and (1150px), horizontal padding becomes (24px).

At (900px) and below, header and library padding become (20px). At (600px) and below, the workspace header uses (12px) horizontal padding and library content (16px), search spans its own row, header actions expand, fields use (16px) text, forms become one column, and bookmark actions move beneath metadata. The reader becomes a full-height edge-to-edge dialog. The sign-in split layout stacks on phones.

In the library, the workspace header stays at the top while the page scrolls. The search field slides up and docks between the header's own controls (up to 600px wide), and the header then gains a `line` rule, the card shadow and an icon-only Add bookmark button in place of the workspace badge. Below a 960px header the breadcrumb gives its space to the docked search; at (600px) and below the theme toggle does too. There is one search field, so its text and focus survive docking; Tab and Shift+Tab move between the header's Add button and the docked search. Searching while docked shows the first results directly beneath the header and keeps the search docked, even for a short list. Keyboard focus is never hidden behind the header. The Tags page and Settings keep their own headers.

Library results use one unboxed toolbar beneath search: the result count on the left, selection help, Select all, the Filter button, Refresh, the labeled sort button and view switch together on the right. Select all selects every bookmark on the page without a prior selection. It shares the sort button's type and height, takes the soft accent fill and reads “Unselect all” once the whole page is selected; phones keep it in the Actions sheet. The Filter button shares the sort button's type and height and opens a compact menu centered beneath it, as wide as its longest badge. Its choices grow to 44px on phones and touch devices. The menu offers the Captured and Capture failed badges, one at a time; choosing the current one again clears the filter. A neutral row tint and an outline around the badge mark the current choice. While a status filter is active, including Waiting to capture or Saving… from a saved address, the button takes the soft accent fill with a count. Controls wrap into reachable rows on phones. Capture status appears on each bookmark, without a library-wide capture summary. Selection leaves these controls in place and opens a floating action bar near the bottom of the viewport.

Desktop list rows place the favorite star and a site icon (or neutral bookmark icon when unavailable) before the title and description, with domain and tags in separate columns. Narrow screens retain the stacked metadata layout. The list has its own rounded outline beneath the toolbar. Rows retain trailing state/actions. Select bookmarks by clicking or tapping a free area, using Shift for a range or dragging a mouse selection rectangle; titles and action buttons retain their actions. Focused bookmark groups support Space and Shift+Space, with Escape to clear. A floating selection bar shows the total selection count, with every action exposed on desktop and a clear-selection icon named for assistive technology. Phones open the action list and its dedicated forms in a bottom sheet; page padding and toast placement follow its measured height. Its help panel opens on click or keyboard and fits phone widths. Grid uses auto-filled columns with a minimum target of (260px), a (16px) gap and one column on phones. Switching view retains the same bookmark structure and state. Reuse the compact spacing rhythm recorded in the frontmatter rather than introducing spacious promotional sections.

Beneath the results, pagination centers Previous, “Page N of M” and Next, followed by a labeled Per page picker (20, 40, 100 or 200) built on the shared select. The bar appears when more than 20 bookmarks match; with a single page only the picker remains. Choosing a size returns to page 1, keeps focus on the picker and becomes the remembered preference; the URL records a size only when it differs from that preference. The trigger is compact (36px, with the 12px label type the toolbar buttons use) with a fine pointer and follows the shared 44px, 16px field size on phones and touch devices. Previous and Next keep the 36px button height with a fine pointer and grow to the 44px touch target on phones and touch devices. At 600px and below, the Filter and labeled sort buttons also grow to 44px, matching Refresh and the view switch.

Keep the library's icon actions, mobile Actions disclosure, sort button/menu, grid geometry and density, with the desktop list-row layout described above and the approved search text and mobile action label colors defined under Themes. These library rules belong in `style.css`; preserve its unrelated rules. Secondary refinements belong in `secondary.css`, scoped to login/MFA, settings, help, API documentation, the collection hint and the reader notebook. The settings desk and remote backup panel keep their component-specific rules in `frontend/src/features/settings/desk.css` and `backups.css`. The article panel, capture states and reconstructed article use the locally scoped `reader.css`, `reader-state.css` and `reader-article.css`. Never broaden those selectors to generic application controls.

## Focus and motion

Keep visible keyboard focus and reachable actions in both themes at desktop and phone widths.

Motion preserves context: selected tags settle into their new positions over 180ms, while new tags receive a 150ms entrance. Collection, search and layout changes use a short 180ms content fade; background refreshes stay still. Native dialogs establish depth in 220ms and exit in 140ms, with a matching backdrop; tag suggestions use a 120ms fade. Removed bookmarks exit over 140ms while remaining rows or grid cards settle into place over 200ms; exit layers are inert and hidden from assistive technology. Actions and focus changes never wait for motion. Repeated actions replace in-flight animations. Reduced motion removes spatial transitions and content fades while retaining 80ms control-color feedback. Native overlay transitions progressively enhance the browser's immediate default behavior.

Notes/files and help disclosures use 160ms opacity feedback with immediate reduced-motion fallback.

Manual light/dark changes crossfade the complete view over 240ms using native browser snapshots, keeping text and surfaces synchronized. The first render uses the saved theme immediately. Repeated toggles interrupt the fade and preserve the latest choice; reduced motion and browsers without View Transitions switch immediately. The snapshot overlay does not intercept pointer input.

## Elevation & Depth

Borders and tonal layers organize the workspace. The selected view toggle has a small inset surface lift; dialogs, drawer and toast carry ambient shadows. Focus uses an outline, not an elevation effect. List rows are the one exception: dividers and the shared container would clip an outline, so a focused row shows an inset 3px `focus` bar on its leading edge.

### Shadow Vocabulary
- **Selected view:** `0 1px 3px #10182820`.
- **Toast:** `0 6px 24px #10182825`.
- **Dialog:** `0 24px 60px #10182838`.
- **Floating navigation panel, cards and results container:** `0 1px 2px #1018280a, 0 6px 18px #1018280a` in light, none in dark (borders separate them).
- **Navigation drawer on phones:** `12px 0 40px #10182820`.
- **Selection bar:** `0 14px 40px #00000059`.
- **Tooltips and menus:** `0 8px 24px #10182833`, including popovers, select panels, tag suggestions and the reader format tip.
- **Right-hand side panels (reader, API key detail):** `-12px 0 40px #10182820`, the drawer shadow mirrored.
- **Range thumbs and pressed filter segments:** the selected-view shadow, `0 1px 3px #10182820`.
- **Settings theme previews** draw a miniature window with `0 4px 12px #10182830` as part of the illustration.
- **Grid card hover:** with a hover-capable pointer and motion allowed, grid cards lift 2px and take `0 6px 18px #1018281f`; list rows and focused cards stay still.

**The Floating Panel Rule.** Panels and cards sit on the `bg` ground with a 1px border; in the light theme they also carry the soft card shadow (`--shadow-card`), which is none in the dark theme. Reserve substantial shadows for dialogs, menus and transient feedback.

## Shapes

Radii come from one scale: 4, 6, 10, 12, 14, 16, 18, 20 and 24px, plus 999px for pills and switch tracks and 50% for round marks. Controls use restrained rounded corners; smaller tags and action buttons use the small radius, controls and text inputs the control radius, the search box 14px, icon-only selection-bar buttons and settings cards 12px, grid cards and the results container 18px, panels and the selection bar 20px and dialogs 24px. Menus, popovers, select panels, help panels and bordered content boxes inside panels (code, images, notices) use the 10px menu radius; compact tooltips such as the reader format tip keep the 4px small radius. The extension uses 10px for its controls and keeps its compact 6px choice panel. A nested surface flush with its parent's edge takes the parent radius minus the border (the grid card header's 17px top corners). On coarse pointers, card tags draw a `4px / 13px` elliptical radius so the 4px corner survives their transparent 44px hit-area border. Inline text highlights use 2px, and Settings theme-preview thumbnails may use 1px detail corners. Dense list rows have square internal edges within a shared softly rounded results container. Borders are generally (1px). Outline SVG icons use rounded caps and joins with a shared (24 × 24) viewBox and (1.7) stroke width; most visible icons are (15px–18px). Icons at 14px and below (capture status, choice checks) use a 2px stroke to stay legible; the 36px empty-state illustration uses 1.2.

## Components

### Buttons
Center button text horizontally and vertically within the control. When an icon
accompanies a label, center the icon and label together as one group. Navigation
and menu rows retain their documented left-aligned layout, except the centered badges of the Filter
menu.

Compact and direct. Primary actions use teal with `--on-accent` text, subtle actions use the active theme’s neutral control surface and border, and icon actions use transparent backgrounds. Primary and subtle controls use the shared control radius and label type. Hover changes background or border with (160ms ease-out) transitions. Keyboard focus has a (2px) outline and (3px) offset; disabled buttons use (.48) opacity. Phone actions increase their target dimensions where the layout requires it.

Use the primary button to start or submit a panel’s main task, or to recover from an empty view. “Create API key” opens the form with the teal accent and its `--on-accent` text in both themes. When it is open, the submit button takes the primary treatment and “Cancel” uses the neutral treatment. Navigation, informational disclosures and alternative actions stay quiet. Destructive confirmations use the danger treatment: a solid `danger-solid` fill with white text, darkening to `danger-solid-hover`, the same in both themes; quiet discard controls signal danger on hover and keyboard focus. Selection and focus keep their own cues without promoting a control to primary.

### Chips
Small rectangular tags use the small 4px radius, the neutral `control-hover` fill with `control-ink` text, short padding and compact type. Card tags and the sidebar quick-filter tags share this treatment. Hover or active filter states use the soft accent and teal text (sidebar tags add a `focus` border). Active filter chips use the same 4px radius. Long labels truncate rather than widening the navigation drawer. On phones and coarse pointers, card tags keep their compact look but extend their hit area to 44px tall with a transparent block border offset by a matching negative margin; when tags wrap, neighboring rows share the space between them.

### Segmented control

Quick filters above library search sit on a single recessed track. A raised white thumb in light mode and a pale teal thumb in dark mode mark the current destination. Fine dividers separate neighboring inactive segments. Center each label with its navigation icon and drop the icons when the track is too narrow. Keep the four labels on one line with 44px minimum targets on phones.

Tab enters the native radio group. Arrow keys switch destinations and slide the thumb into place over 180ms. Reduced motion makes the change immediate. Tag filters stay active when switching segments. A named collection leaves the four global destinations unselected.

### Capture status

Library cards in grid and list views render capture status through one component (`CaptureStatus`); the reader's state panel reuses the same ink and soft tokens, icons and spinner at 20px. Each badge state is a rounded pill with a 14px outline icon (2px stroke), a visible label in label type, and a tooltip that explains the state. Ink and tint come from the `status-*` / `status-*-soft` token pairs, defined for light and dark in `style.css`.

| Status | Token pair | Icon | Motion |
| --- | --- | --- | --- |
| Waiting to capture (`pending`) | `status-pending` | spinner | rotates |
| Saving… (`processing`) | `status-pending` | spinner | rotates |
| Captured (`ready`) | `status-ready` | circle-check | none |
| Capture failed (`failed`) | `status-failed` | circle-alert | none |
| Not captured (no status) | `status-neutral` | circle-dashed | none |

In-progress states share one spinner (900ms linear turn); the label, not the motion, distinguishes waiting from saving. Under `prefers-reduced-motion: reduce` the spinner is replaced by a still clock icon. The label text stays the single source of meaning: icons are decorative (`aria-hidden`), never shown alone, and color is never the only signal. The underlying status values (`pending`, `processing`, `ready`, `failed`) are unchanged; displayed wording lives in one label map. The tooltip (`title`) only adds detail for pointer users; touch and keyboard users rely on the visible label. Badge placement and card actions remain unchanged.

### Toasts

All application feedback shares one toast treatment in `style.css`, including
the library, reader, settings and native dialogs. Use the active theme's
`surface`, `ink` and `line`, a 16px radius, a 1.5px border, the toast shadow, 13px text and a
20px outline icon. Keep a 60px minimum height, 12px gaps and wrapping messages
within 560px or the viewport minus 32px. The centered bottom position respects
the safe area and moves above the library selection bar.

Informational feedback uses the info icon in `muted`; errors use a stronger treatment: `--toast-bad-bg` fill, a `--toast-bad-line` border, a filled round warning badge and a solid action button with `--toast-bad-on` text. Favorite feedback retains its star, filled
when added, using the `favorite` color in both themes, as on bookmark cards. Every toast
action uses the same 44px minimum target, 6px radius, `accent-soft` background
and `accent` foreground (`focus` in dark mode), with `control-hover` on hover
and a visible `focus` outline. Preserve the existing durations, focus pause,
Undo and HTML retry behavior.

The Chrome extension uses a check in its success color for a confirmed save
and a warning icon for a failed or partial save. The extension's in-page toast keeps its own compact 12px radius and 1px border. Confirmation appears below the
popup header for 3.5 seconds after success or 8 seconds after failure. Keyboard
or pointer interaction keeps the popup open. The source page retains its own
bottom toast. Both use the extension theme, enter and leave with a short fade
and slide, and appear without motion when reduced motion is requested.
In Chrome’s toolbar, a white
check on the fixed success-teal badge marks a saved URL beside the app mark.

### Cards / Containers
Grid bookmark cards use the 18px card radius, white background, a line border and the card shadow in light; selection changes both fill and border without a checkbox. A softly tinted header groups the domain and the favorite star, with the full saved URL available on hover. The capture state and remaining actions stay in the footer. List mode removes individual card rounding, separates rows with dividers and retains the same selection, tags, capture labels and actions.

### Inputs / Fields
Field boundaries use control-line (#7f8a9d) in light mode and #6b778b in dark mode, providing at least 3:1 against their adjacent field surfaces. Quiet separators keep the line token. Fields retain the control radius and (10px 12px) padding. Focus has a (2px) outline and (2px) offset. Search applies its outline around the complete search container. Read-only fields use the surface fill; form errors appear inline in danger text. Bookmark fields validate the server’s UTF-8 size limits before submission and identify the field to correct. Network/session failures give recovery instructions while retaining unsaved work.

Checkboxes are native 15px inputs tinted with `accent-color: var(--accent)`; `color-scheme` themes their unchecked box. Each sits in a label with its text, which grows to a 44px target on phones.

Collection name fields show a red message only when the server UTF-8 limit is exceeded.

Text disclosures (bookmark description and notes, session details, backup diagnostics, API docs access) hide the native marker and lead with the authored chevron-right icon at 16px, rotated 90° when open over 160ms (immediate with reduced motion).

Single-choice selectors use the same field boundary and an authored chevron. Their option panels use the active theme's paper, ink, line and accent-soft tokens, a compact radius and a restrained shadow. The current choice is identified by a teal check and selection treatment; focus is visible independently. Collection choices retain their hierarchy, and long lists scroll within the available space. Menus stay reachable within dialogs, the extension popup and phone viewports, with at least 44px option targets on phones. Keyboard and assistive-technology users can identify, open, navigate and dismiss each selector. The extension's tag suggestions follow the same theme-matched menu vocabulary while retaining free-form tag entry.

Authenticator setup pairs a QR code on white with a labeled, read-only manual key. Recovery codes use selectable, scrollable text in a bordered surface, with a copy action and a manual-selection fallback.

### Navigation
The floating navigation panel combines outline icons, sentence-case labels and compact counts. Its Pocketmark mark is the canonical `internal/webui/static/icon.svg`: a lowercase “p” on a teal square, with the same fixed brand colors in both themes. Initialization, sign-in/MFA, navigation, settings, API documentation, favicon/installable app, the Chrome extension and README reuse this asset. `scripts/sync_ui_assets.py` renders it to `favicon.ico` and, with square corners because iOS rounds them itself, `apple-touch-icon.png`. Preserve each surface’s existing mark dimensions and use empty alternative text beside the Pocketmark name. Active navigation uses the soft teal and stronger text.

On desktop, resting the pointer at the left edge for 100ms opens navigation over the library; overshooting onto the window frame counts as resting. Leaving gives the pointer 200ms to return before the panel starts closing. The header menu opens it immediately, keyboard focus keeps it visible and Escape dismisses it. Pinning the panel reserves its width and persists in the browser. On smaller screens and touch devices, the header opens a modal drawer. Its close button, Escape, backdrop and destination choices dismiss it. The panel uses the dialog motion: 220ms in, 140ms out. Reduced motion skips the slide. Smaller screens give controls more height.

The header breadcrumb links to the library and every collection ancestor. It scrolls horizontally on narrow screens, initially showing the current location; earlier levels remain reachable by scrolling or keyboard. Breadcrumb controls retain visible focus outlines and 44px phone targets.

### Tag directory
Tags has a primary navigation entry. Keep up to 12 most-used tags as quick filters at the bottom of the sidebar, including while browsing the directory. The directory groups names under letter headings in three columns on wide screens, two on medium screens and one on phones. Compact counts sit beside each name. A sticky vertical A–Z rail (plus `#` for other initials) scrolls the unpaginated directory to a letter client-side (the phone letter picker does the same), disables unavailable letters and moves keyboard focus to the selected heading. Search narrows both the index and available letters. One request returns every matching tag and at most 27 group totals.

### Navigation, scope and drafts
Bookmark and bulk tag fields show each selected tag in a compact bordered chip with a labeled remove button. The field wraps and grows to keep every selected tag visible, including long names; it has no internal scrolling or truncation. Frequent existing tags appear on focus and the full directory is searched as the user types. Suggestions show bookmark counts, exclude tags already present, and support arrow keys, Enter and Escape. New tags can be committed with Enter, commas or by leaving the field. Backspace in an empty search focuses the last remove button. Results are bounded and suggestion failures leave manual entry available.

The library URL preserves the destination, search, selected tags, sorting, pagination, page size and tag-directory search. Back/Forward and reload restore that context, including scroll position from browser history. The heading and breadcrumb name the current destination. Selecting a tag narrows its results to bookmarks matching every selected tag. Bookmark tags, frequent tags and directory entries show selected tags with a check and a soft teal background.

Show active filters between library search and the results toolbar, including when the result list is empty. Give each selected tag a teal chip with its full name and a close icon. A neutral chip identifies the active search, and another the selected capture status. Each chip is one removal button. Chips wrap on narrow screens and provide 44px phone targets. Removing a tag focuses the next chip, the previous chip, or the library heading when all filters are gone. Removing the status chip focuses the Filter button.

Selection summaries show the total selected count. Bulk panels initialize a fresh form for the action chosen in the floating bar or phone sheet.

Bookmark, reader-note and annotation drafts stay in the current tab. A bounded sessionStorage cache restores them after reload; denied storage or quota failures fall back to memory without preventing edits. Reopening a form restores drafts, and reader notes carry into the bookmark editor. Notices name the tab lifetime, discard removes unsaved changes, and leaving/reloading warns while drafts remain. Signing out always opens a confirmation alertdialog, with Cancel focused first and an additional warning when this tab has unsaved drafts. Confirming sign-out clears the cache after the request succeeds; request errors remain in the dialog. Drafts are not stored in localStorage, URLs or on the server. Saving notes retains unrelated unfinished editor changes.

In grid view, Favorite sits at the right of the card header; in list view, it remains immediately before the title. The other four actions stay grouped at the right. Borderless action icons are 18px with 32px desktop targets, theme-matched hover/focus backgrounds and native title tooltips. Selected favorites retain a filled star, and Delete uses danger colors on hover/focus. Mobile bookmark actions retain an accessible Favorite control and disclose the other labeled commands under Actions. Quick favorite/read changes confirm with an Undo action; feedback appears inside any active native dialog so its message is visible and announced. Search-only excerpts highlight matches and display decoded tag names. Near-match scope is visible beside its checkbox: titles, URLs, descriptions and tags only. Task-based Help is searchable from the navigation.

Opening a bookmark displays its article in a right-hand reader panel. Lead with the article title, then the source and reading time when available. Align the title, divider and article on the same reading column. Give section headings, quotations, figures and captions distinct spacing. Images can be enlarged. Code has copy and line-wrap actions. Use captured text when a rich copy is unavailable.

Show capture failures in a compact panel beneath the title. Group the status icon, known cause and retry action together. Keep any previously saved article or files accessible. Captures that are waiting or in progress offer a status check. If there is no article or capture in progress, show one empty-state label. The toolbar provides access to the original page for web bookmarks.

### Settings

Settings is directly available in the library navigation. Library tools groups import, export and sign-out. Import first explains JSON/browser HTML metadata files and the 8 MiB limit, then leaves a durable result in the library. Sync provides a copyable WebDAV address and ordered instructions; mobile/browser settings explain installation, extension access and the local single-key shortcut preference.


The Settings overview opens from library navigation. Its searchable index groups Appearance and Backup & restore under Library, Two-factor authentication, Browser sessions and Password under Account & security, and AI tagging, API keys, Browser bookmark sync and Mobile & browser under Connected apps. Appearance shows theme previews and the single-key shortcut switch. The backup card uses a local illustration for each theme and opens the backup panel.

The Backup & restore panel opens on the schedule, destination, retention and recent runs. Show retention as a duration, initially **7 days**. Each history row starts with a keyboard-accessible Backup ID and ends with a right-aligned start timestamp. On phones, keep the ID, result and start time. A failed retention step keeps its failure label and separately shows when the remote copy was verified in run details. Use the same details dialog for queued manual requests and completed runs.

Every destination shares the Pocketmark header, its theme switch and a return to the library. On desktop a flush 280px grouped rail on the `sidebar` token sits below the sticky 64px paper header, which keeps its bottom rule. It scrolls independently on short screens. At 900px and below, the 58px header and Overview breadcrumb give access to the index. The active section has a shareable URL and survives reload and browser history. Returning to the library restores its filters and scroll position.

Every Settings section, guides and features alike, sits on the same `--desk-canvas` ground with the same workspace padding and column. Use a single page title, styled like the library title (34px at weight 700 on desktop, 26px on phones), with compact 13px navigation and metadata labels. Phone controls have 44px targets and fields use 16px text. Scoped settings styles share the library’s palette, type and brand dimensions. Keyboard navigation moves focus to the destination title.

Password and Account security show sign-in details in rows with a related action at the end of each row. Change password opens a dialog with current, new and confirmation fields, individual visibility controls and live feedback. Password composition suggestions are optional. Account security groups password, authenticator and recovery codes. Authenticator replacement and code regeneration each open their own verification flow. Keep newly issued recovery codes accessible until the owner dismisses them. Protect pending changes and clear credentials on departure.

Sessions groups the current browser separately from other browsers. Show the browser, last activity and recorded sign-in IP on each card. Session details disclose sign-in time, expiry and the raw browser description. Confirm sign-out with the selected browser’s name. Keep refresh and the current browser’s inactivity timeout alongside the list.

API keys shows capacity, the next active key to expire, status filters and a search by name or role. The table displays name, role, last activity, status and actions. Phones use labeled stacked rows. A detail panel groups permissions, expiry, rename, rotation and revocation. The status switch controls access. Revocation becomes available after disabling the key and requires confirmation. Create key offers Reader, Editor, Sync and Full Access with a permissions description and expiry choices. Show a newly issued key once in a copyable, initially masked field. API key surfaces use the shared theme tokens; role badges keep one hue per role: Editor uses the success teal, Full Access the `status-pending` amber, and Sync (green) and Reader (blue) use the only local role hues, declared with light and dark values in `keys.css`.

Entering Settings settles the workspace 12px from the right over 220ms with a light fade, paired with a 180ms navigation fade. Initial loads and section changes remain still; leaving cancels the entrance. Focus and controls update immediately. Reduced motion skips both effects.

### Reader and dialogs

<a id="interface-refinement--31-october-2026"></a>

Editorial asides use the secondary reader surface and a single leading border. A note nested inside another aside shares the outer frame.

The reader toolbar keeps three icon buttons for HTML, screenshot and PDF. Available copies use the accent. Unavailable formats stay visible and disabled, with accessible status. Each shortcut opens the latest saved copy of its format. The viewer provides earlier copies. The toolbar also offers Open original, Notes, text size, fit to page and Close.

The **Aa** button opens a compact popover with small and large A markers above a graduated track. A round, teal-outlined thumb marks the selected size, also shown in pixels. The seven stops are 15, 17, 20, 22, 24, 28 and 32 px. The reader starts at 17 px and applies each adjustment immediately to both the saved article and its text view. The slider supports touch, pointer and keyboard input. Escape dismisses the popover and returns focus to **Aa**.

The bookmark editor keeps its heading and save/cancel footer visible around a scrolling form body. URL, title and organization lead; description and notes are disclosed together and open automatically for existing content or drafts. Secondary controls use semantic surface, ink, border and hover tokens in both themes.

The bookmark editor offers an unchecked **Save an HTML copy** option for website bookmarks. Capture starts after metadata is saved, reports partial failure without undoing the bookmark, and offers a capture-only retry. Standalone files hide this option. Saved files in the reader focus on attachments and previews; PDF capture stays in the Chrome extension.

Dialogs use theme-matched panels, a dimmed backdrop, labeled headings and separated footer actions; footer buttons keep the shared 36px button height on desktop and grow to 44px on phones. The reader keeps its toolbar above a scrolling article with a comfortable line length. Fit to page fills the Pocketmark viewport and appends the current bookmark to the library breadcrumb. The return control and Escape restore the side panel at the current reading position. Notes and Highlights share a companion pane on wide screens and a separate view on narrow screens. Highlight excerpts retain their saved colors.

## Do's and Don'ts

### Do:
- Do preserve visible keyboard focus and text labels for capture states.
- Do use authored outline SVG icons with accessible names on icon-only controls.
- Do reflow rows and keep their actions available on phones.
- Do honor reduced motion, keep transitions brief and leave actions immediately available.

### Don't:
- Don’t add team or public-sharing visual concepts to this personal workspace.
- Reuse the existing React/shadcn primitives and authored icons. Keep fonts embedded and local; justify additional fonts and runtime dependencies against the frontend guide.
- Don’t use color alone to communicate capture status.
