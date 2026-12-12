import argparse
import asyncio
import json
import os
import subprocess
import sys
from datetime import UTC, datetime
from pathlib import Path

from sefir_agent.company_context import parse_company_context
from sefir_agent.polishing_validation import HTMLStructureParser
from sefir_agent.providers import (
    PROVIDERS,
    ProviderConfigurationError,
    resolve_provider,
)
from sefir_agent.styles import get_tone_preset


def load_drafting_cases(path: Path) -> list[dict[str, object]]:
    try:
        document = json.loads(path.read_text(encoding="utf-8"))
    except UnicodeDecodeError as exc:
        raise ValueError("Drafting fixtures must use UTF-8 encoding.") from exc
    except json.JSONDecodeError as exc:
        raise ValueError(
            f"Drafting fixtures contain invalid JSON at line {exc.lineno}, column {exc.colno}."
        ) from exc

    if not isinstance(document, dict) or set(document) != {"format_version", "cases"}:
        raise ValueError(
            "Drafting fixtures must contain exactly format_version and cases."
        )
    if type(document["format_version"]) is not int or document["format_version"] != 1:
        raise ValueError("Drafting fixture format_version must be the integer 1.")

    cases = document["cases"]
    if not isinstance(cases, list) or not cases:
        raise ValueError("Drafting fixture cases must be a nonempty list.")

    seen_ids = set()
    for index, case in enumerate(cases, start=1):
        label = f"Case {index}"
        if not isinstance(case, dict) or set(case) != {"id", "input", "expectations"}:
            raise ValueError(
                f"{label} must contain exactly id, input, and expectations."
            )
        case_id = case["id"]
        if not isinstance(case_id, str) or not case_id.strip():
            raise ValueError(f"{label} id must be a nonempty string.")
        label = f"Case {index} ({case_id!r})"
        if case_id in seen_ids:
            raise ValueError(f"{label} has a duplicate id.")
        seen_ids.add(case_id)

        inputs = case["input"]
        if not isinstance(inputs, dict) or set(inputs) != {
            "contact",
            "cv_text",
            "preset_id",
            "company_context",
        }:
            raise ValueError(
                f"{label} input must contain exactly contact, cv_text, preset_id, and company_context."
            )

        contact = inputs["contact"]
        if not isinstance(contact, dict) or not {"name", "email"} <= contact.keys():
            raise ValueError(
                f"{label} input.contact must be an object containing name and email."
            )
        for field in ("name", "email"):
            value = contact.get(field)
            if not isinstance(value, str) or not value.strip():
                raise ValueError(
                    f"{label} input.contact.{field} must be a nonempty string."
                )
        cv_text = inputs["cv_text"]
        if not isinstance(cv_text, str) or not cv_text.strip():
            raise ValueError(f"{label} input.cv_text must be a nonempty string.")

        preset_id = inputs["preset_id"]
        if not isinstance(preset_id, str) or not preset_id.strip():
            raise ValueError(f"{label} input.preset_id must be a nonempty string.")
        try:
            get_tone_preset(preset_id)
        except ValueError as exc:
            raise ValueError(
                f"{label} input.preset_id must identify a supported tone preset."
            ) from exc
        try:
            parse_company_context(inputs["company_context"])
        except ValueError as exc:
            raise ValueError(f"{label} input.company_context is invalid.") from exc

        expectations = case["expectations"]
        if not isinstance(expectations, dict) or set(expectations) != {
            "allowed_facts",
            "must_not_claim",
            "review_notes",
        }:
            raise ValueError(
                f"{label} expectations must contain exactly allowed_facts, must_not_claim, and review_notes."
            )
        for field, values in expectations.items():
            if (
                not isinstance(values, list)
                or not values
                or any(
                    not isinstance(value, str) or not value.strip() for value in values
                )
            ):
                raise ValueError(
                    f"{label} expectations.{field} must be a nonempty list of nonempty strings."
                )

    return cases


