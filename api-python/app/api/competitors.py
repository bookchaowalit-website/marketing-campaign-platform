from fastapi import APIRouter, Depends, HTTPException, Query
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session
from typing import List
from uuid import UUID
from app.core.auth import get_current_organization_id
from app.core.database import get_db
from app.models.competitor import Competitor
from app.schemas.competitor import CompetitorCreate, CompetitorUpdate, CompetitorResponse
from app.services.competitor_service import CompetitorService
from app.services.analyzer import MarketAnalyzer

router = APIRouter()


def get_service(
    db: Session = Depends(get_db),
    organization_id: UUID = Depends(get_current_organization_id),
) -> CompetitorService:
    """Service limited to the caller's organization"""
    return CompetitorService(db, organization_id)


@router.get("", response_model=List[CompetitorResponse])
async def get_competitors(
    skip: int = Query(0, ge=0),
    limit: int = Query(20, ge=1, le=100),
    service: CompetitorService = Depends(get_service)
):
    """Get all competitors"""
    return service.get_competitors(skip=skip, limit=limit)


@router.get("/{competitor_id}", response_model=CompetitorResponse)
async def get_competitor(competitor_id: str, service: CompetitorService = Depends(get_service)):
    """Get a specific competitor by ID"""
    competitor = service.get_competitor(competitor_id)
    if not competitor:
        raise HTTPException(status_code=404, detail="Competitor not found")
    return competitor


@router.post("", response_model=CompetitorResponse)
async def create_competitor(
    competitor: CompetitorCreate,
    service: CompetitorService = Depends(get_service)
):
    """Create a new competitor"""
    try:
        return service.create_competitor(competitor)
    except IntegrityError:
        raise HTTPException(status_code=409, detail="This domain is already on the list")


@router.put("/{competitor_id}", response_model=CompetitorResponse)
async def update_competitor(
    competitor_id: str,
    competitor: CompetitorUpdate,
    service: CompetitorService = Depends(get_service)
):
    """Update an existing competitor"""
    try:
        updated = service.update_competitor(competitor_id, competitor)
    except IntegrityError:
        raise HTTPException(status_code=409, detail="This domain is already on the list")
    if not updated:
        raise HTTPException(status_code=404, detail="Competitor not found")
    return updated


@router.delete("/{competitor_id}")
async def delete_competitor(competitor_id: str, service: CompetitorService = Depends(get_service)):
    """Delete a competitor"""
    if not service.delete_competitor(competitor_id):
        raise HTTPException(status_code=404, detail="Competitor not found")
    return {"message": "Competitor deleted successfully"}


@router.get("/{competitor_id}/analyze")
async def analyze_competitor(competitor_id: str, service: CompetitorService = Depends(get_service)):
    """Analyze a competitor's market position"""
    analyzer = MarketAnalyzer()
    
    competitor = service.get_competitor(competitor_id)
    if not competitor:
        raise HTTPException(status_code=404, detail="Competitor not found")
    
    analysis = analyzer.analyze_competitor(competitor)
    return {
        "competitor": competitor,
        "analysis": analysis,
        "recommendations": analyzer.get_recommendations(analysis)
    }


@router.get("/market/overview")
async def get_market_overview(service: CompetitorService = Depends(get_service)):
    """Get market overview with all competitors"""
    analyzer = MarketAnalyzer()
    
    competitors = service.get_competitors()
    overview = analyzer.get_market_overview(competitors)
    
    return overview
