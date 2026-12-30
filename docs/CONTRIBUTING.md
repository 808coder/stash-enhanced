# Contributing to Stash Enhanced

Stash Enhanced is a personal fork of [Stash](https://github.com/stashapp/stash). Issues and pull requests are welcome, but there is no guarantee that they will be addressed or merged.

## Where to report

Only report bugs and request features in [this repository](https://github.com/808coder/stash-enhanced/issues) if they relate to the [enhancements of this fork](/README.md#enhancements). Everything else belongs to [upstream Stash](https://github.com/stashapp/stash/issues) and follows its contribution guidelines.

If you are unsure, check whether the problem also occurs with upstream Stash.

## Issues

Bug reports and feature requests must follow the provided templates. Please use the search function to make sure that you are not submitting duplicates, and that a similar report or request has not already been resolved or rejected.

Issue titles follow [Conventional Commits](/docs/agents/git-conventions.md), for example `fix(ui): keep the selected captions tab`.

Issues labeled `backlog` are postponed. Please don't work on them without asking first.

## Pull Requests

See [DEVELOPMENT.md](/docs/DEVELOPMENT.md) for setting up a development environment, and [ARCHITECTURE.md](/docs/ARCHITECTURE.md) for how the code is structured.

All pull requests must follow the provided template and the [git conventions](/docs/agents/git-conventions.md):

- Target the `develop` branch.
- Name the branch `{type}/{issue-id}_{name}`, for example `feat/26_file-info-filename`.
- Use a Conventional Commits header as the title. It is checked automatically.

In addition:

- You must link to an open issue in this repository that the pull request addresses, using `Closes #N`.
- Pull requests must be focused on a single issue or feature. Large, multi-purpose pull requests will be rejected.
- Large features must be discussed in an issue before submitting a pull request, to ensure they fit with the design vision of the project.
- Pull requests must include code tests that sufficiently cover the changes made.
- You must detail the manual testing done and describe the steps taken to sufficiently verify the changes.
- You must be able to explain any line of code and design decision during the review process.

By submitting a pull request, you agree that you have read and understood and that you are in compliance with the guidelines outlined here.

You also agree to license your contribution under the [AGPL](/LICENSE) license, and that all of your previous contributions to the project are also licensed under the AGPL.

## Goals and Design Vision

Stash Enhanced follows the [goals and design vision of Stash](https://github.com/stashapp/stash/blob/develop/docs/CONTRIBUTING.md#goals-and-design-vision). It adds features for maintaining a library that are not available upstream.

For changes in this fork:

- **Stay mergeable.** Upstream releases are merged regularly. Keep changes to upstream code small and local, and put new logic in separate files where possible.
- **Keep the database compatible.** Don't add migrations to upstream's migration chain. Fork-owned tables follow [ADR 0002](/docs/adr/0002-fork-schema-outside-upstream-migrations.md).
- **Make external services optional.** Features that depend on one, such as machine translation, must not be required to use the rest of the application.
- **Use the project's terms.** Follow the [glossary](/GLOSSARY.md) in code, UI texts and issues.
