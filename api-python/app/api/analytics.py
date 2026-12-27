from uuid import UUID

from fastapi import APIRouter, Depends
from sqlalchemy.orm import Session

from app.core.auth import get_current_organization_id
from app.core.database import get_db
from app.services.analytics_service import AnalyticsService

router = APIRouter()


def get_service(
    db: Session = Depends(get_db),
    organization_id: UUID = Depends(get_current_organization_id),
) -> AnalyticsService:
    """Service limited to the caller's organization"""
    return AnalyticsService(db, organization_id)


@router.get("/summary")
def get_analytics_summary(service: AnalyticsService = Depends(get_service)):
    """Totals of all campaigns"""
    return service.get_summary()


@router.get("/channels")
def get_channel_performance(service: AnalyticsService = Depends(get_service)):
    """Totals per campaign type or channel"""
    return service.get_channel_performance()


@router.get("/conversion/funnel")
def get_conversion_funnel(service: AnalyticsService = Depends(get_service)):
    """From impressions to conversions"""
    return service.get_conversion_funnel()
