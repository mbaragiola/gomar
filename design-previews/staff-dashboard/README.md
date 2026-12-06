# Staff dashboard design preview

This is a stand-alone Spanish (Argentina) prototype, not an app screen. Open
`index.html` and `taste.html` directly in Chrome. Both load no outside assets,
make no API calls, and are outside the Vue and Go embed builds.

For HTTP preview, run this from the **worktree root** (not this folder) to
make the relative canvas script available, and bind to loopback only:

```sh
python3 -m http.server --bind 127.0.0.1 8095
```

- Dashboard: `http://127.0.0.1:8095/design-previews/staff-dashboard/index.html`
- Editable canvas: `http://127.0.0.1:8095/design-previews/staff-dashboard/taste.html`

- **Hierarchy:** Go-inspired system typography, 34–61 px lead and 16 px module
  names; one sentence and one local selector.
- **Restraint:** Dropbox-inspired whitespace and plain surfaces, without
  adopting their branding, typefaces or layout. Use one evergreen accent,
  1 px borders and no shadows, and keep the module cards subordinate to the
  local context.
- **Scope:** all branches and data are invented. The available grid follows a
  fixed demonstration list per branch. “Centro” shows six existing types of
  Gomar module, “Barrio Norte” shows three, and “Local sin módulos” shows none.
  This is not authorization logic. Clicking a card only shows a local note.
- **Review:** test system, light and dark themes; keyboard focus; 320 px,
  390 px and desktop widths; and all three branch fixtures.

## Agent skill

`extract-taste` is a project-local copy of [ibelick/skills at aa3806d](https://github.com/ibelick/skills/tree/aa3806d9817883d1c9d7a0a31d14d22d2da06571/skills/extract-taste).
The upstream MIT license lives with the skill. Codex finds it in
`.agents/skills`; the Claude Code project path points to that same copy.

Use a local screenshot or fixture as input. The upstream URL helper may
dismiss a site's consent banner; do not run it on third-party or signed-in
pages. Keep references and generated captures uncommitted and use the tool
only for design analysis, never for live or customer data.

Open `taste.html` from the worktree to inspect the editable design canvas.
The canvas uses the original skill renderer and rebuilds six visual specimens
from the local prototype without third-party images, fonts or credentials.

To verify the canvas in an isolated Chrome profile, run from the repo root:

```sh
node .agents/skills/extract-taste/measure.mjs check design-previews/staff-dashboard/taste.html /tmp/gomar-taste-check
```

For the prototype’s responsive and accessibility smoke check, point
`GOMAR_DASHBOARD_PLAYWRIGHT` to your existing Playwright package and run:

```sh
node design-previews/staff-dashboard/preview.qa.cjs /tmp/gomar-dashboard-preview
```

The test runs real Chrome against local fixtures, checks no network requests,
and saves screenshots for desktop and mobile light/dark. It does not validate
the production dashboard authorization, which is outside this preview.