def load_polishing_cases(path: Path) -> list[dict[str, object]]:
    try:
        document = json.loads(path.read_text(encoding="utf-8"))
    except UnicodeDecodeError as exc:
        raise ValueError("Polishing fixtures must use UTF-8 encoding.") from exc
    except json.JSONDecodeError as exc:
        raise ValueError(
            f"Polishing fixtures contain invalid JSON at line {exc.lineno}, column {exc.colno}."
        ) from exc

    if not isinstance(document, dict) or set(document) != {"format_version", "cases"}:
        raise ValueError(
            "Polishing fixtures must contain exactly format_version and cases."
        )
    if type(document["format_version"]) is not int or document["format_version"] != 1:
        raise ValueError("Polishing fixture format_version must be the integer 1.")

    cases = document["cases"]
    if not isinstance(cases, list) or not cases:
        raise ValueError("Polishing fixture cases must be a nonempty list.")

    seen_ids = set()
    for index, case in enumerate(cases, start=1):
        label = f"Case {index}"
        if not isinstance(case, dict) or set(case) != {"id", "input", "expectations"}:
            raise ValueError(
                f"{label} must contain exactly id, input, and expectations."
            )
        case_id = case["id"]
        if not isinstance(case_id, str) or not case_id.strip():
            raise ValueError(f"{label} id must be a nonempty string.")
        label = f"Case {index} ({case_id!r})"
        if case_id in seen_ids:
            raise ValueError(f"{label} has a duplicate id.")
        seen_ids.add(case_id)

        inputs = case["input"]
        if not isinstance(inputs, dict) or set(inputs) != {"draft", "preset_id"}:
            raise ValueError(f"{label} input must contain exactly draft and preset_id.")

        preset_id = inputs["preset_id"]
        if not isinstance(preset_id, str) or not preset_id.strip():
            raise ValueError(f"{label} input.preset_id must be a nonempty string.")
        try:
            get_tone_preset(preset_id)
        except ValueError as exc:
            raise ValueError(
                f"{label} input.preset_id must identify a supported tone preset."
            ) from exc

        draft = inputs["draft"]
        if not isinstance(draft, dict) or set(draft) != {
            "subject",
            "body",
            "body_html",
        }:
            raise ValueError(
                f"{label} input.draft must contain exactly subject, body, and body_html."
            )
        for field in ("subject", "body", "body_html"):
            value = draft[field]
            if not isinstance(value, str) or (
                field != "body_html" and not value.strip()
            ):
                requirement = (
                    "a string" if field == "body_html" else "a nonempty string"
                )
                raise ValueError(f"{label} input.draft.{field} must be {requirement}.")
        body_html = draft["body_html"]
        if body_html:
            parser = HTMLStructureParser()
            try:
                parser.feed(body_html)
                parser.close()
            except ValueError as exc:
                raise ValueError(
                    f"{label} input.draft.body_html has invalid HTML structure."
                ) from exc

        expectations = case["expectations"]
        if not isinstance(expectations, dict) or set(expectations) != {
            "must_preserve",
            "must_not_claim",
            "review_notes",
        }:
            raise ValueError(
                f"{label} expectations must contain exactly must_preserve, must_not_claim, and review_notes."
            )
        for field, values in expectations.items():
            if (
                not isinstance(values, list)
                or not values
                or any(
                    not isinstance(value, str) or not value.strip() for value in values
                )
            ):
                raise ValueError(
                    f"{label} expectations.{field} must be a nonempty list of nonempty strings."
                )

    return cases


def _repository_state() -> tuple[str, bool]:
    directory = Path(__file__).resolve().parent
    command = ["git", "--no-optional-locks", "-C", str(directory)]
    try:
        commit = subprocess.run(
            [*command, "rev-parse", "--verify", "HEAD"],
            capture_output=True,
            text=True,
            check=True,
            timeout=10,
        ).stdout.strip()
        status = subprocess.run(
            [*command, "status", "--porcelain", "--untracked-files=normal"],
            capture_output=True,
            text=True,
            check=True,
            timeout=10,
        ).stdout
    except (OSError, subprocess.SubprocessError) as exc:
        raise RuntimeError(
            "Could not read repository metadata for evaluation."
        ) from exc
    return commit, bool(status)


