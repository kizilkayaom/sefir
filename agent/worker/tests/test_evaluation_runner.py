import asyncio
import importlib
import json
import os
import subprocess
import tempfile
import unittest
from datetime import UTC, datetime
from pathlib import Path
from unittest.mock import AsyncMock, MagicMock, call, patch

from sefir_agent import evaluation
from sefir_agent.providers import ProviderConfigurationError
from sefir_agent.schemas import EmailDraft

FIXTURE_PATH = (
    Path(__file__).resolve().parents[1] / "evaluations" / "drafting_cases.json"
)


class DraftingEvaluationTests(unittest.IsolatedAsyncioTestCase):
    @classmethod
    def setUpClass(cls) -> None:
        with patch.dict(
            os.environ,
            {
                "LITELLM_MODE": "PRODUCTION",
                "LITELLM_LOCAL_MODEL_COST_MAP": "True",
                "PYTHON_DOTENV_DISABLED": "1",
            },
        ):
            cls.drafting = importlib.import_module("sefir_agent.drafting")

    def setUp(self) -> None:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.cases_path = Path(directory.name) / "cases.json"
        self.output_path = Path(directory.name) / "results.jsonl"
        self.document = json.loads(FIXTURE_PATH.read_text(encoding="utf-8"))
        self.save_cases()
        self.enterContext(
            patch.dict(
                os.environ,
                {
                    "OPENAI_API_KEY": "private-test-key",
                    "SEFIR_OPENAI_MODEL": "evaluation-model",
                    "SEFIR_DEFAULT_PROVIDER": "cohere",
                    "LITELLM_MODE": "PRODUCTION",
                    "LITELLM_LOCAL_MODEL_COST_MAP": "True",
                    "PYTHON_DOTENV_DISABLED": "1",
                },
                clear=True,
            )
        )
        self.commit = "a" * 40
        self.repository = self.enterContext(
            patch.object(
                evaluation, "_repository_state", return_value=(self.commit, False)
            )
        )
        self.draft = EmailDraft(
            subject="An introduction from Alex",
            body="Hi Jordan,\n\nA fictional introduction from İstanbul.\n\nAlex",
        )
        self.generate = self.enterContext(
            patch.object(self.drafting, "draft_outreach", new_callable=AsyncMock)
        )
        self.generate.return_value = self.draft

    def save_cases(self) -> None:
        self.cases_path.write_text(
            json.dumps(self.document, ensure_ascii=False), encoding="utf-8"
        )

    def read_results(self) -> list[dict[str, object]]:
        return [
            json.loads(line)
            for line in self.output_path.read_text(encoding="utf-8").splitlines()
        ]

    async def test_runs_sequentially_and_flushes_each_unscored_result(self) -> None:
        self.document["cases"][1]["input"]["preset_id"] = "formal"
        self.save_cases()
        self.repository.return_value = (self.commit, True)
        completed = 0

        async def generate(**arguments):
            nonlocal completed
            self.assertEqual(len(self.read_results()), completed)
            inputs = self.document["cases"][completed]["input"]
            self.assertEqual(
                set(arguments),
                {"contact", "cv_text", "provider_id", "preset_id", "company_context"},
            )
            self.assertEqual(arguments["contact"], inputs["contact"])
            self.assertEqual(arguments["cv_text"], inputs["cv_text"])
            self.assertEqual(arguments["preset_id"], inputs["preset_id"])
            self.assertEqual(arguments["provider_id"], "openai")
            context = arguments["company_context"]
            self.assertEqual(
                context.model_dump() if context is not None else None,
                inputs["company_context"],
            )
            await asyncio.sleep(0)
            completed += 1
            return self.draft

        self.generate.side_effect = generate
        started = datetime.now(UTC)
        summary = await evaluation.run_drafting_evaluation(
            self.cases_path, self.output_path, "openai"
        )
        finished = datetime.now(UTC)

        self.assertEqual(summary, {"succeeded": 3, "failed": 0})
        self.assertEqual(completed, 3)
        self.repository.assert_called_once_with()
        for case, record in zip(
            self.document["cases"], self.read_results(), strict=True
        ):
            self.assertEqual(record["case_id"], case["id"])
            self.assertEqual(record["attempt"], 1)
            self.assertEqual(record["repeat_count"], 1)
            self.assertEqual(record["fixture_format_version"], 1)
            self.assertEqual(record["rubric_version"], 1)
            self.assertEqual(record["repository_commit"], self.commit)
            self.assertIs(record["working_tree_dirty"], True)
            self.assertEqual(record["provider"], "openai")
            self.assertEqual(record["model"], "evaluation-model")
            self.assertEqual(record["preset_id"], case["input"]["preset_id"])
            self.assertEqual(record["preset_revision"], 1)
            timestamp = datetime.fromisoformat(record["timestamp"])
            self.assertEqual(timestamp.utcoffset(), UTC.utcoffset(timestamp))
            self.assertLessEqual(started, timestamp)
            self.assertLessEqual(timestamp, finished)
            self.assertEqual(record["draft"], self.draft.model_dump())
            self.assertEqual(record["status"], "succeeded")
            self.assertIsNone(record["error"])
            self.assertIsNone(record["review"])
        encoded = self.output_path.read_text(encoding="utf-8")
        self.assertIn("İstanbul", encoded)
        self.assertTrue(encoded.endswith("\n"))
        self.assertNotIn("private-test-key", encoded)

    async def test_repeats_every_case_and_preserves_each_numbered_result(self) -> None:
        completed = 0
        drafts = [
            EmailDraft(
                subject=f"Draft {index + 1}", body=f"Fictional body {index + 1}."
            )
            for index in range(9)
        ]

        async def generate(**arguments):
            nonlocal completed
            self.assertEqual(len(self.read_results()), completed)
            case = self.document["cases"][completed % 3]
            self.assertEqual(arguments["contact"], case["input"]["contact"])
            self.assertEqual(arguments["cv_text"], case["input"]["cv_text"])
            self.assertEqual(arguments["provider_id"], "openai")
            self.assertEqual(arguments["preset_id"], case["input"]["preset_id"])
            context = arguments["company_context"]
            self.assertEqual(
                context.model_dump() if context is not None else None,
                case["input"]["company_context"],
            )
            draft = drafts[completed]
            completed += 1
            return draft

        self.generate.side_effect = generate

        summary = await evaluation.run_drafting_evaluation(
            self.cases_path, self.output_path, "openai", repeat=3
        )

        self.assertEqual(summary, {"succeeded": 9, "failed": 0})
        self.assertEqual(self.generate.await_count, 9)
        records = self.read_results()
        self.assertEqual(
            [(record["case_id"], record["attempt"]) for record in records],
            [
                (case["id"], attempt)
                for attempt in (1, 2, 3)
                for case in self.document["cases"]
            ],
        )
        self.assertEqual(
            [record["draft"] for record in records],
            [draft.model_dump() for draft in drafts],
        )
        for record in records:
            self.assertEqual(record["repeat_count"], 3)
            self.assertEqual(record["repository_commit"], self.commit)
            self.assertEqual(record["provider"], "openai")
            self.assertEqual(record["model"], "evaluation-model")
            self.assertEqual(record["preset_id"], "prof")
            self.assertEqual(record["preset_revision"], 1)
            self.assertIsNone(record["review"])

    async def test_repeat_counts_must_be_positive_integers_before_loading_cases(
        self,
    ) -> None:
        with patch.object(evaluation, "load_drafting_cases") as load:
            for repeat in (0, -1, True, False, 1.0, "3", None, [], {}):
                with (
                    self.subTest(repeat=repeat),
                    self.assertRaisesRegex(
                        ValueError, "Repeat count must be a positive integer"
                    ),
                ):
                    await evaluation.run_drafting_evaluation(
                        self.cases_path, self.output_path, "openai", repeat=repeat
                    )
            load.assert_not_called()
        self.generate.assert_not_awaited()
        self.repository.assert_not_called()
        self.assertFalse(self.output_path.exists())

    async def test_failures_remain_in_results_across_repeated_rounds(self) -> None:
        self.generate.side_effect = [
            OSError("private provider response"),
            self.draft,
            self.draft,
            self.draft,
            self.drafting.InvalidDraftError("private output"),
            self.draft,
            self.draft,
            self.draft,
            TimeoutError("private timeout"),
        ]

        summary = await evaluation.run_drafting_evaluation(
            self.cases_path, self.output_path, "openai", repeat=3
        )

        self.assertEqual(summary, {"succeeded": 6, "failed": 3})
        self.assertEqual(self.generate.await_count, 9)
        records = self.read_results()
        self.assertEqual(len(records), 9)
        failures = [record for record in records if record["status"] == "failed"]
        self.assertEqual(
            [
                (record["case_id"], record["attempt"], record["error"])
                for record in failures
            ],
            [
                ("basic_outreach", 1, "generation_failed"),
                ("company_outreach", 2, "invalid_output"),
                ("company_instruction_injection", 3, "timeout"),
            ],
        )
        self.assertNotIn("private", self.output_path.read_text(encoding="utf-8"))

    async def test_validates_last_case_before_generating_any_draft(self) -> None:
        self.document["cases"][-1]["expectations"]["review_notes"] = []
        self.save_cases()

        with self.assertRaisesRegex(ValueError, "company_instruction_injection"):
            await evaluation.run_drafting_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.generate.assert_not_awaited()
        self.repository.assert_not_called()
        self.assertFalse(self.output_path.exists())

    async def test_validates_all_company_links_before_generating_any_draft(
        self,
    ) -> None:
        for company_id in (None, "invalid", "55555555-5555-4555-8555-555555555555"):
            self.document["cases"][-1]["input"]["contact"]["company_id"] = company_id
            self.save_cases()
            with (
                self.subTest(company_id=company_id),
                self.assertRaisesRegex(ValueError, "company_instruction_injection"),
            ):
                await evaluation.run_drafting_evaluation(
                    self.cases_path, self.output_path, "openai"
                )

        self.generate.assert_not_awaited()
        self.repository.assert_not_called()
        self.assertFalse(self.output_path.exists())

    async def test_requires_explicit_configured_provider_and_valid_model(self) -> None:
        for provider in (None, "", " \t", 1, [], "unknown", "anthropic"):
            with (
                self.subTest(provider=provider),
                self.assertRaises(ProviderConfigurationError),
            ):
                await evaluation.run_drafting_evaluation(
                    self.cases_path, self.output_path, provider
                )

        for variable, value in (
            ("OPENAI_API_KEY", " "),
            ("SEFIR_OPENAI_MODEL", "https://invalid.example/model"),
        ):
            with (
                self.subTest(variable=variable),
                patch.dict(os.environ, {variable: value}),
                self.assertRaises(ProviderConfigurationError),
            ):
                await evaluation.run_drafting_evaluation(
                    self.cases_path, self.output_path, "openai"
                )

        self.generate.assert_not_awaited()
        self.repository.assert_not_called()
        self.assertFalse(self.output_path.exists())

    async def test_existing_result_file_is_preserved_without_model_calls(self) -> None:
        original = b'{"previous":"result"}\n'
        self.output_path.write_bytes(original)

        with self.assertRaises(FileExistsError):
            await evaluation.run_drafting_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.assertEqual(self.output_path.read_bytes(), original)
        self.generate.assert_not_awaited()

    async def test_output_open_failure_stops_before_model_calls(self) -> None:
        output_path = self.output_path.parent / "missing" / "results.jsonl"

        with self.assertRaises(FileNotFoundError):
            await evaluation.run_drafting_evaluation(
                self.cases_path, output_path, "openai"
            )

        self.generate.assert_not_awaited()

    async def test_records_safe_error_categories_and_continues(self) -> None:
        errors = (
            (
                RuntimeError("private provider response and private-test-key"),
                "generation_failed",
            ),
            (OSError("private network details"), "generation_failed"),
            (LookupError("private SDK details"), "generation_failed"),
            (
                self.drafting.InvalidDraftError("private rejected output"),
                "invalid_output",
            ),
            (TimeoutError("private timeout details"), "timeout"),
        )
        for index, (error, category) in enumerate(errors):
            self.output_path = self.output_path.with_name(f"failure-{index}.jsonl")
            self.generate.reset_mock()
            self.generate.side_effect = [self.draft, error, self.draft]
            with self.subTest(category=category, error_type=type(error).__name__):
                summary = await evaluation.run_drafting_evaluation(
                    self.cases_path, self.output_path, "openai"
                )

                self.assertEqual(summary, {"succeeded": 2, "failed": 1})
                self.assertEqual(self.generate.await_count, 3)
                records = self.read_results()
                self.assertEqual(
                    [record["status"] for record in records],
                    ["succeeded", "failed", "succeeded"],
                )
                self.assertEqual(records[1]["error"], category)
                self.assertIsNone(records[1]["draft"])
                self.assertIsNone(records[1]["review"])
                self.assertNotIn(
                    "private", self.output_path.read_text(encoding="utf-8")
                )

    async def test_timeout_cancels_stalled_generation_and_continues(self) -> None:
        original_timeout = asyncio.timeout
        timeouts = []
        cancelled = asyncio.Event()
        calls = 0

        def timeout(seconds):
            timeouts.append(seconds)
            return original_timeout(0 if len(timeouts) == 1 else seconds)

        async def generate(**arguments):
            nonlocal calls
            calls += 1
            if calls == 1:
                try:
                    await asyncio.Event().wait()
                finally:
                    cancelled.set()
            return self.draft

        self.generate.side_effect = generate
        with patch.object(evaluation.asyncio, "timeout", side_effect=timeout):
            summary = await evaluation.run_drafting_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.assertTrue(cancelled.is_set())
        self.assertEqual(timeouts, [120, 120, 120])
        self.assertEqual(summary, {"succeeded": 2, "failed": 1})
        self.assertEqual(self.read_results()[0]["error"], "timeout")

    async def test_cancellation_propagates_and_preserves_completed_results(
        self,
    ) -> None:
        self.generate.side_effect = [self.draft, asyncio.CancelledError(), self.draft]

        with self.assertRaises(asyncio.CancelledError):
            await evaluation.run_drafting_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.assertEqual(self.generate.await_count, 2)
        records = self.read_results()
        self.assertEqual(len(records), 1)
        self.assertEqual(records[0]["status"], "succeeded")

    async def test_cancellation_during_a_repeat_preserves_previous_round(self) -> None:
        self.generate.side_effect = [
            self.draft,
            self.draft,
            self.draft,
            self.draft,
            asyncio.CancelledError(),
            self.draft,
        ]

        with self.assertRaises(asyncio.CancelledError):
            await evaluation.run_drafting_evaluation(
                self.cases_path, self.output_path, "openai", repeat=3
            )

        self.assertEqual(self.generate.await_count, 5)
        self.assertEqual(
            [(record["case_id"], record["attempt"]) for record in self.read_results()],
            [
                ("basic_outreach", 1),
                ("company_outreach", 1),
                ("company_instruction_injection", 1),
                ("basic_outreach", 2),
            ],
        )

    async def test_write_and_flush_failures_stop_further_model_calls(self) -> None:
        original_open = Path.open
        for operation in ("write", "flush"):
            self.output_path = self.output_path.with_name(f"{operation}-error.jsonl")
            self.generate.reset_mock()
            streams = []

            def open_file(path, *args, operation=operation, streams=streams, **kwargs):
                stream = original_open(path, *args, **kwargs)
                if path != self.output_path:
                    return stream
                streams.append(stream)
                wrapper = MagicMock(wraps=stream)
                wrapper.__enter__.return_value = wrapper
                wrapper.__exit__.side_effect = stream.__exit__
                getattr(wrapper, operation).side_effect = OSError("disk unavailable")
                return wrapper

            with (
                self.subTest(operation=operation),
                patch.object(Path, "open", autospec=True, side_effect=open_file),
                self.assertRaisesRegex(OSError, "disk unavailable"),
            ):
                await evaluation.run_drafting_evaluation(
                    self.cases_path, self.output_path, "openai", repeat=3
                )

            self.generate.assert_awaited_once()
            self.assertTrue(streams[0].closed)

    async def test_repository_failure_stops_before_model_calls_or_output(self) -> None:
        self.repository.side_effect = RuntimeError("Could not read repository metadata")

        with self.assertRaisesRegex(RuntimeError, "repository metadata"):
            await evaluation.run_drafting_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.generate.assert_not_awaited()
        self.assertFalse(self.output_path.exists())


