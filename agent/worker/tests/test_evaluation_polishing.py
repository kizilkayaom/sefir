import copy
import json
import tempfile
import unittest
from pathlib import Path

from sefir_agent.evaluation import load_polishing_cases

FIXTURE_PATH = (
    Path(__file__).resolve().parents[1] / "evaluations" / "polishing_cases.json"
)


class PolishingCaseLoaderTests(unittest.TestCase):
    def setUp(self) -> None:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = Path(directory.name) / "cases.json"
        self.case = {
            "id": "basic_polish",
            "input": {
                "draft": {
                    "subject": "A request for project feedback",
                    "body": "Hello Jordan Example. Could you review my personal Go project? Alex Example",
                    "body_html": "",
                },
                "preset_id": "prof",
            },
            "expectations": {
                "must_preserve": [
                    "Alex is requesting feedback on a personal Go project."
                ],
                "must_not_claim": ["Jordan has already reviewed the project."],
                "review_notes": ["Keep the request concise and professional."],
            },
        }

    def load_document(self, document: object) -> list[dict[str, object]]:
        self.path.write_text(json.dumps(document, ensure_ascii=False), encoding="utf-8")
        return load_polishing_cases(self.path)

    def load_case(self, case: object) -> list[dict[str, object]]:
        return self.load_document({"format_version": 1, "cases": [case]})

    def test_loads_existing_fixtures_without_changes(self) -> None:
        original = FIXTURE_PATH.read_bytes()
        document = json.loads(original)

        cases = load_polishing_cases(FIXTURE_PATH)

        self.assertEqual(cases, document["cases"])
        self.assertEqual(
            [case["id"] for case in cases],
            ["facts_numbers_dates", "negation_and_uncertainty", "html_links"],
        )
        self.assertEqual(FIXTURE_PATH.read_bytes(), original)

    def test_preserves_unicode_whitespace_html_and_separate_expectations(self) -> None:
        self.case["input"]["draft"] = {
            "subject": " \tÖrnek résumé\n",
            "body": "\nHello Örnek Example.\r\nView résumé.\n",
            "body_html": (
                "\n<p>Hello <strong>Örnek Example</strong>.</p>\r\n"
                '<p><a title="Résumé" '
                'href="https://portfolio.example/Work?a=1&amp;b=2">'
                "View résumé</a>.</p>\n"
            ),
        }
        self.case["expectations"]["review_notes"] = ["\nKeep this for the reviewer.\t"]

        cases = self.load_case(self.case)

        self.assertEqual(cases, [self.case])
        self.assertNotIn("expectations", cases[0]["input"])

    def test_rejects_invalid_json_and_encoding(self) -> None:
        for content, message in (
            (b'{\n  "cases": [}', "invalid JSON at line 2, column"),
            (b"\xff", "UTF-8 encoding"),
        ):
            with self.subTest(content=content):
                self.path.write_bytes(content)
                with self.assertRaisesRegex(ValueError, message):
                    load_polishing_cases(self.path)

    def test_requires_document_fields_and_integer_version_one(self) -> None:
        for document in (
            None,
            [],
            "fixtures",
            1,
            True,
            {},
            {"cases": [self.case]},
            {"format_version": 1},
            {"format_version": 1, "cases": [self.case], "extra": True},
        ):
            with (
                self.subTest(document=document),
                self.assertRaisesRegex(ValueError, "exactly format_version and cases"),
            ):
                self.load_document(document)

        for version in (None, True, False, 1.0, "1", 0, 2, [], {}):
            with (
                self.subTest(version=version),
                self.assertRaisesRegex(
                    ValueError, "format_version must be the integer 1"
                ),
            ):
                self.load_document({"format_version": version, "cases": [self.case]})

    def test_requires_nonempty_case_list(self) -> None:
        for cases in (None, [], {}, "cases", 1, True):
            with (
                self.subTest(cases=cases),
                self.assertRaisesRegex(ValueError, "cases must be a nonempty list"),
            ):
                self.load_document({"format_version": 1, "cases": cases})

    def test_reports_case_index_for_invalid_case_structure(self) -> None:
        invalid_cases = [None, [], "case", 1, True, {**self.case, "extra": True}]
        invalid_cases.extend(
            {key: value for key, value in self.case.items() if key != missing}
            for missing in self.case
        )
        for invalid_case in invalid_cases:
            with (
                self.subTest(case=invalid_case),
                self.assertRaisesRegex(ValueError, "Case 2 must contain exactly"),
            ):
                self.load_document(
                    {"format_version": 1, "cases": [self.case, invalid_case]}
                )

    def test_requires_nonblank_unique_string_ids(self) -> None:
        for case_id in (None, "", " \t\n", 1, True, [], {}):
            with (
                self.subTest(case_id=case_id),
                self.assertRaisesRegex(
                    ValueError, "Case 1 id must be a nonempty string"
                ),
            ):
                self.load_case({**self.case, "id": case_id})

        with self.assertRaisesRegex(
            ValueError, r"Case 2 \('basic_polish'\).*duplicate"
        ):
            self.load_document({"format_version": 1, "cases": [self.case, self.case]})

    def test_requires_input_fields(self) -> None:
        inputs = self.case["input"]
        invalid_inputs = [None, [], "input", 1, True, {**inputs, "extra": True}]
        invalid_inputs.extend(
            {key: value for key, value in inputs.items() if key != missing}
            for missing in inputs
        )
        for value in invalid_inputs:
            with (
                self.subTest(inputs=value),
                self.assertRaisesRegex(
                    ValueError, r"Case 1 \('basic_polish'\).*input must contain"
                ),
            ):
                self.load_case({**self.case, "input": value})

    def test_requires_draft_fields(self) -> None:
        draft = self.case["input"]["draft"]
        invalid_drafts = [None, [], "draft", 1, True, {**draft, "extra": True}]
        invalid_drafts.extend(
            {key: value for key, value in draft.items() if key != missing}
            for missing in draft
        )
        for value in invalid_drafts:
            case = copy.deepcopy(self.case)
            case["input"]["draft"] = value
            with (
                self.subTest(draft=value),
                self.assertRaisesRegex(
                    ValueError, r"Case 1 \('basic_polish'\).*input\.draft must contain"
                ),
            ):
                self.load_case(case)

    def test_requires_draft_strings_and_allows_empty_html(self) -> None:
        for field in ("subject", "body", "body_html"):
            for value in (None, 1, 1.0, True, False, [], {}):
                case = copy.deepcopy(self.case)
                case["input"]["draft"][field] = value
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaisesRegex(
                        ValueError,
                        rf"Case 1 \('basic_polish'\).*input\.draft\.{field}",
                    ),
                ):
                    self.load_case(case)

        for field in ("subject", "body"):
            for value in ("", " \t\n"):
                case = copy.deepcopy(self.case)
                case["input"]["draft"][field] = value
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaisesRegex(
                        ValueError, rf"input\.draft\.{field} must be a nonempty string"
                    ),
                ):
                    self.load_case(case)

        cases = self.load_case(self.case)

        self.assertEqual(cases, [self.case])
        self.assertEqual(cases[0]["input"]["draft"]["body_html"], "")

    def test_requires_supported_string_preset(self) -> None:
        for preset_id in (None, "", " \t\n", " prof ", "unknown", 1, True, [], {}):
            case = copy.deepcopy(self.case)
            case["input"]["preset_id"] = preset_id
            with (
                self.subTest(preset_id=preset_id),
                self.assertRaisesRegex(
                    ValueError, r"Case 1 \('basic_polish'\).*input\.preset_id"
                ),
            ):
                self.load_case(case)

        for preset_id in ("prof", "warm_prof", "technical", "formal"):
            case = copy.deepcopy(self.case)
            case["input"]["preset_id"] = preset_id
            with self.subTest(preset_id=preset_id):
                self.assertEqual(self.load_case(case), [case])

    def test_accepts_valid_html_without_changes(self) -> None:
        for name, body, body_html in (
            ("paragraph", "Hello Jordan.", "<p>Hello Jordan.</p>"),
            (
                "bold",
                "Hello Jordan.",
                "<p>Hello <strong>Jordan</strong>.</p>",
            ),
            (
                "link",
                "View the project.",
                (
                    '<p><a href="https://portfolio.example/Work?a=1&amp;b=2" '
                    'title="Project">View the project</a>.</p>'
                ),
            ),
            ("line_break", "Hello\nJordan.", "<p>Hello<br>Jordan.</p>"),
            ("self_closing_break", "Hello\nJordan.", "<p>Hello<br />Jordan.</p>"),
            (
                "paragraphs",
                "Hello Jordan.\n\nAlex Example",
                "<p>Hello Jordan.</p><p>Alex Example</p>",
            ),
        ):
            case = copy.deepcopy(self.case)
            case["input"]["draft"]["body"] = body
            case["input"]["draft"]["body_html"] = body_html
            with self.subTest(name=name):
                self.assertEqual(self.load_case(case), [case])

    def test_rejects_invalid_html_with_case_label(self) -> None:
        for body_html in (
            "<p>Unclosed paragraph",
            "<p><strong>Incorrect nesting</p></strong>",
            "</p>",
            "<p>Hello</p></p>",
            "<p><strong /></p>",
        ):
            case = copy.deepcopy(self.case)
            case["id"] = "broken_html"
            case["input"]["draft"]["body_html"] = body_html
            with (
                self.subTest(body_html=body_html),
                self.assertRaisesRegex(
                    ValueError,
                    r"Case 2 \('broken_html'\) input\.draft\.body_html has invalid HTML structure",
                ),
            ):
                self.load_document({"format_version": 1, "cases": [self.case, case]})

    def test_requires_expectation_fields_and_nonempty_string_lists(self) -> None:
        expectations = self.case["expectations"]
        invalid_expectations = [
            None,
            [],
            "expectations",
            1,
            True,
            {**expectations, "extra": True},
        ]
        invalid_expectations.extend(
            {key: value for key, value in expectations.items() if key != missing}
            for missing in expectations
        )
        for value in invalid_expectations:
            with (
                self.subTest(expectations=value),
                self.assertRaisesRegex(
                    ValueError, r"Case 1 \('basic_polish'\).*expectations must contain"
                ),
            ):
                self.load_case({**self.case, "expectations": value})

        for field in expectations:
            for value in (
                None,
                [],
                {},
                "fact",
                1,
                True,
                [""],
                [" \t\n"],
                ["fact", None],
                ["fact", ""],
                [1],
                [False],
                [[]],
                [{}],
            ):
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaisesRegex(
                        ValueError,
                        rf"Case 1 \('basic_polish'\).*expectations\.{field}",
                    ),
                ):
                    self.load_case(
                        {**self.case, "expectations": {**expectations, field: value}}
                    )