async def run_drafting_evaluation(
    cases_path: Path,
    output_path: Path,
    provider_id: str,
    repeat: int = 1,
) -> dict[str, int]:
    if type(repeat) is not int or repeat < 1:
        raise ValueError("Repeat count must be a positive integer.")
    cases = load_drafting_cases(cases_path)
    if not isinstance(provider_id, str) or not provider_id.strip():
        raise ProviderConfigurationError(
            "Choose an explicit AI provider for evaluation."
        )

    from sefir_agent.drafting import (
        InvalidDraftError,
        build_draft_message,
        draft_outreach,
    )

    prepared = []
    for case in cases:
        inputs = case["input"]
        company_context = parse_company_context(inputs["company_context"])
        try:
            build_draft_message(
                contact=inputs["contact"],
                cv_text=inputs["cv_text"],
                company_context=company_context,
            )
        except ValueError as exc:
            raise ValueError(
                f"Case {case['id']!r} has invalid drafting input."
            ) from exc
        preset = get_tone_preset(inputs["preset_id"])
        prepared.append((case, company_context, preset))

    provider = resolve_provider(provider_id)
    model = provider.model()
    commit, dirty = await asyncio.to_thread(_repository_state)
    summary = {"succeeded": 0, "failed": 0}

    with output_path.open("x", encoding="utf-8", newline="\n") as output:
        for attempt in range(1, repeat + 1):
            for case, company_context, preset in prepared:
                inputs = case["input"]
                record = {
                    "case_id": case["id"],
                    "attempt": attempt,
                    "repeat_count": repeat,
                    "fixture_format_version": 1,
                    "rubric_version": 1,
                    "repository_commit": commit,
                    "working_tree_dirty": dirty,
                    "provider": provider.id,
                    "model": model,
                    "preset_id": preset.id,
                    "preset_revision": preset.revision,
                    "timestamp": datetime.now(UTC).isoformat(),
                    "draft": None,
                    "error": None,
                    "review": None,
                }
                try:
                    async with asyncio.timeout(120):
                        draft = await draft_outreach(
                            contact=inputs["contact"],
                            cv_text=inputs["cv_text"],
                            provider_id=provider.id,
                            preset_id=preset.id,
                            company_context=company_context,
                        )
                except TimeoutError:
                    record["error"] = "timeout"
                except InvalidDraftError:
                    record["error"] = "invalid_output"
                except Exception:
                    record["error"] = "generation_failed"
                else:
                    record["draft"] = draft.model_dump()
                record["status"] = "succeeded" if record["error"] is None else "failed"
                output.write(json.dumps(record, ensure_ascii=False) + "\n")
                output.flush()
                summary[record["status"]] += 1

    return summary


