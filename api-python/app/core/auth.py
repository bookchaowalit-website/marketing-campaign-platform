"""Authentication middleware and utilities for Python API."""
import hashlib
from fastapi import Depends, HTTPException, status
from fastapi.security import HTTPBearer, HTTPAuthorizationCredentials
import jwt
from typing import Optional
from uuid import UUID
from sqlalchemy import text
from sqlalchemy.orm import Session
from app.core.config import settings
from app.core.database import get_db

security = HTTPBearer()


def check_signing_key(key: str) -> None:
    """Same rule as CheckSigningKey in api-go: whoever knows the key can sign in as any user."""
    if len(key) < 32 or key.startswith("your-"):
        raise RuntimeError("JWT_SECRET must be a random value of at least 32 characters, the same as in api-go")


check_signing_key(settings.JWT_SECRET)  # the API does not start without a real key


class AuthError(Exception):
    """Authentication error."""
    def __init__(self, detail: str):
        self.detail = detail


def verify_token(token: str) -> Optional[dict]:
    """Verify JWT token and return payload."""
    try:
        payload = jwt.decode(
            token,
            settings.JWT_SECRET,
            algorithms=[settings.ALGORITHM]
        )
        return payload
    except jwt.InvalidTokenError:
        return None


async def get_current_user(credentials: HTTPAuthorizationCredentials = Depends(security)) -> dict:
    """Extract and validate user from JWT token."""
    token = credentials.credentials
    payload = verify_token(token)
    
    if payload is None:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid or expired token",
            headers={"WWW-Authenticate": "Bearer"},
        )
    
    user_id: str = payload.get("user_id")
    if user_id is None:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid token payload",
            headers={"WWW-Authenticate": "Bearer"},
        )
    
    return {
        "user_id": user_id,
        "email": payload.get("email"),
        "role": payload.get("role"),
        "version": payload.get("ver", 0),
        "token_hash": hashlib.sha256(token.encode()).hexdigest(),
    }


async def get_current_user_id(current_user: dict = Depends(get_current_user)) -> str:
    """Get current user ID."""
    return current_user["user_id"]


def get_current_organization_id(
    current_user: dict = Depends(get_current_user),
    user_id: str = Depends(get_current_user_id),
    db: Session = Depends(get_db),
) -> UUID:
    """Organization that the caller's requests are limited to.

    It comes from the membership table, with the same rule as the Go API, and
    never from the client. A user without an active membership is refused.
    """
    try:
        user_uuid = UUID(user_id)
    except ValueError:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid token payload",
            headers={"WWW-Authenticate": "Bearer"},
        )

    # Same rule as the Go API: signing out, a new password or a switched-off account ends the token at once.
    current = db.execute(
        text(
            """
            SELECT 1 FROM users WHERE id = CAST(:user_id AS uuid) AND is_active AND token_version = :version
                AND NOT EXISTS (SELECT 1 FROM token_blacklist WHERE token_hash = :token_hash AND expires_at > NOW())
            """
        ),
        {"user_id": str(user_uuid), "version": current_user["version"], "token_hash": current_user["token_hash"]},
    ).scalar()
    if current is None:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Token has been revoked",
            headers={"WWW-Authenticate": "Bearer"},
        )

    organization_id = db.execute(
        text(
            """
            SELECT m.organization_id
            FROM organization_members m
            JOIN organizations o ON o.id = m.organization_id
            WHERE m.user_id = CAST(:user_id AS uuid) AND m.is_active AND o.is_active
            ORDER BY m.joined_at, m.organization_id
            LIMIT 1
            """
        ),
        {"user_id": str(user_uuid)},
    ).scalar()
    if organization_id is None:
        raise HTTPException(
            status_code=status.HTTP_403_FORBIDDEN,
            detail="No active organization",
        )
    return UUID(str(organization_id))


def require_admin(current_user: dict = Depends(get_current_user)) -> dict:
    """Require admin role."""
    if current_user.get("role") != "admin":
        raise HTTPException(
            status_code=status.HTTP_403_FORBIDDEN,
            detail="Admin access required"
        )
    return current_user