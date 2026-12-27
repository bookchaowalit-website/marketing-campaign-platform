"""SEO figures from the connected sources. Without a source there is no answer: 503, never an invented one."""
from typing import Any, Dict, Optional

from fastapi import APIRouter, Depends, HTTPException, Query

from app.services.seo_data_sources import SEODataService, SEODatasourceError, get_seo_service

router = APIRouter()

Domain = Query(..., min_length=3, max_length=253, pattern=r"^[A-Za-z0-9.-]+$", description="Domain to analyze")


def get_source(
    source: Optional[str] = Query(None, description="google_search_console, ahrefs or semrush"),
    service: SEODataService = Depends(get_seo_service),
):
    """The asked source, or the first connected one"""
    available = service.get_available_sources()
    if not available:
        raise HTTPException(status_code=503, detail="No SEO data source is connected")
    if source and source not in available:
        raise HTTPException(status_code=404, detail="This SEO data source is not connected")
    name = source or available[0]
    return name, service.sources[name]


def _first(row: Dict[str, Any], *names: str) -> Any:
    """The first of the names that the source filled in. None: this source does not know it."""
    return next((row[name] for name in names if row.get(name) is not None), None)


@router.get("/sources")
def get_sources(service: SEODataService = Depends(get_seo_service)):
    """Connected SEO data sources"""
    return {"sources": service.get_available_sources()}


@router.get("/metrics")
async def get_seo_metrics(domain: str = Domain, chosen=Depends(get_source)):
    """SEO metrics of a domain"""
    name, source = chosen
    try:
        row = await source.get_domain_metrics(domain)
    except SEODatasourceError:
        raise HTTPException(status_code=502, detail="The SEO data source did not answer")
    return {
        "source": name,
        "metrics": {
            "organic_traffic": _first(row, "organic_traffic"),
            "keywords": _first(row, "organic_keywords"),
            "avg_position": _first(row, "avg_position"),
            "domain_authority": _first(row, "domain_authority", "domain_rating"),
            "backlinks": _first(row, "backlinks"),
            "referring_domains": _first(row, "referring_domains"),
        },
    }


@router.get("/keywords")
async def get_keywords(domain: str = Domain, limit: int = Query(50, ge=1, le=500), chosen=Depends(get_source)):
    """Keywords that a domain ranks for"""
    name, source = chosen
    try:
        rows = await source.get_keywords(domain, limit)
    except SEODatasourceError:
        raise HTTPException(status_code=502, detail="The SEO data source did not answer")
    return {
        "source": name,
        "keywords": [
            {
                "keyword": row["keyword"],
                "position": _first(row, "position"),
                "search_volume": _first(row, "volume"),
                "difficulty": _first(row, "difficulty"),
            }
            for row in rows
        ],
    }
