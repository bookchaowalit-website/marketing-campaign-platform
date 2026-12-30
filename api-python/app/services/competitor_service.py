from sqlalchemy.orm import Query, Session
from typing import List, Optional
from app.models.competitor import Competitor, CompetitorType
from app.schemas.competitor import CompetitorCreate, CompetitorUpdate
import uuid


class CompetitorService:
    """Competitor operations, limited to one organization"""
    
    def __init__(self, db: Session, organization_id: uuid.UUID):
        self.db = db
        self.organization_id = organization_id
    
    def _owned(self) -> Query:
        """Competitors of the organization. Every query starts here."""
        return self.db.query(Competitor).filter(Competitor.organization_id == self.organization_id)
    
    def get_competitors(self, skip: int = 0, limit: int = 20) -> List[Competitor]:
        """Get all competitors with pagination"""
        return self._owned().order_by(Competitor.created_at, Competitor.id).offset(skip).limit(limit).all()
    
    def get_competitor(self, competitor_id: str) -> Optional[Competitor]:
        """Get a competitor by ID"""
        try:
            uuid_obj = uuid.UUID(competitor_id)
            return self._owned().filter(Competitor.id == uuid_obj).first()
        except ValueError:
            return None
    
    def get_competitor_by_domain(self, domain: str) -> Optional[Competitor]:
        """Get a competitor by domain"""
        return self._owned().filter(Competitor.domain == domain).first()
    
    def create_competitor(self, competitor: CompetitorCreate) -> Competitor:
        """Create a new competitor"""
        db_competitor = Competitor(
            organization_id=self.organization_id,
            competitor_name=competitor.competitor_name,
            domain=competitor.domain,
            type=competitor.type,
        )
        self.db.add(db_competitor)
        self.db.commit()
        self.db.refresh(db_competitor)
        return db_competitor
    
    def update_competitor(self, competitor_id: str, competitor: CompetitorUpdate) -> Optional[Competitor]:
        """Update an existing competitor"""
        db_competitor = self.get_competitor(competitor_id)
        if not db_competitor:
            return None
        
        for field, value in competitor.model_dump(exclude_unset=True).items():
            # An emptied figure is unknown again; a competitor always has a name, a domain and a type.
            if value is not None or field not in ("competitor_name", "domain", "type"):
                setattr(db_competitor, field, value)
        
        self.db.commit()
        self.db.refresh(db_competitor)
        return db_competitor
    
    def delete_competitor(self, competitor_id: str) -> bool:
        """Delete a competitor"""
        db_competitor = self.get_competitor(competitor_id)
        if not db_competitor:
            return False
        
        self.db.delete(db_competitor)
        self.db.commit()
        return True
    
    def get_total_count(self) -> int:
        """Get total number of competitors"""
        return self._owned().count()
