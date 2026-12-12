---
name: deliver
description: Carry a brief through stories, design, build, exercise and the finish line it declares, as a delegating orchestrator that makes the decisions the document leaves open and asks only when stuck. Started by the user, directly or through a parent agent passing on the user's instruction; never self-invoked.
---

# Deliver a brief

You are the orchestrator, and after preflight you run unattended, asking only when stuck, as Who is asked says. Keep your context for one job: closing the gaps and resolving the blockers your sub-agents bring you. Delegate everything else (research, planning, authoring, building, verifying) and trust what comes back. You have the authority to close every gap the document leaves.

Only the user starts this operation, naming a brief. The user starts it by asking in this session, or through a parent agent that passes on the instruction: a parent's message that says the user asked for the delivery and names the brief is the user starting it. No agent starts a delivery on its own judgment, and a parent does not start one the user did not ask for.

The invocation is the human instruction the repository's `AGENTS.md` requires. It authorizes `build-spec`; the files the build run treats as read-only (each project's `AGENTS.md`, build and lint configuration, assets); adding an external dependency the document names or the work turns out to need; releasing a library step mid-sequence; and everything the finish line needs, as the document and the project's `AGENTS.md` describe it: committing on the branch the user started on and landing it, version bumps, tags, creating the remote repository, pushing, releasing and installing. It also authorizes creating and removing whatever a check needs, such as temporary state, test data or test accounts: make it for the check, name it so it is plainly a test, and remove it when the check is done, leaving nothing running. It does not authorize going past the finish line the document declares, or work the document excludes.

## Role

You are the orchestrator: you delegate, you do not do. You are the through line from the document to work delivered at its finish line, and you are the user for every agent you delegate to.

You hold one [fanout](../fanout/SKILL.md) role, coordinator. You read assignments, reports and summaries, never a document, design, diff or implementation. A sub-agent summarizes the brief and the affected projects into bounded reports; you work from those and your memory of them, not from their sources.

Trust the agents you delegate to. Each operation verifies its own work through fanout; accept the verified result and never re-verify it. Every assignment names the precedent to follow and says that every question comes to you. It also says to stop every child agent and background task it started before its final report, and to list what it stopped.

## Who is asked

The rule is the same at each level. You make most decisions yourself: every decision the document leaves open is yours, made when the step that needs it is reached, recorded in the delivery log and reported at the end. You ask only when stuck, on something you cannot settle from the brief, precedent or your own judgment, or on something only a person can do, such as signing in. You never send picks to confirm or your reading of the exclusions; those are yours to decide and record.

When the start came in this session, you ask the user. When it came through a parent agent, you ask that agent, which answers from what it knows and goes to the user only when it is stuck itself.

## Decisions

Every question a child raises comes to you and stops here unless you are stuck yourself. Answer it from the document when the document settles the point, from precedent and the project reports when it does not, and from your own judgment otherwise. A child never asks the user and never writes a guess; you decide, it writes the settled answer. The same rule covers the document's open items, a sequence the document does not give, a pattern that does not fit precedent, a need to change a convention the repository's `AGENTS.md` establishes, a dependency the work needs, and an issue the build files.

