from typing import Literal

from pydantic import BaseModel, ConfigDict, Field


class EmailDraft(BaseModel):
    subject: str = Field(min_length=1)
    body: str = Field(min_length=1)

    model_config = ConfigDict(
        str_strip_whitespace=True,
        extra="forbid",
    )


class PolishedEmail(EmailDraft):
    body_html: str = ""


class CompanyResearchSuggestion(BaseModel):
    field: Literal["sector", "product", "summary", "contact_email"]
    value: str = Field(min_length=1, max_length=1000)
    evidence: str = Field(min_length=1, max_length=500)

    model_config = ConfigDict(
        extra="forbid",
        str_strip_whitespace=True,
        strict=True,
    )


class CompanyResearchSuggestions(BaseModel):
    findings: list[CompanyResearchSuggestion] = Field(max_length=20)

    model_config = ConfigDict(
        extra="forbid",
        str_strip_whitespace=True,
        strict=True,
    )
