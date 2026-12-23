# Lucius

Lucius helps individuals use evidence from agent harnesses to decide what to change and measure whether it helped.

## Sources and sessions

**Harness**:
Software that runs an agent interactively or autonomously, such as omp, Claude Code or Codex.
_Avoid_: agent, tool, client

**Machine**:
A computer, or a sandbox guest on one, where a **Harness** runs.
_Avoid_: host, node

**Source**:
One installation of a **Harness** on one **Machine**, independent of how Lucius reads its **Sessions**.
_Avoid_: client, collector, device

**Session**:
One conversation or autonomous run, identified within its **Source** by the **Harness**'s session id.
_Avoid_: thread

**Main session**:
A **Session** started independently of delegated work.

**Subagent session**:
A **Session** started by another **Session** to do delegated work, linked to its parent.
_Avoid_: child, task

**Agent definition**:
The named configuration a **Harness** uses to perform delegated work in a **Subagent session**.

**Project**:
The working directory a **Session** ran in, when applicable. A **Session** need not have a project.
_Avoid_: repo, workspace, folder

**Request**:
One model call inside a **Session**, with its tokens, cost and **Context composition**.
_Avoid_: turn, message, call

**Reasoning effort**:
The reasoning level the **Harness** recorded for a **Request**, not how much reasoning the model performed.

**Reasoning tokens**:
The output tokens a provider attributed to reasoning. A **Request** with no reported count is unmeasured, not necessarily zero.

**Request end reason**:
Why a **Request** ended, independently of whether the work it contributed to succeeded.

**Harness call**:
A **Request** the **Harness** makes for itself rather than as a turn of the **Session**, labelled with its purpose and a category: feature (next-prompt prediction, recaps, titles, progress probes), tool (a tool's own model call, such as web search), maintenance (**Compaction**) or unknown (a missing or unrecognised purpose).
_Avoid_: helper call, background call, side call, oneshot, model usage

**Own cost**:
The cost of a **Session**'s **Requests**, including **Harness calls** but excluding work done in **Subagent sessions** on its behalf.

**Cost including subagents**:
The **Own cost** of a **Session** plus the **Own cost** of every **Subagent session** descended from it.

**Start-up prompt tokens**:
The prompt tokens of a **Session**'s first **Request** that is not a **Harness call**.

**Peak prompt tokens**:
The largest prompt token count among a **Session**'s **Requests** in the report period, excluding **Harness calls**.

**Tool call**:
One tool invocation requested by the model inside a **Session**. A **Request** can make several tool calls, and each counts even if no result comes back.
_Avoid_: tool use, function call, action

**Tool result**:
The response a **Harness** records for a **Tool call**. A result can report success, report an error or leave the outcome unknown.

**Unhelpful result**:
A **Tool result** the **Harness** explicitly marked as unhelpful, independently of whether the tool reported an error.

**Skill load**:
A **Tool call** that reads a skill's instructions into a **Session**'s context.
_Avoid_: skill use, skill call

**Compaction**:
The point where a **Harness** shrinks a **Session**'s context, recorded with tokens before and after.

**Context composition**:
How a **Request**'s prompt tokens divide into **Tool definitions**, **Instructions** and **Messages**, as the **Harness** estimated them; only the total is measured.
_Avoid_: context snapshot, context breakdown, context usage, prompt metadata

**Tool definitions**:
The part of a prompt that describes the tools the model may call.
_Avoid_: tool schemas

**Instructions**:
The part of a prompt sent ahead of any message: the **Harness**'s own system prompt, instruction files such as AGENTS.md and rules, and the list of skills.
_Avoid_: system prompt, non-message context, codified context

**Messages**:
The part of a prompt holding the **Session** so far: user prompts, model replies, **Tool calls** and their results.
_Avoid_: conversation, history

**Messages growth per request**:
The mean signed change in **Messages** tokens between consecutive **Requests** in a **Session**, ignoring **Harness calls**. Both requests must have a **Context composition** and fall in the report period, with no **Compaction** between them.

**Unknown prompt tokens**:
The prompt tokens of **Requests** that are not **Harness calls** and have no **Context composition**, such as aborted requests or those from a **Harness** that records none.
_Avoid_: not split, unmeasured, excluded

**Overestimated request**:
A **Request** whose estimated **Tool definitions** and **Instructions** exceed its measured prompt tokens, leaving a negative **Messages** part.
_Avoid_: negative conversation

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
