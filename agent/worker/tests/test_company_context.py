import copy
import json
import unittest

from pydantic import ValidationError

from sefir_agent.company_context import (
    CompanyDraftContext,
    SavedCompanyFinding,
    parse_company_context,
)


class CompanyDraftContextTests(unittest.TestCase):
    def setUp(self) -> None:
        self.finding = {
            "finding_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
            "company_id": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
            "field": "product",
            "value": " \tÖrnek developer tools\n ",
            "source_url": "https://company.example/products?lang=tr#tools",
            "evidence": "\nWe build Örnek developer tools.\r\n    Preserve indentation.\n",
            "retrieved_at": "2026-12-07T09:30:00.123456789Z",
            "created_at": "2026-12-07T12:35:00.987654321+03:00",
        }
        self.context = {
            "company_id": self.finding["company_id"],
            "name": " Örnek Company ",
            "website_url": "https://company.example/about?lang=tr#team",
            "sector": " Developer tools ",
            "summary": "\nBuilds tools for developers in İstanbul.\r\n",
            "findings": [self.finding],
        }

    def test_none_means_no_company_context(self) -> None:
        self.assertIsNone(parse_company_context(None))

    def test_preserves_all_fields_without_changing_input(self) -> None:
        original = copy.deepcopy(self.context)

        parsed = parse_company_context(self.context)

        self.assertIsInstance(parsed, CompanyDraftContext)
        self.assertIsInstance(parsed.findings[0], SavedCompanyFinding)
        self.assertEqual(parsed.model_dump(), original)
        self.assertEqual(json.loads(parsed.model_dump_json()), original)
        self.assertEqual(self.context, original)

    def test_accepts_nullable_company_fields(self) -> None:
        payload = {
            **self.context,
            "website_url": None,
            "sector": None,
            "summary": None,
        }

        self.assertEqual(parse_company_context(payload).model_dump(), payload)

    def test_accepts_empty_optional_company_text(self) -> None:
        payload = {**self.context, "sector": "", "summary": ""}

        self.assertEqual(parse_company_context(payload).model_dump(), payload)

    def test_accepts_bounded_findings_and_preserves_order(self) -> None:
        for count in (0, 1, 20):
            findings = [
                {
                    **self.finding,
                    "finding_id": f"{index:08x}-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
                    "value": f"Product {index}",
                }
                for index in range(count)
            ]
            payload = {**self.context, "findings": findings}

            with self.subTest(count=count):
                self.assertEqual(parse_company_context(payload).model_dump(), payload)

    def test_accepts_supported_finding_fields(self) -> None:
        for field, value in (
            ("sector", "Developer tools"),
            ("product", "Developer platform"),
            ("summary", "Builds tools for developers."),
            ("contact_email", "contact@company.example"),
        ):
            finding = {**self.finding, "field": field, "value": value}
            payload = {**self.context, "findings": [finding]}

            with self.subTest(field=field):
                self.assertEqual(parse_company_context(payload).model_dump(), payload)

    def test_rejects_non_objects(self) -> None:
        for value in ([], "company", 42, True, b"{}"):
            with self.subTest(value=value), self.assertRaises(ValidationError):
                parse_company_context(value)

    def test_requires_exact_company_fields(self) -> None:
        for field in self.context:
            payload = self.context.copy()
            del payload[field]

            with self.subTest(missing=field), self.assertRaises(ValidationError):
                parse_company_context(payload)

        with self.assertRaises(ValidationError):
            parse_company_context({**self.context, "account_id": "other"})

    def test_requires_exact_finding_fields(self) -> None:
        for field in self.finding:
            finding = self.finding.copy()
            del finding[field]

            with self.subTest(missing=field), self.assertRaises(ValidationError):
                parse_company_context({**self.context, "findings": [finding]})

        with self.assertRaises(ValidationError):
            parse_company_context(
                {
                    **self.context,
                    "findings": [{**self.finding, "account_id": "other"}],
                }
            )

    def test_rejects_non_string_company_fields(self) -> None:
        for field in ("company_id", "name", "website_url", "sector", "summary"):
            for value in (42, True, b"text", [], {}):
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaises(ValidationError),
                ):
                    parse_company_context({**self.context, field: value})

        for field in ("company_id", "name"):
            with self.subTest(field=field), self.assertRaises(ValidationError):
                parse_company_context({**self.context, field: None})

    def test_rejects_non_string_finding_fields(self) -> None:
        for field in self.finding:
            for value in (None, 42, True, b"text", [], {}):
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaises(ValidationError),
                ):
                    parse_company_context(
                        {
                            **self.context,
                            "findings": [{**self.finding, field: value}],
                        }
                    )

    def test_rejects_invalid_findings_collections(self) -> None:
        for findings in (
            None,
            {},
            "[]",
            (self.finding,),
            [None],
            [42],
            [self.finding] * 21,
        ):
            with self.subTest(findings=findings), self.assertRaises(ValidationError):
                parse_company_context({**self.context, "findings": findings})

    def test_rejects_blank_required_text(self) -> None:
        for value in ("", " \n\t\r ", "\u2003"):
            with (
                self.subTest(field="name", value=value),
                self.assertRaises(ValidationError),
            ):
                parse_company_context({**self.context, "name": value})

            for field in ("value", "evidence"):
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaises(ValidationError),
                ):
                    parse_company_context(
                        {**self.context, "findings": [{**self.finding, field: value}]}
                    )

    def test_rejects_nul_and_invalid_utf8(self) -> None:
        for suffix in ("\x00", "\ud800", "\udfff"):
            for field in ("company_id", "name", "website_url", "sector", "summary"):
                with (
                    self.subTest(field=field, suffix=repr(suffix)),
                    self.assertRaises(ValidationError),
                ):
                    parse_company_context(
                        {**self.context, field: self.context[field] + suffix}
                    )

            for field in self.finding:
                with (
                    self.subTest(finding_field=field, suffix=repr(suffix)),
                    self.assertRaises(ValidationError),
                ):
                    parse_company_context(
                        {
                            **self.context,
                            "findings": [
                                {**self.finding, field: self.finding[field] + suffix}
                            ],
                        }
                    )

    def test_company_text_character_boundaries(self) -> None:
        for field in ("name", "sector"):
            for length in (1, 200):
                payload = {**self.context, field: "Ö" * length}
                with self.subTest(field=field, length=length):
                    self.assertEqual(
                        parse_company_context(payload).model_dump(), payload
                    )

            with (
                self.subTest(field=field, length=201),
                self.assertRaises(ValidationError),
            ):
                parse_company_context({**self.context, field: "Ö" * 201})

    def test_summary_utf8_byte_boundaries(self) -> None:
        for value in ("x" * 10000, "ğ" * 5000):
            payload = {**self.context, "summary": value}
            with self.subTest(bytes=len(value.encode("utf-8"))):
                self.assertEqual(parse_company_context(payload).model_dump(), payload)

            with self.assertRaises(ValidationError):
                parse_company_context({**payload, "summary": value + "x"})

    def test_finding_text_character_boundaries(self) -> None:
        for field, limit in (("value", 1000), ("evidence", 500)):
            for length in (1, limit):
                finding = {**self.finding, field: "é" * length}
                with self.subTest(field=field, length=length):
                    self.assertEqual(
                        SavedCompanyFinding.model_validate(finding).model_dump(),
                        finding,
                    )

            with (
                self.subTest(field=field, length=limit + 1),
                self.assertRaises(ValidationError),
            ):
                SavedCompanyFinding.model_validate(
                    {**self.finding, field: "é" * (limit + 1)}
                )

    def test_sector_finding_character_boundary(self) -> None:
        finding = {**self.finding, "field": "sector", "value": "é" * 200}
        self.assertEqual(
            SavedCompanyFinding.model_validate(finding).model_dump(), finding
        )

        with self.assertRaises(ValidationError):
            SavedCompanyFinding.model_validate({**finding, "value": "é" * 201})

    def test_rejects_unsupported_finding_fields(self) -> None:
        for field in ("", "name", "Sector", " sector "):
            with self.subTest(field=field), self.assertRaises(ValidationError):
                SavedCompanyFinding.model_validate({**self.finding, "field": field})

    def test_rejects_invalid_uuids(self) -> None:
        for value in ("", "not-a-uuid", "gggggggg-aaaa-4aaa-8aaa-aaaaaaaaaaaa"):
            with self.subTest(company_id=value), self.assertRaises(ValidationError):
                parse_company_context({**self.context, "company_id": value})

            for field in ("finding_id", "company_id"):
                with (
                    self.subTest(field=field, value=value),
                    self.assertRaises(ValidationError),
                ):
                    SavedCompanyFinding.model_validate({**self.finding, field: value})

    def test_rejects_findings_from_another_company(self) -> None:
        payload = {
            **self.context,
            "findings": [
                self.finding,
                {**self.finding, "company_id": "cccccccc-cccc-4ccc-8ccc-cccccccccccc"},
            ],
        }

        with self.assertRaises(ValidationError):
            parse_company_context(payload)

    def test_compares_uuid_values_without_rewriting_strings(self) -> None:
        payload = {**self.context, "company_id": self.context["company_id"].upper()}

        self.assertEqual(parse_company_context(payload).model_dump(), payload)

    def test_preserves_http_and_https_urls(self) -> None:
        for url in (
            "http://company.example/about",
            "https://company.example:443/Örnek?q=a%20b#details",
            "https://[2001:db8::1]/about",
        ):
            with self.subTest(url=url):
                company = parse_company_context({**self.context, "website_url": url})
                finding = SavedCompanyFinding.model_validate(
                    {**self.finding, "source_url": url}
                )
                self.assertEqual(company.website_url, url)
                self.assertEqual(finding.source_url, url)

    def test_rejects_invalid_or_credentialed_urls(self) -> None:
        for url in (
            "",
            "/about",
            "//company.example/about",
            "http:company.example",
            "https:///about",
            "https://",
            "javascript:alert(1)",
            "ftp://company.example",
            "https://user:password@company.example",
            "https://user@company.example",
            "https://@company.example",
            "https://[invalid]/about",
            "https://company.example:invalid/about",
            "https://company.example:65536/about",
            "https://company .example/about",
            "https://company\\.example/about",
            " https://company.example",
            "https://company.example ",
            "https://company.\nexample",
            "https://company.example/\tpath",
            "https://company.example/\x7f",
        ):
            with self.subTest(company_url=url), self.assertRaises(ValidationError):
                parse_company_context({**self.context, "website_url": url})

            with self.subTest(source_url=url), self.assertRaises(ValidationError):
                SavedCompanyFinding.model_validate({**self.finding, "source_url": url})

    def test_url_utf8_byte_boundaries(self) -> None:
        prefix = "https://company.example/"
        remaining = 2048 - len(prefix.encode("utf-8"))
        for suffix in ("x" * remaining, "é" * (remaining // 2) + "x" * (remaining % 2)):
            url = prefix + suffix
            self.assertEqual(len(url.encode("utf-8")), 2048)
            self.assertEqual(
                parse_company_context({**self.context, "website_url": url}).website_url,
                url,
            )
            self.assertEqual(
                SavedCompanyFinding.model_validate(
                    {**self.finding, "source_url": url}
                ).source_url,
                url,
            )

            with self.assertRaises(ValidationError):
                parse_company_context({**self.context, "website_url": url + "x"})

            with self.assertRaises(ValidationError):
                SavedCompanyFinding.model_validate(
                    {**self.finding, "source_url": url + "x"}
                )

    def test_preserves_rfc3339_timestamps(self) -> None:
        for timestamp in (
            "2026-12-07T09:30:00Z",
            "2026-12-07T09:30:00.123456789Z",
            "2026-12-07T12:30:00.123456789+03:00",
            "2026-12-07T04:00:00-05:30",
            "2024-02-29T00:00:00+00:00",
            "2026-12-07t09:30:00z",
        ):
            finding = {
                **self.finding,
                "retrieved_at": timestamp,
                "created_at": timestamp,
            }
            with self.subTest(timestamp=timestamp):
                self.assertEqual(
                    SavedCompanyFinding.model_validate(finding).model_dump(), finding
                )

    def test_rejects_invalid_or_timezone_free_timestamps(self) -> None:
        for timestamp in (
            "",
            "2026-12-07",
            "2026-12-07T09:30:00",
            "2026-12-07 09:30:00Z",
            "20261207T093000Z",
            "2026-12-07T09:30:00+0300",
            "2026-12-07T09:30:00+03",
            "2026-12-07T09:30:00+03:60",
            "2026-12-07T09:30:00+24:00",
            "2026-02-29T09:30:00Z",
            "2026-13-07T09:30:00Z",
            "2026-12-07T24:30:00Z",
            "2026-12-07T09:60:00Z",
            "2026-12-07T09:30:99Z",
            "2026-12-07T09:30:00,5Z",
            "2026-12-07T09:30:00Z\n",
            " 2026-12-07T09:30:00Z",
        ):
            for field in ("retrieved_at", "created_at"):
                with (
                    self.subTest(field=field, timestamp=timestamp),
                    self.assertRaises(ValidationError),
                ):
                    SavedCompanyFinding.model_validate(
                        {**self.finding, field: timestamp}
                    )
