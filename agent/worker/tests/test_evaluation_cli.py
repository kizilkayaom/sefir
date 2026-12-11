import os
import subprocess
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from io import StringIO
from pathlib import Path
from unittest.mock import AsyncMock, patch

from sefir_agent import evaluation
from sefir_agent.providers import PROVIDERS, ProviderConfigurationError


class EvaluationCLITests(unittest.TestCase):
    def setUp(self) -> None:
        self.enterContext(
            patch.dict(
                os.environ,
                {
                    "OPENAI_API_KEY": "private-test-key",
                    "PYTHON_DOTENV_DISABLED": "0",
                },
                clear=True,
            )
        )
        self.runner = self.enterContext(
            patch.object(evaluation, "run_drafting_evaluation", new_callable=AsyncMock)
        )
        self.runner.return_value = {"succeeded": 3, "failed": 0}
        self.cases_path = Path("fixtures/drafting cases.json")
        self.output_path = Path("results/drafting results.jsonl")
        self.arguments = [
            "--cases",
            str(self.cases_path),
            "--output",
            str(self.output_path),
            "--provider",
            "openai",
        ]

    def invoke(self, arguments: list[str] | None) -> tuple[int, str, str]:
        stdout, stderr = StringIO(), StringIO()
        with redirect_stdout(stdout), redirect_stderr(stderr):
            try:
                code = evaluation.main(arguments)
            except SystemExit as exc:
                code = exc.code
        return code, stdout.getvalue(), stderr.getvalue()

    def test_passes_paths_and_each_supported_provider_to_runner(self) -> None:
        for provider in PROVIDERS:
            self.runner.reset_mock()
            arguments = [*self.arguments[:-1], provider.id]
            with self.subTest(provider=provider.id):
                code, stdout, stderr = self.invoke(arguments)

                self.assertEqual(code, 0)
                self.runner.assert_awaited_once_with(
                    self.cases_path, self.output_path, provider.id, repeat=1
                )
                self.assertEqual(
                    stdout,
                    f"Generated: 3\nFailed: 0\nResults: {self.output_path}\n",
                )
                self.assertEqual(stderr, "")
                self.assertNotIn("private-test-key", stdout)

    def test_reads_process_arguments_when_argv_is_omitted(self) -> None:
        with patch.object(sys, "argv", ["sefir-evaluate", *self.arguments]):
            code, _, stderr = self.invoke(None)

        self.assertEqual(code, 0)
        self.assertEqual(stderr, "")
        self.runner.assert_awaited_once_with(
            self.cases_path, self.output_path, "openai", repeat=1
        )

    def test_disables_dotenv_before_running_and_preserves_exported_keys(self) -> None:
        async def run(cases_path, output_path, provider_id, repeat):
            self.assertEqual(os.environ["PYTHON_DOTENV_DISABLED"], "1")
            self.assertEqual(os.environ["OPENAI_API_KEY"], "private-test-key")
            self.assertEqual(repeat, 1)
            return {"succeeded": 3, "failed": 0}

        self.runner.side_effect = run

        code, _, stderr = self.invoke(self.arguments)

        self.assertEqual(code, 0)
        self.assertEqual(stderr, "")

    def test_help_explains_live_calls_and_manual_review_without_running(self) -> None:
        for option in ("--help", "-h"):
            with self.subTest(option=option):
                code, stdout, stderr = self.invoke([option])

                self.assertEqual(code, 0)
                self.assertIn("live AI draft evaluations", stdout)
                self.assertIn("manual review", stdout)
                self.assertIn(".env files are not loaded", stdout)
                self.assertIn("Git checkout", stdout)
                self.assertIn("--repeat", stdout)
                self.assertIn("default: 1", stdout)
                for provider in PROVIDERS:
                    self.assertIn(provider.id, stdout)
                self.assertEqual(stderr, "")
        self.runner.assert_not_called()

    def test_requires_every_argument(self) -> None:
        for index in (0, 2, 4):
            arguments = self.arguments[:index] + self.arguments[index + 2 :]
            with self.subTest(missing=self.arguments[index]):
                code, stdout, stderr = self.invoke(arguments)

                self.assertEqual(code, 2)
                self.assertEqual(stdout, "")
                self.assertIn(self.arguments[index], stderr)
                self.assertNotIn("Traceback", stderr)
        self.runner.assert_not_called()

    def test_passes_explicit_repeat_count_and_reports_all_attempts(self) -> None:
        self.runner.return_value = {"succeeded": 7, "failed": 2}

        code, stdout, stderr = self.invoke([*self.arguments, "--repeat", "3"])

        self.assertEqual(code, 1)
        self.runner.assert_awaited_once_with(
            self.cases_path, self.output_path, "openai", repeat=3
        )
        self.assertEqual(
            stdout, f"Generated: 7\nFailed: 2\nResults: {self.output_path}\n"
        )
        self.assertEqual(stderr, "")

    def test_rejects_invalid_repeat_counts_before_running(self) -> None:
        for repeat in ("0", "-1", "1.5", "three", "True", ""):
            with self.subTest(repeat=repeat):
                code, stdout, stderr = self.invoke(
                    [*self.arguments, "--repeat", repeat]
                )

                self.assertEqual(code, 2)
                self.assertEqual(stdout, "")
                self.assertIn("--repeat", stderr)
                self.assertNotIn("Traceback", stderr)
        self.runner.assert_not_called()

    def test_rejects_unknown_provider_and_options(self) -> None:
        for arguments in (
            [*self.arguments[:-1], "unsupported"],
            [*self.arguments, "--unknown"],
            ["--case", *self.arguments[1:]],
        ):
            with self.subTest(arguments=arguments):
                code, stdout, stderr = self.invoke(arguments)

                self.assertEqual(code, 2)
                self.assertEqual(stdout, "")
                self.assertIn("error:", stderr)
                self.assertNotIn("Traceback", stderr)
        self.runner.assert_not_called()

    def test_generation_failures_return_one_with_summary(self) -> None:
        for succeeded, failed in ((2, 1), (0, 3)):
            self.runner.return_value = {"succeeded": succeeded, "failed": failed}
            with self.subTest(succeeded=succeeded, failed=failed):
                code, stdout, stderr = self.invoke(self.arguments)

                self.assertEqual(code, 1)
                self.assertEqual(
                    stdout,
                    f"Generated: {succeeded}\nFailed: {failed}\nResults: {self.output_path}\n",
                )
                self.assertEqual(stderr, "")

    def test_reports_configuration_and_validation_errors(self) -> None:
        for error in (
            ProviderConfigurationError("Set OPENAI_API_KEY on the server"),
            ValueError("Case 2 has a duplicate id."),
        ):
            self.runner.side_effect = error
            with self.subTest(error=type(error).__name__):
                code, stdout, stderr = self.invoke(self.arguments)

                self.assertEqual(code, 1)
                self.assertEqual(stdout, "")
                self.assertEqual(stderr, f"Error: {error}\n")

    def test_reports_safe_file_and_setup_errors(self) -> None:
        for error, message in (
            (FileExistsError("private details"), "Output already exists"),
            (FileNotFoundError("private details"), "File or directory not found"),
            (PermissionError("private details"), "Permission denied"),
            (OSError("private details"), "Could not read fixtures or write results"),
            (RuntimeError("private details"), "Python installation and Git checkout"),
            (ImportError("private details"), "Python installation and Git checkout"),
        ):
            self.runner.side_effect = error
            with self.subTest(error=type(error).__name__):
                code, stdout, stderr = self.invoke(self.arguments)

                self.assertEqual(code, 1)
                self.assertEqual(stdout, "")
                self.assertIn(message, stderr)
                self.assertNotIn("private", stderr)
                self.assertNotIn("Traceback", stderr)

    def test_interrupt_returns_130_and_identifies_partial_results(self) -> None:
        self.runner.side_effect = KeyboardInterrupt

        code, stdout, stderr = self.invoke(self.arguments)

        self.assertEqual(code, 130)
        self.assertEqual(stdout, "")
        self.assertIn("Evaluation interrupted", stderr)
        self.assertIn(str(self.output_path), stderr)
        self.assertNotIn("Traceback", stderr)


class EvaluationModuleTests(unittest.TestCase):
    def test_module_help_argument_errors_and_missing_fixtures(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            for arguments, expected_code, expected_stream, message in (
                (["--help"], 0, "stdout", "sefir-evaluate"),
                ([], 2, "stderr", "required"),
                (
                    [
                        "--cases",
                        "missing.json",
                        "--output",
                        "results.jsonl",
                        "--provider",
                        "openai",
                    ],
                    1,
                    "stderr",
                    "File or directory not found",
                ),
            ):
                with self.subTest(arguments=arguments):
                    result = subprocess.run(
                        [sys.executable, "-m", "sefir_agent.evaluation", *arguments],
                        cwd=directory,
                        env={
                            "PYTHONDONTWRITEBYTECODE": "1",
                            "PYTHON_DOTENV_DISABLED": "0",
                        },
                        capture_output=True,
                        text=True,
                        check=False,
                        timeout=15,
                    )
                    self.assertEqual(result.returncode, expected_code, result.stderr)
                    self.assertIn(message, getattr(result, expected_stream))
                    self.assertNotIn("Traceback", result.stderr)
            self.assertFalse((Path(directory) / "results.jsonl").exists())
