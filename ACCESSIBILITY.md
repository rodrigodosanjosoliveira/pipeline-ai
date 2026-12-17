# Accessibility Statement

The **pipeline-ai** project is committed to keeping its interfaces—including the CLI, the HTML Dashboard (`pipeline-ai dashboard`), and the [Step-by-Step Interactive Guide](https://rodrigodosanjosoliveira.github.io/pipeline-ai/)—accessible and usable by as many people as possible.

## Supported Accessibility Features

- **Full keyboard navigation in the Interactive Guide:**
  - `←` / `→`: navigate between steps;
  - `Space`: pause/resume SVG diagram animations;
  - `R`: restart the current step's animation;
  - `⌘K` / `Ctrl+K`: global search across lessons and concepts;
  - `Esc`: close modals and menus.
- **High-contrast Light and Dark themes:** native theme toggling in both the Interactive Guide and the HTML Dashboard.
- **Clean, structured CLI output:** support for `-json`, `-agent`, `TTY` detection, and clear error messages with `cause`, `hint`, and `fix_command`.
- **Semantic markup:** use of `role="img"`, `aria-label`, and semantic HTML5 landmarks (`<main>`, `<aside>`, `<header>`).

## Known Limitations

- The animated SVG diagrams in the Interactive Guide do not yet automatically respect the system `prefers-reduced-motion` preference (however, animations can be paused immediately with the `Space` key or the **Pause** button).

## Reporting Accessibility Barriers

If you encounter any accessibility barrier in the CLI, the Dashboard, or the Interactive Guide, please open an issue at:
`https://github.com/rodrigodosanjosoliveira/pipeline-ai/issues/new`

Please describe the affected screen or command, the assistive technology or browser used, and the expected behavior.
