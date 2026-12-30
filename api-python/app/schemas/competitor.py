import re
from urllib.parse import urlsplit

from pydantic import AfterValidator, BaseModel, ConfigDict, Field
from typing import Annotated, Optional
from datetime import datetime
from enum import Enum
from uuid import UUID


class CompetitorType(str, Enum):
    DIRECT = "direct"
    INDIRECT = "indirect"
    EMERGING = "emerging"


HOSTNAME = re.compile(r"(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{2,59})")


def bare_domain(value: str) -> str:
    """The host name of a domain or web address, for example shop.example.com."""
    text = value.strip()
    try:
        host = urlsplit(text if "://" in text else f"//{text}").hostname or ""
    except ValueError:
        host = ""
    host = host.rstrip(".")
    if len(host) > 200 or not HOSTNAME.fullmatch(host):
        raise ValueError("Enter a domain such as example.com")
    return host


Name = Annotated[str, Field(min_length=1, max_length=200)]
Domain = Annotated[str, AfterValidator(bare_domain)]


class CompetitorCreate(BaseModel):
    """Schema for creating a competitor"""
    competitor_name: Name
    domain: Domain
    type: CompetitorType = CompetitorType.DIRECT


class CompetitorUpdate(BaseModel):
    """Schema for updating a competitor"""
    competitor_name: Optional[Name] = None
    domain: Optional[Domain] = None
    type: Optional[CompetitorType] = None
    market_share: Optional[float] = None
    seo_score: Optional[int] = None
    sem_spend: Optional[float] = None
    keywords: Optional[int] = None
    backlinks: Optional[int] = None
    social_followers: Optional[int] = None


class CompetitorResponse(BaseModel):
    """Schema for competitor response. It checks nothing again: one odd stored row must not break the list."""
    competitor_name: str
    domain: str
    type: CompetitorType
    id: UUID
    market_share: Optional[float] = None
    seo_score: Optional[int] = None
    sem_spend: Optional[float] = None
    keywords: Optional[int] = None
    backlinks: Optional[int] = None
    social_followers: Optional[int] = None
    last_analyzed: Optional[datetime] = None
    created_at: datetime
    updated_at: datetime
    
    model_config = ConfigDict(from_attributes=True)