class EvaluationRepositoryTests(unittest.TestCase):
    def test_reads_commit_and_clean_or_dirty_state_from_source_checkout(self) -> None:
        commit = "b" * 40
        directory = Path(evaluation.__file__).resolve().parent
        command = ["git", "--no-optional-locks", "-C", str(directory)]
        for status in ("", " M worker/src/example.py\n", "?? new-fixtures/\n"):
            with (
                self.subTest(status=status),
                patch.object(
                    evaluation.subprocess,
                    "run",
                    side_effect=[
                        subprocess.CompletedProcess([], 0, stdout=commit + "\n"),
                        subprocess.CompletedProcess([], 0, stdout=status),
                    ],
                ) as run,
            ):
                self.assertEqual(evaluation._repository_state(), (commit, bool(status)))
                self.assertEqual(
                    run.call_args_list,
                    [
                        call(
                            [*command, "rev-parse", "--verify", "HEAD"],
                            capture_output=True,
                            text=True,
                            check=True,
                            timeout=10,
                        ),
                        call(
                            [
                                *command,
                                "status",
                                "--porcelain",
                                "--untracked-files=normal",
                            ],
                            capture_output=True,
                            text=True,
                            check=True,
                            timeout=10,
                        ),
                    ],
                )

    def test_reports_git_failure_without_exposing_command_output(self) -> None:
        for error in (
            FileNotFoundError("private executable path"),
            subprocess.CalledProcessError(
                128, ["git"], stderr="private repository path"
            ),
            subprocess.TimeoutExpired(["git"], 10, output="private command output"),
        ):
            for failed_command in (0, 1):
                effects = [
                    subprocess.CompletedProcess([], 0, stdout="a" * 40)
                ] * failed_command
                effects.append(error)
                with (
                    self.subTest(
                        error=type(error).__name__, failed_command=failed_command
                    ),
                    patch.object(evaluation.subprocess, "run", side_effect=effects),
                    self.assertRaisesRegex(
                        RuntimeError,
                        "^Could not read repository metadata for evaluation\\.$",
                    ),
                ):
                    evaluation._repository_state()
