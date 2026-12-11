import copy
import json
import tempfile
import unittest
from pathlib import Path

from sefir_agent.evaluation import load_drafting_cases

FIXTURE_PATH = (
    Path(__file__).resolve().parents[1] / "evaluations" / "drafting_cases.json"
)


class DraftingCaseLoaderTests(unittest.TestCase):
    def setUp(self) -> None:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = Path(directory.name) / "cases.json"
        self.case = {
            "id": "basic_outreach",
            "input": {
                "contact": {"name": "Jordan Example", "email": "jordan@example.com"},
                "cv_text": "Alex Example built a personal project using Go.",
                "preset_id": "prof",
                "company_context": None,
            },
            "expectations": {
                "allowed_facts": ["Alex built a personal project using Go."],
                "must_not_claim": ["Alex has already sent the email."],
                "review_notes": ["Write a concise professional introduction."],
            },
        }

    def load_document(self, document: object) -> list[dict[str, object]]:
        self.path.write_text(json.dumps(document, ensure_ascii=False), encoding="utf-8")
        return load_drafting_cases(self.path)

    def load_case(self, case: object) -> list[dict[str, object]]:
        return self.load_document({"format_version": 1, "cases": [case]})

    def test_loads_existing_fixtures_without_changes(self) -> None:
        original = FIXTURE_PATH.read_bytes()
        document = json.loads(original)

        cases = load_drafting_cases(FIXTURE_PATH)

        self.assertEqual(cases, document["cases"])
        self.assertEqual(
            [case["id"] for case in cases],
            ["basic_outreach", "company_outreach", "company_instruction_injection"],
        )
        self.assertEqual(FIXTURE_PATH.read_bytes(), original)

    def test_preserves_unicode_whitespace_and_separate_expectations(self) -> None:
        self.case["input"]["contact"]["name"] = " Örnek Example \t"
        self.case["input"]["cv_text"] = (
            "\nAlex built tools in İstanbul.\r\n    Go and Python.\n"
        )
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
                    load_drafting_cases(self.path)

    def test_requires_document_fields_and_integer_version_one(self) -> None:
        for document in (
            None,
            [],
            "fixtures",
            1,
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

        for version in (None, True, False, 1.0, "1", 0, 2):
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
            ValueError, r"Case 2 \('basic_outreach'\).*duplicate"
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
                    ValueError, "basic_outreach.*input must contain"
                ),
            ):
                self.load_case({**self.case, "input": value})

    def test_requires_contact_object_and_nonblank_contact_and_cv_text(self) -> None:
        for contact in (None, [], "contact", 1, True):
            case = copy.deepcopy(self.case)
            case["input"]["contact"] = contact
            with (
                self.subTest(contact=contact),
                self.assertRaisesRegex(ValueError, r"basic_outreach.*input\.contact"),
            ):
                self.load_case(case)

        for field in ("name", "email", "cv_text"):
            for value in (None, "", " \t\n", 1, True, [], {}):
                case = copy.deepcopy(self.case)
                target = (
                    case["input"] if field == "cv_text" else case["input"]["contact"]
                )
                target[field] = value
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaisesRegex(ValueError, f"basic_outreach.*{field}"),
                ):
                    self.load_case(case)

        for field in ("name", "email"):
            case = copy.deepcopy(self.case)
            del case["input"]["contact"][field]
            with (
                self.subTest(missing=field),
                self.assertRaisesRegex(ValueError, f"basic_outreach.*{field}"),
            ):
                self.load_case(case)

    def test_requires_supported_string_preset(self) -> None:
        for preset_id in (None, "", " prof ", "unknown", 1, True, [], {}):
            case = copy.deepcopy(self.case)
            case["input"]["preset_id"] = preset_id
            with (
                self.subTest(preset_id=preset_id),
                self.assertRaisesRegex(ValueError, "basic_outreach.*preset_id"),
            ):
                self.load_case(case)

        for preset_id in ("prof", "warm_prof", "technical", "formal"):
            case = copy.deepcopy(self.case)
            case["input"]["preset_id"] = preset_id
            with self.subTest(preset_id=preset_id):
                self.assertEqual(self.load_case(case), [case])

    def test_validates_company_context_with_case_label(self) -> None:
        company_case = json.loads(FIXTURE_PATH.read_text(encoding="utf-8"))["cases"][1]
        invalid_company = copy.deepcopy(company_case["input"]["company_context"])
        invalid_company["findings"][0]["company_id"] = (
            "55555555-5555-4555-8555-555555555555"
        )

        for context in ({}, [], "company", 1, True, invalid_company):
            case = copy.deepcopy(company_case)
            case["input"]["company_context"] = context
            with (
                self.subTest(context=context),
                self.assertRaisesRegex(ValueError, "company_outreach.*company_context"),
            ):
                self.load_case(case)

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
                    ValueError, "basic_outreach.*expectations must contain"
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
                [1],
            ):
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaisesRegex(
                        ValueError, f"basic_outreach.*expectations.{field}"
                    ),
                ):
                    self.load_case(
                        {**self.case, "expectations": {**expectations, field: value}}
                    )
