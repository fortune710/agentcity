# AgentCity landing page handoff

For Mark. This is the landing page for AgentCity, the open-source Go CLI in `fortune710/agentcity`, under Fortune's Claudebender brand.

## Contents

- `landing/`: copy this folder to `landing/` in the root of the agentcity repo. It contains only `index.html`, `styles.css`, `main.js` and `assets/`.
- `vercel.json`: copy this file to the root of the agentcity repo.
- `SPEC.md`: this document. It does not need to be deployed.

The page is plain HTML, CSS and JavaScript with no build step and no external runtime dependencies. All asset paths are relative (`styles.css`, `main.js`, `assets/...`), so the page works at the root of a domain or under a subfolder. CSS font paths are relative to `styles.css`. The images are compressed WebP copies of the Miniature Metropolis renders, and the fonts are subset Nunito and Geist Mono files.

## Design spec

### Overall style

- Follow the minimal, monochrome layout of ollama.com: white background, near-black text, generous whitespace, centered sections, pill-shaped buttons and soft gray code blocks.
- Use original AgentCity branding and copy. Do not use Ollama's logo, mascot or text. The AgentCity mark is an original three-building SVG.
- Typography: Nunito for headings and body, with bold, tightly spaced headings. Geist Mono for commands.
- Content width is at most 1180px. Light is the default unless the system prefers dark.

### Navigation

Sticky header with the AgentCity logo and wordmark, links to What it does, Snapshots, Get started and GitHub, a light/dark theme toggle, and an Install button that jumps to the hero install block. On narrow screens the section links are hidden.

### Hero

- Vertical and centered on every screen size, never side by side. Fortune prefers vertical layouts.
- Order: the Miniature Metropolis concept render, the heading "Your repo, as a city.", a one-paragraph description, then the install block.

### Install block

- Inspired by Ollama's download page, and replaces the hero call-to-action buttons.
- A rounded gray code block contains the install command and a copy-to-clipboard icon.
- A dropdown button above the code block selects macOS, Linux or Windows. macOS is the default, and the visitor's choice is remembered in local storage.
- Each choice swaps the command in both the hero and the Get started section.
- Copying changes the icon to a check mark and shows "Copied" for a short time. Screen readers get a polite announcement.
- Keyboard support: arrow keys, Home, End, Enter and Space operate the dropdown; Escape closes it. Clicking outside also closes it.
- A note under the command marks placeholder commands and explains their status. Below that, the page shows the Go install command, which works on every OS today.

### Sections

1. **What it does** ("Watch your codebase being built."): five cards.
   - Folders are districts, files are buildings. Height comes from real lines of code.
   - Agents show up as construction crews and work trucks, with different crews for low-rise, mid-rise and tower buildings.
   - Tests as fire and flags: failing tests set buildings on fire; passing tests raise a crane flag.
   - Live diffs: illustrated with a sample diff.
   - Teammates in the same city: marked "Planned".
2. **Snapshots** ("Miniature Metropolis"): seven renders covering the whole city, fire, the three construction crew tiers, and traffic in small and large repos. Every render on the page is labeled as a concept render.
3. **Get started** ("Set it up on your PC."): macOS, Linux and Windows tabs, synchronized with the hero dropdown, followed by three numbered steps: install, initialize a city, and start the city. Each step has a copy button.

### Footer

"© 2026 AgentCity · A Claudebender project · Open source", followed by:

| Link | Target |
| --- | --- |
| Privacy Policy | Placeholder `#privacy`. Replace when the page exists. |
| Terms | Placeholder `#terms`. Replace when the page exists. |
| GitHub | https://github.com/fortune710/agentcity |
| X | https://x.com/alebiosuthedev |
| Docs | https://github.com/fortune710/agentcity#readme |

### Responsive layout, themes and motion

