<div align="center">
  <img src="frontend/src/assets/logo.svg" alt="" width="104" height="104" />
  <h1>ADHdo</h1>
  <p><strong>Keep track of everything. See what you can do next.</strong></p>
  <p>An open-source, self-hosted task manager for ADHD brains, built on Vikunja.</p>
  <p>
    <a href="#project-status">Project status</a> ·
    <a href="#what-were-building">Roadmap</a> ·
    <a href="#development">Development</a> ·
    <a href="#credits-and-license">Credits</a>
  </p>
</div>

## Project status

ADHdo is in early development. This baseline keeps Vikunja's projects, tasks, recurring tasks, sharing, API, and OpenID Connect support. The ADHdo scheduling and task-breakdown features below are planned; they are not part of this baseline yet.

For local development, see the [repository's contribution guide](CONTRIBUTING.md). The [Vikunja documentation](https://vikunja.io/docs/) covers the inherited setup and configuration. There is no ADHdo release yet. To run the current build on a server, see [Install ADHdo in a Debian container on Proxmox](docs/install-debian-lxc.md).

## What we're building

| Area | Direction |
| --- | --- |
| Household chores | Track when things were last done, when they need attention, and how much effort they take. Suggest chores that fit the energy you have. |
| Self-care | Surface recurring tasks in useful time windows without stacking up every missed occurrence. |
| Task breakdown | A **Too big** action that turns an overwhelming task into editable steps, each with its own effort estimate, and surfaces the next step. |
| Functional areas | Organize tasks by household, work, homelab, or other areas independently of task type. Share responsibility where it makes sense while keeping private tasks private. |
| Integrations | Give the UI and integrations the same API capabilities. Let integrations update or resolve their existing items without flooding Today. |

## Development

**ADHdo itself is developed with substantial LLM assistance.** That includes the fork's own changes, not just the code inherited from Vikunja. LLM-assisted development does not mean an LLM is required to run the task manager.

**Upgrades should preserve your data.** Starting with ADHdo's first baseline, schema changes should ship with migrations and upgrade tests. Updating should not require resetting your database or exporting and re-importing your tasks.

## Credits and license

ADHdo is a fork of [Vikunja](https://github.com/go-vikunja/vikunja). Most of the code is Vikunja, and the original work belongs to its [contributors and maintainers](https://github.com/go-vikunja/vikunja/graphs/contributors). Vikunja also documents its own LLM-assisted development, including contributions from [@tink-bot](https://github.com/tink-bot).

To support the **original Vikunja project and developers**, see [Vikunja project support](https://vikunja.io/support/), [Buy Me a Coffee](https://www.buymeacoffee.com/kolaente), [GitHub Sponsors](https://github.com/sponsors/kolaente), or [Vikunja stickers](https://vikunja.io/stickers).

Most of the repository is licensed under [AGPL-3.0-or-later](LICENSE); the desktop app is licensed under [GPL-3.0-or-later](desktop/LICENSE). Upstream background images are covered by the [Unsplash License](https://unsplash.com/license) and [Unsplash terms](https://unsplash.com/terms). For vulnerabilities in upstream Vikunja, see [Vikunja's security contact](https://vikunja.io/contact/#security).
