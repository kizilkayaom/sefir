import json
import unittest

from pydantic import ValidationError

from sefir_agent.schemas import (
    CompanyResearchSuggestion,
    CompanyResearchSuggestions,
)


class CompanyResearchSuggestionTests(unittest.TestCase):
    def setUp(self) -> None:
        self.finding = {
            "field": "sector",
            "value": "Software",
            "evidence": "We develop software tools.",
        }

    def test_supported_fields_and_whitespace_trimming(self) -> None:
        for field, value in (
            ("sector", "Software"),
            ("product", "Developer tools"),
            ("summary", "Builds developer tools."),
            ("contact_email", "contact@company.example"),
        ):
            with self.subTest(field=field):
                suggestion = CompanyResearchSuggestion.model_validate_json(
                    json.dumps(
                        {
                            "field": field,
                            "value": f" \t{value}\n ",
                            "evidence": " \nWe develop software tools.\t ",
                        }
                    )
                )

                self.assertEqual(
                    suggestion.model_dump(),
                    {
                        "field": field,
                        "value": value,
                        "evidence": "We develop software tools.",
                    },
                )

    def test_text_length_boundaries_use_characters(self) -> None:
        for field, limit in (("value", 1000), ("evidence", 500)):
            for length in (1, limit):
                with self.subTest(field=field, length=length):
                    value = "é" * length
                    suggestion = CompanyResearchSuggestion.model_validate(
                        {**self.finding, field: f" \n{value}\t "}
                    )

                    self.assertEqual(getattr(suggestion, field), value)

            with (
                self.subTest(field=field, length=limit + 1),
                self.assertRaises(ValidationError),
            ):
                CompanyResearchSuggestion.model_validate(
                    {**self.finding, field: "é" * (limit + 1)}
                )

    def test_rejects_blank_and_non_string_text(self) -> None:
        for field in ("value", "evidence"):
            for value in ("", " \n\t ", None, 42, True, b"Software", []):
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaises(ValidationError),
                ):
                    CompanyResearchSuggestion.model_validate(
                        {**self.finding, field: value}
                    )

    def test_rejects_unsupported_fields(self) -> None:
        for field in ("", "name", "Sector", " sector ", None, 42):
            with (
                self.subTest(field=field),
                self.assertRaises(ValidationError),
            ):
                CompanyResearchSuggestion.model_validate(
                    {**self.finding, "field": field}
                )

    def test_rejects_missing_fields(self) -> None:
        for field in self.finding:
            payload = self.finding.copy()
            del payload[field]

            with (
                self.subTest(field=field),
                self.assertRaises(ValidationError),
            ):
                CompanyResearchSuggestion.model_validate(payload)

    def test_rejects_extra_fields(self) -> None:
        for field, value in (
            ("source_url", "https://company.example"),
            ("retrieved_at", "2026-12-06T00:00:00Z"),
            ("confidence", 0.9),
        ):
            with (
                self.subTest(field=field),
                self.assertRaises(ValidationError),
            ):
                CompanyResearchSuggestion.model_validate({**self.finding, field: value})


class CompanyResearchSuggestionsTests(unittest.TestCase):
    def setUp(self) -> None:
        self.finding = {
            "field": "product",
            "value": "Developer tools",
            "evidence": "We build developer tools.",
        }

    def test_accepts_empty_and_bounded_findings(self) -> None:
        for count in (0, 1, 20):
            with self.subTest(count=count):
                payload = {"findings": [self.finding.copy() for _ in range(count)]}
                suggestions = CompanyResearchSuggestions.model_validate_json(
                    json.dumps(payload)
                )

                self.assertEqual(suggestions.model_dump(), payload)
                for finding in suggestions.findings:
                    self.assertIsInstance(finding, CompanyResearchSuggestion)

    def test_rejects_invalid_findings(self) -> None:
        for name, payload in (
            ("missing findings", {}),
            ("null findings", {"findings": None}),
            ("object findings", {"findings": {}}),
            ("string findings", {"findings": "[]"}),
            ("tuple findings", {"findings": (self.finding,)}),
            ("too many findings", {"findings": [self.finding] * 21}),
            ("invalid item", {"findings": [42]}),
            ("missing item fields", {"findings": [{"field": "sector"}]}),
            (
                "invalid nested field",
                {"findings": [{**self.finding, "field": "name"}]},
            ),
            (
                "extra nested field",
                {
                    "findings": [
                        {**self.finding, "source_url": "https://company.example"}
                    ]
                },
            ),
            ("extra response field", {"findings": [], "saved": True}),
        ):
            with (
                self.subTest(name=name),
                self.assertRaises(ValidationError),
            ):
                CompanyResearchSuggestions.model_validate(payload)