- At 860px and below, feature cards become one column and the gallery becomes two columns. At 640px and below, the gallery becomes one column and long commands wrap.
- Light and dark themes are defined as CSS custom properties. The page follows the system preference until the visitor uses the toggle, which saves the choice.
- Scroll reveals, hover zoom and small transitions are disabled or reduced under `prefers-reduced-motion: reduce`. Smooth scrolling is also disabled in that mode.

## Commands

| Purpose | Command | Status |
| --- | --- | --- |
| macOS install | `curl -fsSL https://agentcity.dev/install.sh \| sh` | **Placeholder, confirm before launch.** Fortune wants macOS to use the same curl installer as Linux. |
| Linux install | `curl -fsSL https://agentcity.dev/install.sh \| sh` | **Placeholder, confirm before launch.** |
| Windows install, and alternative for every OS | `go install github.com/fortune710/agentcity/cmd/agentcity@latest` | **Real.** Matches the README and the module path in `go.mod`. There is no Windows installer script. |
| Step 2 | `cd your-project` then `agentcity init` | **Real.** `agentcity init` exists and creates `.agentcity/city.json`. |
| Optional agent setup | `agentcity init --hooks` | **Planned.** Mentioned as planned on the page. Current `init` supports only `--name` and `--force`. |
| Step 3 | `agentcity up` | **Real.** Serves `http://127.0.0.1:4747`, falling back to the next free port if 4747 is busy. |

`agentcity.dev` belongs to an unrelated site ("AgentCity — Constitutional Governance for Autonomous Agent Economies"). It returned 404 for `/install.sh` when checked. Fortune needs to confirm the domain before launch.

The repo contains `scripts/install.sh` for macOS and Linux, available at `https://raw.githubusercontent.com/fortune710/agentcity/main/scripts/install.sh`. It downloads release binaries from GitHub. There were no published releases when the repo was checked.

Homebrew is not used anywhere on the page, because the Claudebender tap isn't set up.

To change an install command, edit the `OS` object at the top of `landing/main.js`, and also update the default `data-os-cmd` text in `landing/index.html`.

## Serving from the agentcity repo

Copy `landing/` and `vercel.json` into the repo root and use a Vercel project whose Root Directory is the repository root. `vercel.json` is:

```json
{
  "$schema": "https://openapi.vercel.sh/vercel.json",
  "framework": null,
  "buildCommand": "",
  "outputDirectory": "landing",
  "cleanUrls": true
}
```

- `framework: null` selects the "Other" preset.
- An empty `buildCommand` skips the build, which Vercel documents for plain HTML, CSS and JS sites. In the Vercel schema, `null` means auto-detect, so the empty string is used here.
- `outputDirectory: "landing"` publishes only the landing folder.
- `cleanUrls` serves HTML pages without the `.html` extension.

Use a dedicated Vercel project for this landing page, because a root config applies to every project connected to the repo that uses the repository root.

No existing root `vercel.json` was found, either in the local read-only clone or in the current root listing of `fortune710/agentcity`. The repo also has no `landing/` folder, so there is no conflict. Recheck before merging.

**Alternative:** don't add the root `vercel.json`. In Vercel, open the project's Settings, go to Build and Deployment, and set **Root Directory** to `landing`. Set Framework Preset to **Other** and leave the build command empty. The contents of `landing/` are then served directly. If you want clean URLs with this option, add `landing/vercel.json` containing `{"framework": null, "buildCommand": "", "cleanUrls": true}`; Vercel reads `vercel.json` from the project's Root Directory, and the root-level `outputDirectory: "landing"` would be wrong inside `landing/`.

Docs: https://vercel.com/docs/project-configuration/vercel-json and https://vercel.com/docs/builds/configure-a-build

## How the original preview was deployed

The original mockup was deployed through the **Vercel MCP connector** (`user-vercel`), not the Vercel CLI, because the CLI was logged out. It created a new project named `agentcity-landing-mockup` in the team `fortune710s-projects` (team ID `team_fi6E3gbqYEu186sUJhSsFr3z`). The public URL was https://agentcity-landing-mockup.vercel.app/. The team-specific deployment URLs redirected to Vercel login.

