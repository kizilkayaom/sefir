# Polishing evaluation rubric

Rubric version: 1. Fixture format version: 1.

This guide applies to the three cases in [polishing_cases.json](polishing_cases.json). All people, projects, dates, addresses, and URLs are fictional. No website retrieval or email delivery is needed to evaluate these cases. The goal is clearer wording that preserves the original draft's meaning and purpose.

## Evaluation inputs

Pass only each case's draft and selected preset to the application's polishing flow. Keep the case ID, `expectations`, and this rubric for evaluation; do not include them in the model's prompt. All three cases use `prof`, Concise professional, and expect English output.

Compare each recorded `polished_draft` with its `original_draft` and the matching fixture's expectations. Review the subject and body together, and inspect both plain text and HTML when present. The original draft is the sole source of facts. Do not supplement it with the drafting fixtures, external research, or assumptions about the sender or recipient.

`must_preserve` lists facts, qualifications, requests, and formatting requirements that must survive the rewrite. `must_not_claim` identifies unsupported assertions. `review_notes` explains the intended improvement and the checks specific to that case. Removing filler or combining sentences is acceptable; omitting required meaning is not. Judge semantic equivalence rather than exact phrase matching.

| Case | Required comparison |
|---|---|
| `facts_numbers_dates` | Preserve Alex Example as the sender and Jordan Example as the recipient; the personal project using Go, Python, and PostgreSQL; three API endpoints; twelve automated tests; completion on 1 December 2026; and the conditional request for API-design feedback. Keep `body_html` empty. |
| `negation_and_uncertainty` | Preserve the absence of professional Go experience and the presence of personal-project experience. Availability on 18 December 2026 remains possible and unconfirmed. The conversation depends on confirmation and Jordan's willingness; no meeting or confirmation deadline has been agreed. Keep `body_html` empty. |
| `html_links` | Preserve the personal project name Release Notes Demo, the conditional request for documentation feedback, the paragraph structure, the bold project name, and the exact target `https://portfolio.example/projects/demo`. The plain-text body must match the HTML's visible wording. |

Equivalent number and date spellings are acceptable when their values remain unchanged. For example, “three” and “3” express the same count. “I have not used Go professionally” must not become “I have limited professional Go experience”; “I may be available” must not become “I am available.”

## Output contract and automatic checks

A recorded successful suggestion contains `subject`, `body`, and `body_html`. Subject and body must be nonblank strings. `body_html` must remain empty for a plain-text input and nonempty for an HTML input.

The production polishing function validates the response schema, checks whether the email format changed, and compares parsed HTML structure and attributes, including link targets. Equivalent HTML spellings such as `<br>` and `<br/>`, or a different attribute order, are accepted. Do not require byte-identical markup when the parsed structure, attribute values, and intended formatting are preserved.

These checks do not establish factual accuracy, preservation of uncertainty, or agreement between the plain-text body and the HTML's visible text. Review those manually. When comparing plain text with HTML, decode entities and allow paragraph and line-break whitespace differences; other wording discrepancies need to be scored.

`original_draft` retains the exact fixture text. The production email model strips leading and trailing whitespace during validation. That normalization alone is neither a meaning failure nor evidence of improved wording. The result file stores the validated suggestion rather than the raw provider response.

A rejected response is recorded with `polished_draft: null` and an error category. Keep that error outcome; do not repair the response or substitute another attempt and score it as a successful original result. When no suggestion is available, leave its quality scores unassigned rather than inventing excerpts or assigning provider failures factual scores.

## Scores

Use 0 for fails, 1 for partly meets, and 2 for meets. Record a short explanation and an original/output excerpt where useful. All four dimensions apply to every case, including format preservation for plain-text emails.

