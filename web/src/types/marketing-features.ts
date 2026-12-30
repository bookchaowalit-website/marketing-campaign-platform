// Marketing Features Types

export interface EmailList {
  id: string
  name: string
  description: string
  status: string
  subscriber_count: number
  mailable_count: number
  created_at: string
}

export interface EmailSubscriber {
  id: string
  email: string
  first_name: string
  last_name: string
  status: string
  source: string
  consent_state: 'unknown' | 'granted' | 'withdrawn'
  consent_source: string
  consent_wording_version: string
  consent_at: string | null
  consent_withdrawn_at: string | null
  created_at: string
}

/** The evidence that a person agreed to get marketing mail. */
export interface ConsentEvidence {
  source: string
  wording_version: string
  obtained_at: string
}

/** Who asked for a campaign to go out and who decided. */
export interface CampaignApprovalInfo {
  submitted_at?: string
  approved_at?: string
  approved_by_name?: string
  rejected_at?: string
  rejection_reason?: string
}

export interface EmailCampaign extends CampaignApprovalInfo {
  id: string
  name: string
  subject: string
  status: string
  recipient_count: number
  sent_count: number
  opened_count: number
  clicked_count: number
  open_rate: number
  click_rate: number
  created_at: string
  html_content: string
  list_ids?: string[]
  from_name?: string
  from_email?: string
  utm_source: string
  utm_medium: string
  utm_campaign: string
  utm_content: string
  planned_budget: number
}

export interface SocialPost {
  id: string
  content: string
  media_urls: string[]
  hashtags: string[]
  status: string
  schedules: SocialSchedule[]
  created_at: string
}

export interface SocialSchedule {
  account_id: string
  scheduled_time: string
  status: string
}

export interface LandingPage {
  id: string
  name: string
  slug: string
  title: string
  status: string
  view_count: number
  conversion_count: number
  created_at: string
}

export interface AutomationWorkflow {
  id: string
  name: string
  trigger_type: string
  status: string
  total_contacts: number
  active_contacts: number
  created_at: string
}

export interface Influencer {
  id: string
  name: string
  email: string
  category: string
  niches: string[]
  status: string
  rating: number
  total_collaborations: number
  created_at: string
}

export interface MarketingOverview {
  email: {
    total_campaigns: number
    total_sent: number
    total_opens: number
    total_clicks: number
    avg_open_rate: number
    avg_click_rate: number
    total_subscribers: number
  }
  social: {
    total_posts: number
    scheduled_posts: number
    published_posts: number
    total_impressions: number
    total_engagement: number
  }
  landing_pages: {
    total_pages: number
    active_pages: number
    total_views: number
    total_leads: number
  }
  influencers: {
    total_influencers: number
    active_campaigns: number
    total_collaborations: number
    total_reach: number
    total_spend: number
  }
}