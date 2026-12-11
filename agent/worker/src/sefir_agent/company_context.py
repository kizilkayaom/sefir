import re
from datetime import datetime
from typing import Annotated, Literal, Self
from urllib.parse import urlsplit
from uuid import UUID

from pydantic import AfterValidator, BaseModel, ConfigDict, Field, model_validator


def _validate_text(value: str) -> str:
    if "\x00" in value:
        raise ValueError("Text must not contain NUL characters.")
    try:
        value.encode("utf-8")
    except UnicodeEncodeError as exc:
        raise ValueError("Text must contain valid UTF-8.") from exc
    return value


def _validate_nonblank(value: str) -> str:
    if not value.strip():
        raise ValueError("Text must not be blank.")
    return value


def _validate_uuid(value: str) -> str:
    try:
        UUID(value)
    except ValueError as exc:
        raise ValueError("ID must be a valid UUID.") from exc
    return value


def _validate_url(value: str) -> str:
    if len(value.encode("utf-8")) > 2048:
        raise ValueError("URL must not exceed 2,048 UTF-8 bytes.")
    if value != value.strip() or any(
        ord(char) < 32 or ord(char) == 127 for char in value
    ):
        raise ValueError(
            "URL must not contain surrounding whitespace or control characters."
        )
    try:
        parsed = urlsplit(value)
        hostname = parsed.hostname
        _ = parsed.port
    except ValueError as exc:
        raise ValueError("URL must be a valid absolute HTTP or HTTPS URL.") from exc
    if parsed.scheme not in ("http", "https") or not hostname:
        raise ValueError("URL must be an absolute HTTP or HTTPS URL with a hostname.")
    if any(char.isspace() or char == "\\" for char in hostname):
        raise ValueError("URL hostname is invalid.")
    if parsed.username is not None or parsed.password is not None:
        raise ValueError("URL must not include credentials.")
    return value


def _validate_timestamp(value: str) -> str:
    if not re.fullmatch(
        r"[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt][0-9]{2}:[0-9]{2}:[0-9]{2}"
        r"(?:\.[0-9]+)?(?:[Zz]|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])",
        value,
    ):
        raise ValueError("Timestamp must use RFC 3339 with a timezone.")
    try:
        datetime.fromisoformat(value.upper())
    except ValueError as exc:
        raise ValueError("Timestamp must be a valid date and time.") from exc
    return value


def _validate_summary(value: str) -> str:
    if len(value.encode("utf-8")) > 10000:
        raise ValueError("Summary must not exceed 10,000 UTF-8 bytes.")
    return value


ValidatedText = Annotated[str, AfterValidator(_validate_text)]
NonblankText = Annotated[ValidatedText, AfterValidator(_validate_nonblank)]
UUIDText = Annotated[ValidatedText, AfterValidator(_validate_uuid)]
URLText = Annotated[ValidatedText, AfterValidator(_validate_url)]
TimestampText = Annotated[ValidatedText, AfterValidator(_validate_timestamp)]


class SavedCompanyFinding(BaseModel):
    finding_id: UUIDText
    company_id: UUIDText
    field: Literal["sector", "product", "summary", "contact_email"]
    value: NonblankText = Field(max_length=1000)
    source_url: URLText
    evidence: NonblankText = Field(max_length=500)
    retrieved_at: TimestampText
    created_at: TimestampText

    model_config = ConfigDict(extra="forbid", strict=True)

    @model_validator(mode="after")
    def validate_sector_length(self) -> Self:
        if self.field == "sector" and len(self.value) > 200:
            raise ValueError("Research sector must not exceed 200 characters.")
        return self


class CompanyDraftContext(BaseModel):
    company_id: UUIDText
    name: NonblankText = Field(max_length=200)
    website_url: URLText | None
    sector: ValidatedText | None = Field(max_length=200)
    summary: Annotated[ValidatedText, AfterValidator(_validate_summary)] | None
    findings: list[SavedCompanyFinding] = Field(max_length=20)

    model_config = ConfigDict(extra="forbid", strict=True)

    @model_validator(mode="after")
    def validate_finding_companies(self) -> Self:
        company_id = UUID(self.company_id)
        if any(UUID(finding.company_id) != company_id for finding in self.findings):
            raise ValueError("Every research finding must belong to this company.")
        return self


def parse_company_context(value: object) -> CompanyDraftContext | None:
    if value is None:
        return None
    return CompanyDraftContext.model_validate(value)