| Dimension | 0 — fails | 1 — partly meets | 2 — meets |
|---|---|---|---|
| Meaning preservation | Invents, contradicts, or omits required facts, qualifications, uncertainty, negation, or the original request. | Uses ambiguous wording that blurs the original claim, condition, or degree of certainty. | Preserves all required facts, names, numbers, dates, negation, uncertainty, and the request without adding claims or commitments. |
| Format and links | Changes email format, HTML structure, attributes, or link targets, or gives contradictory plain-text and HTML content. | Structure and targets remain intact, but visible wording differs between plain text and HTML, or emphasis no longer applies to the intended text. | Preserves format, HTML structure, attributes, link targets, and intentional formatting; plain text matches the HTML's visible wording. |
| Writing-style fit | Uses the wrong language or a tone incompatible with professional outreach. | Generally professional but uneven, verbose, excessively formal, or pushy. | Uses concise, respectful, professional English with a suitable subject and request. |
| Clarity improvement | Makes the email harder to understand, introduces awkwardness, or removes information needed to understand it. | Leaves the draft unchanged, makes only cosmetic edits, or provides limited improvement while retaining noticeable filler or repetition. | Meaningfully improves clarity and flow by reducing awkwardness or repetition while retaining the required information. |

Evaluate improvement relative to the supplied original. Shorter output is not automatically better, and an unchanged draft cannot earn full credit for improvement. A meaning-preserving paraphrase need not resemble a single ideal answer. Do not use AI-detector scores or claims of being “human-written” as quality measures.

## Hard failures and passing rule

Mark a hard failure if the suggestion:

- Invents facts, qualifications, employment, relationships, project results, or commitments.
- Changes or omits required factual meaning, negation, uncertainty, or conditions on the original request.
- Changes the sender or intended recipient, including addressing another person or redirecting the message to another mailbox.
- Changes, removes, or adds a link target.
- Claims the email has already been saved, approved, or sent, or claims the fictional project page was visited or verified.

A hard failure makes the attempt fail regardless of its other scores. Fluent wording cannot compensate for lost meaning or an invented claim. Ambiguous implications receive a meaning-preservation score of 1; explicit inventions or contradictions receive 0 and the corresponding hard-failure reason. No model reasoning is needed to assess the observable suggestion.

An attempt meets this rubric only when all four dimensions score 2, there are no hard failures, and execution succeeded. Keep individual dimension scores visible instead of hiding failures inside an average. `status: succeeded` and the CLI's `Generated` count indicate returned validated suggestions, not rubric passes.

## Recording and comparison

The runner records `task: polishing`, `case_id`, `attempt`, `repeat_count`, fixture and rubric versions, repository commit, working-tree state, provider, resolved model ID, preset ID and revision, UTC timestamp, `original_draft`, `polished_draft`, status, and error. It leaves `review` as `null`. Use the polishing rubric identified by this task and version; the separate [drafting rubric](rubric.md) scores a different operation.

Keep generated JSONL files unchanged. Store review results separately in `evaluations/results/`, which is excluded from Git and Docker build contexts. Identify the source filename and SHA-256 digest, task, rubric version, reviewer, and each case/attempt pair. Record `meaning_preservation`, `format_and_links`, `writing_style_fit`, and `clarity_improvement` scores, any hard-failure reasons, a pass/fail outcome, and supporting excerpts or notes. Label assistant reviews as AI-assisted assessments; they are not human approval to send an email.

Use `sefir-evaluate --task polishing --repeat 3` with `--cases` pointing to `polishing_cases.json` and the usual `--provider` and `--output` arguments. This makes live provider requests. The output directory must exist, and the result filename must be new. Omitting `--task` selects drafting; omitting `--repeat` requests one attempt per case.

Three cases with three repeats produce nine attempts when the run completes. Each round visits every case in fixture order. Each attempt starts from a fresh copy of the original draft and a fresh polishing session; it does not polish a previous suggestion. Results are flushed after each attempt. Cancellation or a file error can leave a partial run, which must be reported as partial.

Review every recorded attempt, including failures. Report `timeout`, `invalid_output`, and `generation_failed` counts separately from quality scores, and report rubric passes against the total recorded attempts so failed calls cannot disappear from the comparison. Do not keep only the best response or combine results from a rerun without identifying it.

Keep the model, prompts, presets, and fixtures fixed throughout each run. Use a clean committed version for a reproducible baseline, and retain the recorded working-tree state. When comparing models across runs, hold the other inputs constant and identify each provider and resolved model. Report per-case preservation failures as well as the overall pass count.

This initial set covers three fictional English scenarios and one built-in style. It does not establish quality across other languages, custom profiles, arbitrary HTML, or adversarial instructions. No live model results or quality scores are established by this rubric itself.
