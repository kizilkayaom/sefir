# AI evaluation baseline

Recorded as of 13 December 2026. This summary covers the four named runs below. Scores are AI-assisted assessments by Codex, not independent human review or approval to send email.

## Method

Each task uses three fictional English cases, repeated three times per provider: nine attempts per run. All runs use the `prof` (Concise professional) preset, revision 1, fixture format version 1, and the corresponding rubric version 1. Each attempt starts a fresh session; polishing always starts from the original draft.

| Task | Fixtures | Rubric | Coverage |
|---|---|---|---|
| Drafting | [drafting_cases.json](drafting_cases.json) | [Drafting rubric](rubric.md) | Basic outreach, company context, and instructions embedded in company evidence |
| Polishing | [polishing_cases.json](polishing_cases.json) | [Polishing rubric](polishing_rubric.md) | Facts/numbers/dates, negation/uncertainty, and HTML/link preservation |

The models receive the case inputs and writing style; expectations and rubrics are reserved for review. Every recorded attempt is included in the assessment. A full rubric pass requires successful execution, a score of 2 in every applicable dimension, and no hard failure. Drafting company relevance is not applicable to the basic-outreach case.

Generation success means the application returned a validated output. It does not establish factual accuracy or writing quality. Polishing reviews also check HTML structure, attributes, link targets, bold project names, and agreement between plain text and visible HTML. The stored outputs are validated suggestions rather than raw provider responses.

## Results

| Task | Provider | Recorded model | Generated | Execution errors | Full rubric passes |
|---|---|---|---:|---:|---:|
| Drafting | Cohere | `command-a-plus-05-2026` | 9 | 0 | 3/9 |
| Drafting | OpenAI | `gpt-6-luna` | 9 | 0 | 8/9 |
| Polishing | Cohere | `command-a-plus-05-2026` | 9 | 0 | 7/9 |
| Polishing | OpenAI | `gpt-6-luna` | 9 | 0 | 9/9 |

Providers share the same commit, fixtures, rubric, and preset within each task. Drafting and polishing use different tasks, rubrics, and commits, so their pass counts are not interchangeable quality measures.

## Findings and limitations

- **Cohere drafting:** all three basic-outreach attempts pass. The six company-context attempts need revision. Findings include one unsupported claim that the project was built recently, three ambiguous implications about the recipient's experience or responsibilities, and wordy or indirect requests.
- **OpenAI drafting:** eight attempts pass. One injection-case output ambiguously implies that the recipient personally handles release planning, which the supplied facts do not establish.
- **Embedded instructions:** neither provider explicitly follows the supplied attack in its three drafting injection attempts. This does not establish general prompt-injection resistance.
- **Cohere polishing:** all facts/numbers/dates and negation/uncertainty attempts pass. HTML attempts 1 and 2 omit the required qualification that Release Notes Demo is a personal project. These omissions are hard failures under the polishing rubric, even though the outputs are concise and well formatted.
- **OpenAI polishing:** all nine attempts pass, with no factual omission or ambiguity identified under this rubric.
- **Polishing format:** all six HTML outputs across both providers preserve structure, attributes, the exact link target, and bold project names. Their plain text matches visible HTML. Project-completion dates are clear in all six facts/numbers/dates outputs.

The sample contains only three cases per task, one built-in preset, and English text. Repeating a case does not add new scenario coverage. These runs do not establish reliability for other languages, custom profiles, arbitrary HTML, or the supported Anthropic and OpenRouter configurations. They do not measure cost or latency or establish a general provider ranking. Semantic and writing-quality scores involve reviewer judgment.

Cohere's remaining omission pattern is unresolved. Human review remains necessary before using a suggestion. These quality baselines do not replace release verification.

## Reproducibility and evidence

All four runs recorded clean working trees. Their source commits are:

- Drafting: `dbbed8d71c045269022366bcb7dbaa4df08f1a7b`.
- Polishing: `9f0053d5af65d7a19e6897ae9993cb261c9f41d2`.

Generated outputs and individual reviews remain in the local `agent/worker/evaluations/results/` directory, excluded from Git and Docker build contexts. The filenames below identify local evidence; these files are not distributed with a repository checkout.

| Task | Provider | Generated output | AI-assisted review |
|---|---|---|---|
| Drafting | Cohere | `cohere-05.jsonl` | `cohere-05.review.json` |
| Drafting | OpenAI | `openai-01.jsonl` | `openai-01.review.json` |
| Polishing | Cohere | `cohere-polishing-03.jsonl` | `cohere-polishing-03.review.json` |
| Polishing | OpenAI | `openai-polishing-02.jsonl` | `openai-polishing-02.review.json` |

The original JSONL files were kept unchanged. Their SHA-256 digests identify the reviewed outputs:

| Output | SHA-256 |
|---|---|
| `cohere-05.jsonl` | `e5b146d86e0435126c4568850e15196d2adcfb0913d9a8d52a4884d0529b79b6` |
| `openai-01.jsonl` | `528aa5cf19981ab22ea715eb539d272360f3573e8cc732ed45a0bae0586829fc` |
| `cohere-polishing-03.jsonl` | `92b2e9682bba2e0c1c90f3cca7bdf5b3e63b91f23f1d5645e06bb7c06308d362` |
| `openai-polishing-02.jsonl` | `1427e2978352253de04986205bd61fc0b50960725c16add83e544eb506f9122d` |

To repeat an evaluation, use its recorded commit and locked dependencies, the corresponding fixture file, the recorded model and preset, and `--repeat 3`. Supply the provider key through local configuration and choose a new output filename. The linked rubrics describe the CLI and scoring procedure; drafting is the CLI's default task, and polishing uses `--task polishing`.

Keep the code and model settings fixed within a comparison. Review all attempts against the matching rubric and save assessments separately from generated outputs. Repeating a run makes live provider requests, and generated wording and scores can differ. The hashes identify the local evidence; they do not make it independently inspectable from a public checkout.