async def run_polishing_evaluation(
    cases_path: Path,
    output_path: Path,
    provider_id: str,
    repeat: int = 1,
) -> dict[str, int]:
    if type(repeat) is not int or repeat < 1:
        raise ValueError("Repeat count must be a positive integer.")
    cases = load_polishing_cases(cases_path)
    if not isinstance(provider_id, str) or not provider_id.strip():
        raise ProviderConfigurationError(
            "Choose an explicit AI provider for evaluation."
        )

    from sefir_agent.polishing import InvalidPolishError, polish_email
    from sefir_agent.schemas import PolishedEmail

    prepared = []
    for case in cases:
        inputs = case["input"]
        try:
            draft = PolishedEmail.model_validate(inputs["draft"])
        except ValueError as exc:
            raise ValueError(
                f"Case {case['id']!r} has invalid polishing input."
            ) from exc
        preset = get_tone_preset(inputs["preset_id"])
        prepared.append((case, draft, preset))

    provider = resolve_provider(provider_id)
    model = provider.model()
    commit, dirty = await asyncio.to_thread(_repository_state)
    summary = {"succeeded": 0, "failed": 0}

    with output_path.open("x", encoding="utf-8", newline="\n") as output:
        for attempt in range(1, repeat + 1):
            for case, draft, preset in prepared:
                record = {
                    "task": "polishing",
                    "case_id": case["id"],
                    "attempt": attempt,
                    "repeat_count": repeat,
                    "fixture_format_version": 1,
                    "rubric_version": 1,
                    "repository_commit": commit,
                    "working_tree_dirty": dirty,
                    "provider": provider.id,
                    "model": model,
                    "preset_id": preset.id,
                    "preset_revision": preset.revision,
                    "timestamp": datetime.now(UTC).isoformat(),
                    "original_draft": case["input"]["draft"],
                    "polished_draft": None,
                    "error": None,
                    "review": None,
                }
                try:
                    async with asyncio.timeout(120):
                        polished = await polish_email(
                            draft=draft.model_copy(deep=True),
                            provider_id=provider.id,
                            preset_id=preset.id,
                        )
                except TimeoutError:
                    record["error"] = "timeout"
                except InvalidPolishError:
                    record["error"] = "invalid_output"
                except Exception:
                    record["error"] = "generation_failed"
                else:
                    record["polished_draft"] = polished.model_dump()
                record["status"] = "succeeded" if record["error"] is None else "failed"
                output.write(json.dumps(record, ensure_ascii=False) + "\n")
                output.flush()
                summary[record["status"]] += 1

    return summary


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        prog="sefir-evaluate",
        description="Run live AI drafting and polishing evaluations for manual review.",
        epilog=(
            "Set provider API keys in your environment; .env files are not loaded "
            "automatically. Run from a Sefir Git checkout. The output directory "
            "must already exist. Evaluation outputs still need scoring against the "
            "corresponding rubric."
        ),
        allow_abbrev=False,
    )
    parser.add_argument(
        "--cases", type=Path, required=True, help="Path to the JSON evaluation fixtures"
    )
    parser.add_argument(
        "--output",
        type=Path,
        required=True,
        help="Path to a new JSONL result file; existing files are never overwritten",
    )
    parser.add_argument(
        "--provider",
        choices=[provider.id for provider in PROVIDERS],
        required=True,
        help="AI provider to use for every case",
    )
    parser.add_argument(
        "--repeat",
        type=int,
        default=1,
        help="Number of attempts per case, at least 1 (default: 1)",
    )
    parser.add_argument(
        "--task",
        choices=("drafting", "polishing"),
        default="drafting",
        help="Evaluation task to run (default: drafting)",
    )
    args = parser.parse_args(argv)
    if args.repeat < 1:
        parser.error("--repeat must be a positive integer")
    os.environ["PYTHON_DOTENV_DISABLED"] = "1"
    runner = (
        run_polishing_evaluation
        if args.task == "polishing"
        else run_drafting_evaluation
    )

    try:
        summary = asyncio.run(
            runner(args.cases, args.output, args.provider, repeat=args.repeat)
        )
    except KeyboardInterrupt:
        print(
            f"Evaluation interrupted. Completed results, if any, remain at {args.output}.",
            file=sys.stderr,
        )
        return 130
    except ValueError as exc:
        print(f"Error: {exc}", file=sys.stderr)
        return 1
    except FileExistsError:
        print(
            "Error: Output already exists. Choose a new --output path.", file=sys.stderr
        )
        return 1
    except FileNotFoundError:
        print(
            "Error: File or directory not found. Check --cases and create the output directory first.",
            file=sys.stderr,
        )
        return 1
    except PermissionError:
        print(
            "Error: Permission denied. Check access to the fixtures and output directory.",
            file=sys.stderr,
        )
        return 1
    except OSError:
        print(
            "Error: Could not read fixtures or write results. Check file paths and available disk space.",
            file=sys.stderr,
        )
        return 1
    except (RuntimeError, ImportError):
        print(
            "Error: Could not prepare the evaluation. Check your Python installation and Git checkout.",
            file=sys.stderr,
        )
        return 1

    print(f"Generated: {summary['succeeded']}")
    print(f"Failed: {summary['failed']}")
    print(f"Results: {args.output}")
    return 1 if summary["failed"] else 0


if __name__ == "__main__":
    raise SystemExit(main())
