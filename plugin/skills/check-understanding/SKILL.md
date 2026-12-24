---
name: check-understanding
description: The user quizzes the agent on how part of their system works, to find what the agent knows, what it doesn't, and what it believes wrongly, then gets every correction written into the right durable place. Use when the user runs /check-understanding, asks "what do you understand about X", "let me quiz you on X", or says they are worried the agent has the architecture wrong.
---

# Check understanding

This is grilling in reverse. The user asks the questions, and the agent answers from what it believes.
The point is to **expose** the agent's model of the system, not to look right. A confident wrong answer
that gets corrected is worth more than a vague answer that can't be.

Arguments: an area of the system. With no area, ask which one, and stop.

## 1. Prepare (before the first answer)

Load what a fresh session would believe about the area, and nothing more:

- the glossary (`CONTEXT.md`, or the one `CONTEXT-MAP.md` points to): the entries for the area
- the ADRs and design docs that mention its terms (grep)
- memory files whose names or descriptions match
- the code on the default branch of the owning repository, fetched first. Read with
  `git show origin/main:<path>` and `git grep … origin/main`, not a local checkout that may be stale.
  Use a search sub-agent for a wide area.

Then open with a **claims sheet**: 10–20 numbered, one-line claims about how the area works, each
tagged with where it came from:

- `[code]`: read in code on the default branch (give file:line)
- `[doc]`: the glossary, an ADR or a design doc says so
- `[memory]`: from memory
- `[inferred]`: a guess from names or shape. Mark these honestly; they are the likeliest to be wrong.

End the sheet with: "Mark any number wrong, or ask me anything." The sheet lets the user strike a whole
wrong model in one pass instead of finding it question by question.

## 2. Answer each question

- Answer what was asked, in a few lines. Say what you believe, not what the code ought to do.
- Tag each statement `[code]`, `[doc]`, `[memory]` or `[inferred]`. Say "I don't know" when that is the
  truth, and name what you would read to find out. Never fill a gap with a plausible guess shown as fact.
- When code and docs disagree, give both. Don't pick one silently.
- Don't defend an answer once the user says it is wrong, and don't over-apologise. Move to step 3.

## 3. On each correction

1. **Restate** the user's model in your own words, specifically enough that they can say "yes, exactly"
   or "no". Ask until they say yes. A correction you have only half understood isn't a correction yet.
2. **Find the source** of the wrong belief: a stale glossary line, a superseded ADR, a misleading name in
   code, a memory file, or your own inference. Quote it.
3. **Check the code against their model.** If the code does what they say, the docs or memory were
   wrong. If the code does what you said, the code disagrees with the intended design. Say so plainly:
   that is a possible bug, not a fix for your understanding.
4. **Log it** in the session ledger and move on. Don't fix files mid-session.

Ledger: `<scratchpad>/check-understanding-<area>.md`, one entry per correction:

```
## C<n>: <short title>
Wrong belief: <what the agent said>
Correct model: <the user's model, as they confirmed it>
Source of the error: <file:line or "inferred">
Code agrees with: user | agent's old belief | unclear
Fix goes to: glossary | ADR <n> | doc <path> | memory <file> | issue (code disagrees)
```

## 4. Document the shared understanding (after each pass)

The user's corrections describe the **intended** design; where code differs, the code is wrong. Log the
gap once and don't keep arguing it.

1. Revise the understanding sheet so it shows the corrected model, with each changed item marked by its
   correction number, and what is still unreviewed marked too.
2. Publish it with the ledger where the project keeps working documents, so the user can read it outside
   the session. Ask where if the project doesn't say. Walk it with them again.
3. Repeat passes until **the user says** the agent understands it right. Only then go to step 5.

## 5. Wrap up (only after the user says the understanding is right)

No issues, pull requests or doc edits before the user says so.

1. Show the ledger as a short table: correction, where the fix goes.
2. Put each fix where it belongs:
   - **A domain term or definition**: the glossary. **A settled decision**: a new or amended ADR, following
     the `domain-modeling` skill. Grep every ADR and the glossary for sentences the correction contradicts,
     and fix all of them.
   - **A stale or wrong doc**: that doc.
   - **Something only agents need** (a working rule, a pointer): a memory file. Update an existing one when
     one covers it, and delete memories the correction proves wrong.
   - **Code that disagrees with the user's model**: an issue in the owning repository. Don't fix it in this
     session unless the user asks.
3. Repository files change in a git worktree, as one pull request per session. Its body lists each
   correction in the user's confirmed wording. Memory changes need no pull request.
4. Ask before writing anything. The user approves the table, then you apply it.
5. If a spec or plan in progress depends on a corrected belief, name which decision is affected and what
   has to be redone. Don't edit the spec in this skill.

## Rules

- Don't read ahead to "pass". Answer from what the prepared sources say. Reading the code to check a claim
  is fine and expected; say you did.
- One area at a time. When an answer opens a second area, note it for a later run.
- Keep answers short. The user is probing, and a long answer hides the one wrong sentence.