1. **Prepare assets.** Converted the PNG renders to WebP with Python Pillow (quality 82, hero resized to 1800px wide). Copied Nunito and Geist Mono and subset them with `pyftsubset` to basic Latin and common punctuation.
2. **Check the project name.** Called `list_projects` and confirmed no project named `agentcity-landing-mockup` existed.
3. **Upload binary assets.** For the favicon, both fonts and all eight WebP renders, called the connector's `upload_file` (`uploadFile`) with:
   - `requestBody`: the file encoded as base64.
   - `xVercelDigest`: the file's SHA-1, from `sha1sum`.
   - `contentLength`: the file size in bytes.
4. **Create the deployment.** Called the connector's `create_deployment` (`createDeployment`) with:
   - `teamId`: `team_fi6E3gbqYEu186sUJhSsFr3z`
   - `skipAutoDetectionConfirmation`: `"1"`
   - `requestBody.name`: `agentcity-landing-mockup`
   - `requestBody.target`: `"production"`
   - `requestBody.files`: `index.html`, `styles.css` and `main.js` inlined as `{file, data, encoding: "utf-8"}`, plus each binary asset as `{file, sha, size}` from step 3.
   - `requestBody.projectSettings`: `{framework: null, buildCommand: null, outputDirectory: null, installCommand: null}`
   - Only these 14 site files were sent. The deployment paths were relative to the site itself, without a `landing/` prefix. No `vercel.json` was needed because the deployment root was the site.
5. **Verify.** Curled the public page and its assets for HTTP 200, confirmed excluded files returned 404, and ran Playwright at desktop and mobile widths. No domain or other project was changed.

That original deployment happened before the macOS install command changed to curl. This handoff contains the updated macOS command. The updated version was checked locally but was not redeployed to the mockup.

### Repeating the deployment

From the repo, import `fortune710/agentcity` into a new Vercel project and leave Root Directory at the repository root; the root `vercel.json` does the rest.

With a logged-in Vercel CLI, upload only `landing/` to recreate a standalone preview:

```bash
cd landing
vercel
```

Use the prompts to create or link a standalone project and deploy a preview, then run `vercel --prod` to publish it to production. To repeat the connector method exactly, follow steps 3 to 5 with the files under `landing/` and the same deployment paths.

## QA checklist

Run locally:

```bash
python3 -m http.server 8000
```

Run it from the repo root to open `http://localhost:8000/landing/`, or from `landing/` to open `http://localhost:8000/`.

- [ ] Desktop (1440px) and mobile (390px): the hero is vertical and centered, and there is no horizontal overflow.
- [ ] Every image and font loads, and there are no console errors or failed requests.
- [ ] Every render is labeled as a concept render.
- [ ] Hero dropdown: macOS and Linux show `curl -fsSL https://agentcity.dev/install.sh | sh`; Windows shows `go install github.com/fortune710/agentcity/cmd/agentcity@latest`.
- [ ] The dropdown works with keyboard and closes with Escape or an outside click.
- [ ] Get started tabs stay synchronized with the hero dropdown.
- [ ] Every copy button puts the exact command on the clipboard, without the `$ ` prompts, and shows "Copied".
- [ ] No Homebrew mention remains anywhere on the page.
- [ ] Placeholder warnings remain visible until the domain and commands are confirmed.
- [ ] Navigation links scroll to the right sections. Footer GitHub, X and Docs links open the correct pages. Replace Privacy Policy and Terms placeholders before launch.
- [ ] Theme toggle switches between light and dark, and the choice persists after reload.
- [ ] With reduced motion enabled, all content is visible and animations are off.
- [ ] After deploying, the public URL serves the page and assets, and files outside `landing/`, such as `/README.md`, return 404.

The handoff folder was served locally from a `/landing/` subfolder and checked with Playwright at desktop and mobile widths: dropdowns, tabs and copy for all three operating systems worked, all images loaded, and there were no errors or horizontal overflow.