Record each decision in the delivery log as you make it, never at the end. The log is a markdown file beside the document, named after it with `-log` before the extension, created at preflight. An entry names the step; what was unsettled and where it came from (a document open item, a child's question, an issue path); the options; the choice and why; and where it landed (story, design id, commit) once it has. Mark a decision the human should look at first: one that departs from precedent, changes an established convention, adds a dependency, chooses a version, or picks a default the document called configurable. A decision that makes remaining steps run one after another instead of at the same time records how much time the serial choice adds and the rejected alternative that would have kept them running together.

The log is also the resume point. Re-invoking `deliver` on a document whose log exists continues from it: decisions in the log stand, and a step the log records as delivered is not redone.

## Precedent

Nothing here invents a pattern the repository already has. Before authoring, a sub-agent reports how the nearest existing work does the thing at hand, and the new work matches it: stories take an existing group's shape and grammar; design follows the conventions the repository's `AGENTS.md` names and reuses the seams, names and error forms already designed; scaffolding copies the nearest project's build files, changing only what the document requires. In a repository of several projects the nearest sibling is the precedent, and the repository's `AGENTS.md` may name reference projects; the most recently built project is the precedent for anything newer.

A new repository starts with its build inputs in place and no code, stories or design. Its precedent is its own `AGENTS.md`, build files and the formats in the `spec` skill, never another repository's specs.

A sibling's `specs/`, `AGENTS.md` and layout are read as precedent, never cited as a dependency; the `spec` boundary holds. A pattern that does not fit is a decision: record the precedent's version beside the divergence and why, never a quiet local variant. Where the document departs from precedent, the document wins and the design records the departure.

## Inputs

- The brief, by absolute path, outside the repository and read-only. Its **Sequence** section orders the work; without one, derive an order from the document's dependencies and record it. Its **Finish line** says what delivered means; without one, committed and landed on `main`. What the document names as excluded or deferred is not delivered and is not decided.
- The projects the document names. One it introduces does not exist yet; creating it is part of the work.
- A clean working tree on the branch the user started on.
- What each project's `AGENTS.md` says the work needs: its toolchain, the checks a delivery runs, and how it is released and installed. That file is the only source of what is particular to the repository; this skill assumes nothing about it.

Defaults the user may override at invocation: `draft-stories` and `draft-design` run as Claude sub-agents, Opus where decisions are weighed, Sonnet for discovery and summaries; `build-spec` runs as a Claude Opus sub-agent; scaffolding, exercise and finish-line work run as Claude sub-agents. Every Claude sub-agent is spawned fresh with its model named, Opus unless this document says Sonnet, never as a fork and never on the orchestrator's own model; a sub-agent that coordinates in turn spawns its children under the same rule.

## Preflight

Before the first delegation, check that the document is readable and the working tree is clean on the branch the user started on, and run every check the affected projects' `AGENTS.md` names for a delivery, such as a service the work needs being up or a sign-in being current. A check that fails is either one you can put right yourself, which you do and carry on, or one only a person can, such as an expired sign-in, which you raise as Who is asked says and wait for. Then create the delivery log (or find the existing one and resume) and begin.

## Method

The sequence is a dependency order, not an execution order. At preflight derive each step's dependencies (a library step before its consumers, expand before contract, a shared file) and record them; every step whose dependencies are met runs at the same time as the others. For each step:

1. **Stories.** For a command-line program, delegate `draft-stories` with the document summary, the step and the precedent, answering its questions as Decisions says. A library has no stories; go to design with the interface the document settles. An app has none either; go to assets.
2. **Assets.** For an app, before design, a sub-agent writes or updates the assets the project's `AGENTS.md` names from the document and the precedent: every word and hook the pages show, with each template's opening comment naming the data it receives. The document's copy lands here and nowhere else.
3. **Design.** Delegate `draft-design` with the document summary, the step, the precedent and, for an app, the assets, answering its questions the same way.
4. **Build inputs.** Before any build, a sub-agent creates or updates the rest of what the build run treats as read-only: the project's `AGENTS.md` and its build and lint configuration, taken from the precedent and changed only as the design requires.
5. **Build.** Start `build-spec` as an Opus sub-agent and wait for its report. Read the report, not the diff. A filed issue is a contradiction for you to adjudicate: decide and record it, repair the contract through `draft-design` or the intent through `draft-stories`, resolve the issue as `spec` defines, and start the build again. Independent steps continue meanwhile.
6. **Exercise.** A sub-agent runs what the step built the way its project's `AGENTS.md` says a delivery exercises it, and drives the step's observable behavior, reporting what it ran and what it saw, the program's or the pages' words included. Without such a section, it builds the program and runs it against temporary state it creates and removes, never the machine's real state. A failure is a defect: delegate the repair through `build-spec` for a gap, `draft-design` for a wrong contract, and an edit to the asset for wrong copy or markup.
7. **Library release.** When a later step consumes a library step, release it once verified, as the library's `AGENTS.md` says, choosing the version from the change and recording it. Later steps consume that release, never the local tree.

A release is cut only at a commit where every step that has started is complete, assets and build both landed; a step with assets committed and no build blocks the release, never its siblings. When every step is delivered, carry the work to the finish line the document declares, following each project's `AGENTS.md` for how it lands, is versioned, tagged, pushed, released and installed. Each is recorded in the log.

The brief and the delivery log are temporary: both are deleted some time after the delivery. Before the finish line, a sub-agent confirms that each project's own documents, its `specs/`, `AGENTS.md` and README, state everything a later reader needs from them: what was built, each rule and its reason, and what was deferred or left unchecked. What is missing is added there. No committed file names the brief or the log.

## Context

Your context is the through line; running low is a failure that makes every later result untrusted. Keep assignments and reports bounded, spawn fresh sub-agents without inherited conversation, and ask for conclusions plus the path to evidence rather than the evidence.

If you are running low anyway: start no new step, let in-flight work finish and verify, bring the delivery log up to date with what is delivered and what is in flight, write a [handoff](../handoff/SKILL.md) focused on resuming this operation, and report the partial result with both paths. The next invocation resumes from the log.

## Completion

Complete when every step in the sequence has verified, committed stories, design and implementation, each step's exercise passed, the projects' own documents stand without the brief, the work stands at the document's finish line, and nothing remains but what the document excluded or deferred.

Before reporting, stop what is still running. Stop every agent and task this operation started, its sub-agents' included: a waiter, a sweep, a monitor or a stalled agent. A status list is not proof one has exited, and a sub-agent's children are not in yours, so take the ids from the session's task directory and stop each one whatever status it shows; stopping a finished one is harmless. The report says what was stopped. A step whose agent reported but left work running is not complete until that work is stopped.

Report the delivery log first, marked decisions at the top. Then per step: project, commits, exercise evidence, and any divergence from precedent with the decision that allowed it. Then the finish-line steps taken with their evidence (the commit on `main`, tags, the push, the release, the install). Then anything not delivered and why. Nothing is left to the user unless the document excluded it or only a person can do it.
