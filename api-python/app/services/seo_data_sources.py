"""
SEO Data Sources - Google Search Console; adapters for Ahrefs and SEMrush that are not offered yet
"""
import os
import logging
from typing import Dict, Any, List, Optional
from urllib.parse import urlsplit
from datetime import datetime, timedelta
from abc import ABC, abstractmethod
import httpx

logger = logging.getLogger(__name__)


class SEODatasourceError(Exception):
    """Custom exception for SEO data source errors"""
    pass


class OtherSiteError(Exception):
    """The asked domain is not the site that this source was set up for"""


def _number(row: Dict[str, Any], name: str) -> Optional[float]:
    """A number from a CSV row; None when the source left it out, because unknown is not zero."""
    value = row.get(name)
    if value in (None, ""):
        return None
    number = float(value)
    return int(number) if number.is_integer() else number


class SEODataSource(ABC):
    """Abstract base class for SEO data sources"""
    
    @abstractmethod
    async def get_domain_metrics(self, domain: str) -> Dict[str, Any]:
        pass
    
    @abstractmethod
    async def get_keywords(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        pass
    
    @abstractmethod
    async def get_backlinks(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        pass
    
    @abstractmethod
    async def get_ranking_positions(self, domain: str) -> List[Dict[str, Any]]:
        pass


class GoogleSearchConsoleDataSource(SEODataSource):
    """
    Google Search Console API integration
    Provides: organic traffic, impressions, clicks, positions, queries, pages
    """
    
    def __init__(self, credentials_path: Optional[str] = None, site_url: Optional[str] = None):
        self.credentials_path = credentials_path or os.getenv("GSC_CREDENTIALS_PATH")
        self.site_url = site_url or os.getenv("GSC_SITE_URL")
        self._service = None
    
    def _get_service(self):
        """Initialize Google Search Console service"""
        if self._service is None:
            try:
                from google.oauth2 import service_account
                from googleapiclient.discovery import build
                
                credentials = service_account.Credentials.from_service_account_file(
                    self.credentials_path,
                    scopes=["https://www.googleapis.com/auth/webmasters.readonly"]
                )
                self._service = build("searchconsole", "v1", credentials=credentials)
            except ImportError:
                raise SEODatasourceError("Install google-api-python-client: pip install google-api-python-client")
            except Exception as e:
                raise SEODatasourceError(f"Failed to initialize GSC: {e}")
        return self._service
    
    def _property(self, domain: str) -> str:
        """The one property of GSC_SITE_URL. The key may read more sites, and those are nobody's business here."""
        site = (self.site_url or "").strip()
        asked = domain.lower()
        if site.startswith("sc-domain:"):  # a domain property covers www too, one of an address does not
            own, asked = site.removeprefix("sc-domain:").lower(), asked.removeprefix("www.")
        else:
            own = urlsplit(site).hostname or ""
        if not own or asked != own:
            raise OtherSiteError(domain)
        return site

    async def get_domain_metrics(self, domain: str) -> Dict[str, Any]:
        """Get domain metrics from GSC"""
        site = self._property(domain)
        try:
            service = self._get_service()
            end_date = datetime.now()
            start_date = end_date - timedelta(days=30)
            
            request = {
                "startDate": start_date.strftime("%Y-%m-%d"),
                "endDate": end_date.strftime("%Y-%m-%d"),
                "dimensions": ["date"],
                "rowLimit": 30,
            }
            
            response = service.searchanalytics().query(
                siteUrl=site,
                body=request
            ).execute()
            
            rows = response.get("rows", [])
            total_clicks = sum(r.get("clicks", 0) for r in rows)
            total_impressions = sum(r.get("impressions", 0) for r in rows)
            avg_position = sum(r.get("position", 0) for r in rows) / len(rows) if rows else 0
            avg_ctr = (total_clicks / total_impressions * 100) if total_impressions > 0 else 0
            
            return {
                "domain": domain,
                "source": "google_search_console",
                "organic_traffic": total_clicks,
                "impressions": total_impressions,
                "avg_position": round(avg_position, 2),
                "ctr": round(avg_ctr, 2),
                "period_days": 30,
            }
        except Exception as e:
            logger.error("GSC get_domain_metrics failed: %s", type(e).__name__)
            raise SEODatasourceError("GSC did not answer") from None
    
    async def get_keywords(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        """Get top keywords from GSC"""
        site = self._property(domain)
        try:
            service = self._get_service()
            end_date = datetime.now()
            start_date = end_date - timedelta(days=30)
            
            request = {
                "startDate": start_date.strftime("%Y-%m-%d"),
                "endDate": end_date.strftime("%Y-%m-%d"),
                "dimensions": ["query"],
                "rowLimit": limit,
                "sortTypes": ["clicks"],
            }
            
            response = service.searchanalytics().query(
                siteUrl=site,
                body=request
            ).execute()
            
            return [
                {
                    "keyword": row["keys"][0],
                    "clicks": row.get("clicks"),
                    "impressions": row.get("impressions"),
                    "ctr": round(row.get("ctr") * 100, 2),
                    "position": round(row.get("position"), 1),
                }
                for row in response.get("rows", [])
            ]
        except Exception as e:
            logger.error("GSC get_keywords failed: %s", type(e).__name__)
            raise SEODatasourceError("GSC did not answer") from None
    
    async def get_backlinks(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        """GSC doesn't provide backlink data - return empty"""
        logger.info("GSC does not provide backlink data")
        return []
    
    async def get_ranking_positions(self, domain: str) -> List[Dict[str, Any]]:
        """Get average positions for pages"""
        site = self._property(domain)
        try:
            service = self._get_service()
            end_date = datetime.now()
            start_date = end_date - timedelta(days=30)
            
            request = {
                "startDate": start_date.strftime("%Y-%m-%d"),
                "endDate": end_date.strftime("%Y-%m-%d"),
                "dimensions": ["page"],
                "rowLimit": 50,
            }
            
            response = service.searchanalytics().query(
                siteUrl=site,
                body=request
            ).execute()
            
            return [
                {
                    "url": row["keys"][0],
                    "clicks": row.get("clicks"),
                    "impressions": row.get("impressions"),
                    "avg_position": round(row.get("position"), 1),
                }
                for row in response.get("rows", [])
            ]
        except Exception as e:
            logger.error("GSC get_ranking_positions failed: %s", type(e).__name__)
            raise SEODatasourceError("GSC did not answer") from None


class AhrefsDataSource(SEODataSource):
    """
    Ahrefs API integration (v2)
    Provides: backlinks, domain rating, organic keywords, traffic, referring domains
    """
    
    def __init__(self, api_token: Optional[str] = None):
        self.api_token = api_token or os.getenv("AHREFS_API_TOKEN")
        self.base_url = "https://apiv2.ahrefs.com"
        if not self.api_token:
            logger.warning("Ahrefs API token not configured")
    
    async def _request(self, endpoint: str, params: Dict[str, Any]) -> Dict[str, Any]:
        """Make API request to Ahrefs"""
        async with httpx.AsyncClient(timeout=30.0) as client:
            params["token"] = self.api_token
            params["output"] = "json"
            response = await client.get(f"{self.base_url}{endpoint}", params=params)
            response.raise_for_status()
            return response.json()
    
    async def get_domain_metrics(self, domain: str) -> Dict[str, Any]:
        """Get domain metrics from Ahrefs"""
        if not self.api_token:
            return {"domain": domain, "source": "ahrefs", "error": "API token not configured"}
        
        try:
            data = await self._request("", {
                "from": "domain_rank",
                "target": domain,
                "limit": 1,
            })
            
            if "results" not in data or not data["results"]:
                return {"domain": domain, "source": "ahrefs", "error": "Domain not found"}
            
            result = data["results"][0]
            return {
                "domain": domain,
                "source": "ahrefs",
                "domain_rating": result.get("domain_rating"),
                "url_rating": result.get("url_rating"),
                "backlinks": result.get("backlinks"),
                "referring_domains": result.get("referring_domains"),
                "organic_keywords": result.get("organic_keywords"),
                "organic_traffic": result.get("organic_traffic"),
                "traffic_value": result.get("traffic_value"),
            }
        except Exception as e:
            logger.error("Ahrefs get_domain_metrics failed: %s", type(e).__name__)
            raise SEODatasourceError("Ahrefs did not answer") from None
    
    async def get_keywords(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        """Get top organic keywords from Ahrefs"""
        if not self.api_token:
            return []
        
        try:
            data = await self._request("", {
                "from": "organic2",
                "target": domain,
                "limit": limit,
                "order_by": "traffic:desc",
            })
            
            return [
                {
                    "keyword": row.get("keyword", ""),
                    "position": row.get("position"),
                    "volume": row.get("volume"),
                    "traffic": row.get("traffic"),
                    "difficulty": row.get("keyword_difficulty"),
                    "cpc": row.get("cpc"),
                    "url": row.get("url", ""),
                }
                for row in data.get("results", [])
            ]
        except Exception as e:
            logger.error("Ahrefs get_keywords failed: %s", type(e).__name__)
            raise SEODatasourceError("Ahrefs did not answer") from None
    
    async def get_backlinks(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        """Get backlinks from Ahrefs"""
        if not self.api_token:
            return []
        
        try:
            data = await self._request("", {
                "from": "backlinks",
                "target": domain,
                "limit": limit,
                "order_by": "domain_rating:desc",
            })
            
            return [
                {
                    "source_url": row.get("url_from", ""),
                    "target_url": row.get("url_to", ""),
                    "anchor_text": row.get("anchor_text", ""),
                    "domain_rating": row.get("domain_rating"),
                    "follow": row.get("link_type") == "follow",
                    "first_seen": row.get("first_seen", ""),
                }
                for row in data.get("results", [])
            ]
        except Exception as e:
            logger.error("Ahrefs get_backlinks failed: %s", type(e).__name__)
            raise SEODatasourceError("Ahrefs did not answer") from None
    
    async def get_ranking_positions(self, domain: str) -> List[Dict[str, Any]]:
        """Get top ranking URLs"""
        if not self.api_token:
            return []
        
        try:
            data = await self._request("", {
                "from": "pages",
                "target": domain,
                "limit": 50,
                "order_by": "traffic:desc",
            })
            
            return [
                {
                    "url": row.get("url", ""),
                    "traffic": row.get("traffic"),
                    "keywords": row.get("keywords"),
                    "domain_rating": row.get("domain_rating"),
                }
                for row in data.get("results", [])
            ]
        except Exception as e:
            logger.error("Ahrefs get_ranking_positions failed: %s", type(e).__name__)
            raise SEODatasourceError("Ahrefs did not answer") from None


class SEMrushDataSource(SEODataSource):
    """
    SEMrush API integration
    Provides: organic research, positions, domain overview, backlinks
    """
    
    def __init__(self, api_key: Optional[str] = None):
        self.api_key = api_key or os.getenv("SEMRUSH_API_KEY")
        self.base_url = "https://api.semrush.com"
        if not self.api_key:
            logger.warning("SEMrush API key not configured")
    
    async def _request(self, params: Dict[str, Any]) -> Dict[str, Any]:
        """Make API request to SEMrush"""
        params["key"] = self.api_key
        async with httpx.AsyncClient(timeout=30.0) as client:
            response = await client.get(self.base_url, params=params)
            response.raise_for_status()
            # SEMrush returns CSV by default, parse it
            content = response.text
            lines = content.strip().split("\n")
            if len(lines) < 2:
                return {"headers": [], "data": []}
            headers = lines[0].split(";")
            data = []
            for line in lines[1:]:
                values = line.split(";")
                data.append(dict(zip(headers, values)))
            return {"headers": headers, "data": data}
    
    async def get_domain_metrics(self, domain: str) -> Dict[str, Any]:
        """Get domain overview from SEMrush"""
        if not self.api_key:
            return {"domain": domain, "source": "semrush", "error": "API key not configured"}
        
        try:
            data = await self._request({
                "type": "domain_ranks",
                "target": domain,
                "export_columns": "OrganicKeywords,OrganicTraffic,OrganicTrafficPrice,DomainAuthority,Backlinks",
                "database": "us",
            })
            
            if not data.get("data"):
                return {"domain": domain, "source": "semrush", "error": "Domain not found"}
            
            row = data["data"][0]
            return {
                "domain": domain,
                "source": "semrush",
                "organic_keywords": _number(row, "OrganicKeywords"),
                "organic_traffic": _number(row, "OrganicTraffic"),
                "traffic_value": _number(row, "OrganicTrafficPrice"),
                "domain_authority": _number(row, "DomainAuthority"),
                "backlinks": _number(row, "Backlinks"),
            }
        except Exception as e:
            logger.error("SEMrush get_domain_metrics failed: %s", type(e).__name__)
            raise SEODatasourceError("SEMrush did not answer") from None
    
    async def get_keywords(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        """Get organic keywords from SEMrush"""
        if not self.api_key:
            return []
        
        try:
            data = await self._request({
                "type": "phrase_organic",
                "target": domain,
                "display_limit": limit,
                "export_columns": "Phrase,Position,SearchVolume,Cpc,Competition,Traffic,TrafficCost,Difficulty",
                "database": "us",
            })
            
            return [
                {
                    "keyword": row.get("Phrase", ""),
                    "position": _number(row, "Position"),
                    "volume": _number(row, "SearchVolume"),
                    "cpc": _number(row, "Cpc"),
                    "competition": row.get("Competition", ""),
                    "traffic": _number(row, "Traffic"),
                    "difficulty": _number(row, "Difficulty"),
                }
                for row in data.get("data", [])
            ]
        except Exception as e:
            logger.error("SEMrush get_keywords failed: %s", type(e).__name__)
            raise SEODatasourceError("SEMrush did not answer") from None
    
    async def get_backlinks(self, domain: str, limit: int = 50) -> List[Dict[str, Any]]:
        """Get backlinks from SEMrush"""
        if not self.api_key:
            return []
        
        try:
            data = await self._request({
                "type": "backlinks",
                "target": domain,
                "display_limit": limit,
                "export_columns": "BacklinkUrl,BacklinkDomain,Anchor,LinkType,FirstSeen,DomainAuthority",
                "database": "us",
            })
            
            return [
                {
                    "source_url": row.get("BacklinkUrl", ""),
                    "source_domain": row.get("BacklinkDomain", ""),
                    "anchor_text": row.get("Anchor", ""),
                    "follow": "follow" in row.get("LinkType", "").lower(),
                    "first_seen": row.get("FirstSeen", ""),
                    "domain_authority": _number(row, "DomainAuthority"),
                }
                for row in data.get("data", [])
            ]
        except Exception as e:
            logger.error("SEMrush get_backlinks failed: %s", type(e).__name__)
            raise SEODatasourceError("SEMrush did not answer") from None
    
    async def get_ranking_positions(self, domain: str) -> List[Dict[str, Any]]:
        """Get top pages from SEMrush"""
        if not self.api_key:
            return []
        
        try:
            data = await self._request({
                "type": "pages",
                "target": domain,
                "display_limit": 50,
                "export_columns": "Url,OrganicKeywords,OrganicTraffic,TrafficCost",
                "database": "us",
            })
            
            return [
                {
                    "url": row.get("Url", ""),
                    "keywords": _number(row, "OrganicKeywords"),
                    "traffic": _number(row, "OrganicTraffic"),
                    "traffic_value": _number(row, "TrafficCost"),
                }
                for row in data.get("data", [])
            ]
        except Exception as e:
            logger.error("SEMrush get_ranking_positions failed: %s", type(e).__name__)
            raise SEODatasourceError("SEMrush did not answer") from None


class SEODataService:
    """
    Unified SEO data service that aggregates multiple sources
    """
    
    def __init__(self):
        self.sources: Dict[str, SEODataSource] = {}
        self._initialize_sources()
    
    def _initialize_sources(self):
        """Initialize configured SEO data sources"""
        # Google Search Console
        if os.getenv("GSC_CREDENTIALS_PATH") and os.getenv("GSC_SITE_URL"):
            try:
                self.sources["google_search_console"] = GoogleSearchConsoleDataSource()
                logger.info("Google Search Console source initialized")
            except Exception as e:
                logger.warning("Failed to initialize GSC: %s", type(e).__name__)
        
        # Ahrefs and SEMrush are not offered: the adapter for Ahrefs calls the retired API v2
        # and the one for SEMrush sends wrong parameters. Neither was tried with a real key.

        if not self.sources:
            logger.warning("No SEO data sources configured")
    
    def get_available_sources(self) -> List[str]:
        """List configured sources"""
        return list(self.sources.keys())


# Singleton instance
_seo_data_service: Optional[SEODataService] = None


def get_seo_service() -> SEODataService:
    """Get or create SEO data service singleton"""
    global _seo_data_service
    if _seo_data_service is None:
        _seo_data_service = SEODataService()
    return _seo_data_service
