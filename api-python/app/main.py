from fastapi import Depends, FastAPI, HTTPException
from sqlalchemy import text
from sqlalchemy.exc import SQLAlchemyError
from app.core.config import settings
from app.core.auth import get_current_organization_id
from app.core.database import get_db
from app.api import competitors, seo, analytics, grpc_client


def create_app() -> FastAPI:
    """Create and configure FastAPI application"""

    app = FastAPI(
        title=settings.APP_NAME,
        version=settings.APP_VERSION,
        description="Python FastAPI backend for Marketing SaaS - ML/AI powered analytics and research",
    )

    # The browser reaches this API only through the web server: no CORS header for other sites.

    # Include routers with auth protection
    app.include_router(
        competitors.router, 
        prefix="/api/v1/competitors", 
        tags=["Competitors"],
        dependencies=[Depends(get_current_organization_id)]
    )
    app.include_router(
        seo.router, 
        prefix="/api/v1/seo", 
        tags=["SEO"],
        dependencies=[Depends(get_current_organization_id)]
    )
    app.include_router(
        analytics.router, 
        prefix="/api/v1/analytics", 
        tags=["Analytics"],
        dependencies=[Depends(get_current_organization_id)]
    )
    app.include_router(
        grpc_client.router, 
        prefix="/api/v1/grpc", 
        tags=["gRPC Client"],
        dependencies=[Depends(get_current_organization_id)]
    )

    # Health check (no auth required)
    @app.get("/health")
    def health_check(db=Depends(get_db)):
        try:
            db.execute(text("SELECT 1"))
        except SQLAlchemyError:
            raise HTTPException(status_code=503, detail="The database does not answer")
        return {"status": "ok", "service": "python-api"}

    @app.get("/")
    async def root():
        return {
            "name": settings.APP_NAME,
            "version": settings.APP_VERSION,
            "docs": "/docs",
        }

    return app


app = create_app()
