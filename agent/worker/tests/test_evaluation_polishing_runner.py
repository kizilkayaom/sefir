import asyncio
import copy
import importlib
import json
import os
import tempfile
import unittest
from datetime import UTC, datetime
from pathlib import Path
from unittest.mock import AsyncMock, MagicMock, patch

from sefir_agent import evaluation
from sefir_agent.providers import ProviderConfigurationError
from sefir_agent.schemas import PolishedEmail

FIXTURE_PATH = (
    Path(__file__).resolve().parents[1] / "evaluations" / "polishing_cases.json"
)


class PolishingEvaluationTests(unittest.IsolatedAsyncioTestCase):
    @classmethod
    def setUpClass(cls) -> None:
        with patch.dict(
            os.environ,
            {
                "LITELLM_MODE": "PRODUCTION",
                "LITELLM_LOCAL_MODEL_COST_MAP": "True",
                "PYTHON_DOTENV_DISABLED": "1",
            },
            clear=True,
        ):
            cls.polishing = importlib.import_module("sefir_agent.polishing")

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
        self.polished = PolishedEmail(
            subject="An introduction from Alex",
            body="Hi Jordan,\n\nA fictional introduction from İstanbul.\n\nAlex",
        )
        self.generate = self.enterContext(
            patch.object(self.polishing, "polish_email", new_callable=AsyncMock)
        )
        self.generate.return_value = self.polished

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
        self.document["cases"][0]["input"]["draft"]["body"] = (
            "\nHello Jordan Example.\r\nA fictional résumé from İstanbul.\n\t"
        )
        self.document["cases"][1]["input"]["preset_id"] = "formal"
        self.save_cases()
        original = self.cases_path.read_bytes()
        suggestions = []
        completed = 0

        def repository_state():
            self.assertFalse(self.output_path.exists())
            return self.commit, True

        async def generate(**arguments):
            nonlocal completed
            self.assertEqual(len(self.read_results()), completed)
            inputs = self.document["cases"][completed]["input"]
            self.assertEqual(set(arguments), {"draft", "provider_id", "preset_id"})
            self.assertIsInstance(arguments["draft"], PolishedEmail)
            self.assertEqual(
                arguments["draft"], PolishedEmail.model_validate(inputs["draft"])
            )
            self.assertEqual(arguments["provider_id"], "openai")
            self.assertEqual(arguments["preset_id"], inputs["preset_id"])
            suggestion = arguments["draft"].model_copy(
                update={"subject": f"Polished subject {completed + 1}"}
            )
            await asyncio.sleep(0)
            suggestions.append(suggestion)
            completed += 1
            return suggestion

        self.repository.side_effect = repository_state
        self.generate.side_effect = generate
        started = datetime.now(UTC)
        summary = await evaluation.run_polishing_evaluation(
            self.cases_path, self.output_path, "openai"
        )
        finished = datetime.now(UTC)

        self.assertEqual(summary, {"succeeded": 3, "failed": 0})
        self.assertEqual(completed, 3)
        self.generate.assert_awaited()
        self.assertEqual(self.generate.await_count, 3)
        self.repository.assert_called_once_with()
        for case, suggestion, record in zip(
            self.document["cases"], suggestions, self.read_results(), strict=True
        ):
            self.assertEqual(record["task"], "polishing")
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
            self.assertEqual(record["original_draft"], case["input"]["draft"])
            self.assertEqual(record["polished_draft"], suggestion.model_dump())
            self.assertEqual(record["status"], "succeeded")
            self.assertIsNone(record["error"])
            self.assertIsNone(record["review"])
        encoded = self.output_path.read_text(encoding="utf-8")
        self.assertIn("İstanbul", encoded)
        self.assertTrue(encoded.endswith("\n"))
        self.assertNotIn("private-test-key", encoded)
        self.assertEqual(self.cases_path.read_bytes(), original)

    async def test_repeats_every_case_with_fresh_originals_and_numbered_results(
        self,
    ) -> None:
        original = self.cases_path.read_bytes()
        received = []
        suggestions = []

        async def generate(**arguments):
            index = len(received)
            self.assertEqual(len(self.read_results()), index)
            case = self.document["cases"][index % 3]
            draft = arguments["draft"]
            self.assertEqual(
                draft, PolishedEmail.model_validate(case["input"]["draft"])
            )
            self.assertEqual(arguments["provider_id"], "openai")
            self.assertEqual(arguments["preset_id"], case["input"]["preset_id"])
            for previous in received:
                self.assertIsNot(draft, previous)
            received.append(draft)
            suggestion = draft.model_copy(
                update={"subject": f"Polished subject {index + 1}"}
            )
            suggestions.append(suggestion)
            draft.subject = "Mutated subject"
            draft.body = "Mutated body"
            draft.body_html = "<p>Mutated HTML</p>"
            return suggestion

        self.generate.side_effect = generate

        summary = await evaluation.run_polishing_evaluation(
            self.cases_path, self.output_path, "openai", repeat=3
        )

        self.assertEqual(summary, {"succeeded": 9, "failed": 0})
        self.assertEqual(self.generate.await_count, 9)
        self.repository.assert_called_once_with()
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
            [record["polished_draft"] for record in records],
            [suggestion.model_dump() for suggestion in suggestions],
        )
        for index, record in enumerate(records):
            self.assertEqual(record["task"], "polishing")
            self.assertEqual(record["repeat_count"], 3)
            self.assertEqual(
                record["original_draft"],
                self.document["cases"][index % 3]["input"]["draft"],
            )
            self.assertEqual(record["repository_commit"], self.commit)
            self.assertIs(record["working_tree_dirty"], False)
            self.assertEqual(record["provider"], "openai")
            self.assertEqual(record["model"], "evaluation-model")
            self.assertEqual(record["preset_id"], "prof")
            self.assertEqual(record["preset_revision"], 1)
            self.assertEqual(record["status"], "succeeded")
            self.assertIsNone(record["error"])
            self.assertIsNone(record["review"])
        self.assertEqual(self.cases_path.read_bytes(), original)

    async def test_repeat_counts_must_be_positive_integers_before_loading_cases(
        self,
    ) -> None:
        with patch.object(evaluation, "load_polishing_cases") as load:
            for repeat in (0, -1, True, False, 1.0, "3", None, [], {}):
                with (
                    self.subTest(repeat=repeat),
                    self.assertRaisesRegex(
                        ValueError, "Repeat count must be a positive integer"
                    ),
                ):
                    await evaluation.run_polishing_evaluation(
                        self.cases_path, self.output_path, "openai", repeat=repeat
                    )
            load.assert_not_called()
        self.generate.assert_not_awaited()
        self.repository.assert_not_called()
        self.assertFalse(self.output_path.exists())

    async def test_failures_remain_in_results_across_repeated_rounds(self) -> None:
        self.generate.side_effect = [
            OSError("private provider response"),
            self.polished,
            self.polished,
            self.polished,
            self.polishing.InvalidPolishError("private output"),
            self.polished,
            self.polished,
            self.polished,
            TimeoutError("private timeout"),
        ]

        summary = await evaluation.run_polishing_evaluation(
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
                ("facts_numbers_dates", 1, "generation_failed"),
                ("negation_and_uncertainty", 2, "invalid_output"),
                ("html_links", 3, "timeout"),
            ],
        )
        for index, record in enumerate(records):
            self.assertEqual(
                record["original_draft"],
                self.document["cases"][index % 3]["input"]["draft"],
            )
            self.assertEqual(record["repeat_count"], 3)
            self.assertIsNone(record["review"])
            if record["status"] == "failed":
                self.assertIsNone(record["polished_draft"])
            else:
                self.assertEqual(record["polished_draft"], self.polished.model_dump())
                self.assertIsNone(record["error"])
        self.assertNotIn("private", self.output_path.read_text(encoding="utf-8"))

    async def test_validates_last_case_before_generating_any_suggestion(self) -> None:
        original = copy.deepcopy(self.document)
        for fields, value in (
            (("input", "draft", "body"), " \t\n"),
            (("input", "draft", "body_html"), "<p>Unclosed paragraph"),
            (("input", "preset_id"), "unknown"),
            (("expectations", "review_notes"), []),
        ):
            self.document = copy.deepcopy(original)
            target = self.document["cases"][-1]
            for field in fields[:-1]:
                target = target[field]
            target[fields[-1]] = value
            self.save_cases()
            with (
                self.subTest(fields=fields),
                self.assertRaisesRegex(ValueError, r"Case 3 \('html_links'\)"),
            ):
                await evaluation.run_polishing_evaluation(
                    self.cases_path, self.output_path, "openai"
                )

            self.generate.assert_not_awaited()
            self.repository.assert_not_called()
            self.assertFalse(self.output_path.exists())

    async def test_requires_explicit_configured_provider_and_valid_model(self) -> None:
        for provider in (None, "", " \t", 1, True, [], {}, "unknown", "anthropic"):
            with (
                self.subTest(provider=provider),
                self.assertRaises(ProviderConfigurationError),
            ):
                await evaluation.run_polishing_evaluation(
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
                await evaluation.run_polishing_evaluation(
                    self.cases_path, self.output_path, "openai"
                )

        self.generate.assert_not_awaited()
        self.repository.assert_not_called()
        self.assertFalse(self.output_path.exists())

    async def test_existing_result_file_is_preserved_without_model_calls(self) -> None:
        original = b'{"previous":"result"}\n'
        self.output_path.write_bytes(original)

        with self.assertRaises(FileExistsError):
            await evaluation.run_polishing_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.assertEqual(self.output_path.read_bytes(), original)
        self.generate.assert_not_awaited()

    async def test_output_open_failure_stops_before_model_calls(self) -> None:
        output_path = self.output_path.parent / "missing" / "results.jsonl"

        with self.assertRaises(FileNotFoundError):
            await evaluation.run_polishing_evaluation(
                self.cases_path, output_path, "openai"
            )

        self.generate.assert_not_awaited()
        self.assertFalse(output_path.exists())

    async def test_records_safe_error_categories_and_continues(self) -> None:
        errors = (
            (
                RuntimeError("private provider response and private-test-key"),
                "generation_failed",
            ),
            (OSError("private network details"), "generation_failed"),
            (LookupError("private SDK details"), "generation_failed"),
            (
                self.polishing.InvalidPolishError("private rejected output"),
                "invalid_output",
            ),
            (TimeoutError("private timeout details"), "timeout"),
        )
        for index, (error, category) in enumerate(errors):
            self.output_path = self.output_path.with_name(f"failure-{index}.jsonl")
            self.generate.reset_mock()
            self.generate.side_effect = [self.polished, error, self.polished]
            with self.subTest(category=category, error_type=type(error).__name__):
                summary = await evaluation.run_polishing_evaluation(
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
                self.assertIsNone(records[1]["polished_draft"])
                self.assertIsNone(records[1]["review"])
                self.assertEqual(
                    records[1]["original_draft"],
                    self.document["cases"][1]["input"]["draft"],
                )
                for record in (records[0], records[2]):
                    self.assertEqual(
                        record["polished_draft"], self.polished.model_dump()
                    )
                    self.assertIsNone(record["error"])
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
            return self.polished

        self.generate.side_effect = generate
        with patch.object(evaluation.asyncio, "timeout", side_effect=timeout):
            summary = await evaluation.run_polishing_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.assertTrue(cancelled.is_set())
        self.assertEqual(timeouts, [120, 120, 120])
        self.assertEqual(summary, {"succeeded": 2, "failed": 1})
        self.assertEqual(self.generate.await_count, 3)
        records = self.read_results()
        self.assertEqual(records[0]["error"], "timeout")
        self.assertIsNone(records[0]["polished_draft"])
        self.assertEqual(
            [record["status"] for record in records],
            ["failed", "succeeded", "succeeded"],
        )

    async def test_cancellation_propagates_and_preserves_completed_results(
        self,
    ) -> None:
        self.generate.side_effect = [
            self.polished,
            asyncio.CancelledError(),
            self.polished,
        ]

        with self.assertRaises(asyncio.CancelledError):
            await evaluation.run_polishing_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.assertEqual(self.generate.await_count, 2)
        records = self.read_results()
        self.assertEqual(len(records), 1)
        self.assertEqual(records[0]["case_id"], "facts_numbers_dates")
        self.assertEqual(records[0]["status"], "succeeded")
        self.assertEqual(records[0]["polished_draft"], self.polished.model_dump())

    async def test_cancellation_during_a_repeat_preserves_previous_round(self) -> None:
        self.generate.side_effect = [
            self.polished,
            self.polished,
            self.polished,
            self.polished,
            asyncio.CancelledError(),
            self.polished,
        ]

        with self.assertRaises(asyncio.CancelledError):
            await evaluation.run_polishing_evaluation(
                self.cases_path, self.output_path, "openai", repeat=3
            )

        self.assertEqual(self.generate.await_count, 5)
        records = self.read_results()
        self.assertEqual(
            [(record["case_id"], record["attempt"]) for record in records],
            [
                ("facts_numbers_dates", 1),
                ("negation_and_uncertainty", 1),
                ("html_links", 1),
                ("facts_numbers_dates", 2),
            ],
        )
        for record in records:
            self.assertEqual(record["repeat_count"], 3)
            self.assertEqual(record["status"], "succeeded")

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
                await evaluation.run_polishing_evaluation(
                    self.cases_path, self.output_path, "openai", repeat=3
                )

            self.generate.assert_awaited_once()
            self.assertEqual(len(streams), 1)
            self.assertTrue(streams[0].closed)

    async def test_repository_failure_stops_before_model_calls_or_output(self) -> None:
        self.repository.side_effect = RuntimeError("Could not read repository metadata")

        with self.assertRaisesRegex(RuntimeError, "repository metadata"):
            await evaluation.run_polishing_evaluation(
                self.cases_path, self.output_path, "openai"
            )

        self.generate.assert_not_awaited()
        self.assertFalse(self.output_path.exists())
