# Lucius

Lucius collects coding-agent sessions from several machines and turns them into evidence-backed configuration advice that is applied and then measured.

## Sources and sessions

**Harness**:
A coding-agent program that produces sessions, such as omp, Claude Code or Codex.
_Avoid_: agent, tool, client

**Machine**:
A computer, or a sandbox guest on one, where a **Harness** runs.
_Avoid_: host, node

**Source**:
One **Harness** on one **Machine**, registered with its own token; every **Raw batch** belongs to exactly one.
_Avoid_: client, collector, device

**Session**:
One conversation in a **Harness**, from start to exit, identified by the harness's own session id.
_Avoid_: run, conversation, thread

**Subagent session**:
A **Session** started by another **Session** to do delegated work, linked to its parent.
_Avoid_: child, task

**Project**:
The working directory a **Session** ran in.
_Avoid_: repo, workspace, folder

**Request**:
One model call inside a **Session**, with its tokens, cost and **Context snapshot**.
_Avoid_: turn, message, call

**Helper call**:
A **Request** the **Harness** makes for itself rather than for the conversation (titles, recaps, compaction, completion probes), labelled with its purpose.
_Avoid_: side call, oneshot, model usage

**Tool call**:
One use of a tool by the model inside a **Session**, with whether it failed and how much output it returned.
_Avoid_: tool use, function call, action

**Skill load**:
A **Tool call** that reads a skill's instructions into a **Session**'s context.
_Avoid_: skill use, skill call

**Compaction**:
The point where a **Harness** shrinks a **Session**'s context, recorded with tokens before and after.

**Context snapshot**:
How a **Request**'s prompt tokens divide into tool schemas, other non-message context and conversation.
_Avoid_: context breakdown, context usage

## Delivery

**Raw batch**:
A group of entries exactly as one **Source** sent them, kept so everything downstream can be rebuilt from it.
_Avoid_: payload, upload, message

**Work item**:
The pending job of turning one **Raw batch** into **Events**; claimed, completed, retried or dead-lettered.
_Avoid_: job, task, message

**Event**:
One immutable fact derived from a **Raw batch**, such as a **Request**, tool call or **Compaction**, with a stable id.
_Avoid_: row, record, span

## Advice

**Finding**:
A claim about the owner's sessions, with its evidence, confidence and the question it answers.
_Avoid_: insight, observation

**Recommendation**:
A proposed configuration change that follows from a **Finding**, with its expected effect.
_Avoid_: suggestion, tip

**Experiment**:
An applied **Recommendation**, dated so **Sessions** before and after it can be compared.
_Avoid_: trial, change log

**Config snapshot**:
The harness configuration a **Session** ran with (model roles, effort, skills, compaction settings).
_Avoid_: settings dump
