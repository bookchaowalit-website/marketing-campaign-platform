import { apiGo } from './api'
import {
  EmailList,
  EmailSubscriber,
  ConsentEvidence,
  EmailCampaign,
  SocialPost,
  LandingPage,
  AutomationWorkflow,
  Influencer,
  MarketingOverview,
} from '@/types/marketing-features'

// Marketing Features API

type EmailCampaignInput = { name: string; subject: string } & Partial<Pick<EmailCampaign,
  'from_name' | 'from_email' | 'html_content' | 'list_ids' | 'utm_source' | 'utm_medium' | 'utm_campaign' | 'utm_content' | 'planned_budget'>>

export const marketingApi = {
  // Email Marketing
  getEmailLists: async (): Promise<{ lists: EmailList[]; total: number }> => {
    const response = await apiGo.get('/v1/email/lists')
    return response.data
  },

  createEmailList: async (data: { name: string; description?: string }): Promise<EmailList> => {
    const response = await apiGo.post('/v1/email/lists', data)
    return response.data
  },

  getSubscribers: async (limit = 20, offset = 0): Promise<{ subscribers: EmailSubscriber[]; total: number }> => {
    const response = await apiGo.get(`/v1/email/subscribers?limit=${limit}&offset=${offset}`)
    return response.data
  },

  addSubscriber: async (data: { email: string; first_name?: string; last_name?: string; source?: string; list_ids?: string[]; consent?: ConsentEvidence }): Promise<EmailSubscriber> => {
    const response = await apiGo.post('/v1/email/subscribers', data)
    return response.data
  },

  recordConsent: async (id: string, evidence: ConsentEvidence): Promise<EmailSubscriber> => {
    const response = await apiGo.post(`/v1/email/subscribers/${id}/consent`, evidence)
    return response.data
  },

  getEmailCampaigns: async (limit = 20, offset = 0): Promise<{ campaigns: EmailCampaign[]; total: number; can_approve: boolean }> => {
    const response = await apiGo.get(`/v1/email/campaigns?limit=${limit}&offset=${offset}`)
    return response.data
  },

  createEmailCampaign: async (data: EmailCampaignInput): Promise<EmailCampaign> => {
    const response = await apiGo.post('/v1/email/campaigns', data)
    return response.data
  },

  getEmailCampaign: async (id: string): Promise<EmailCampaign> => {
    const response = await apiGo.get(`/v1/email/campaigns/${id}`)
    return response.data
  },

  updateEmailCampaign: async (id: string, data: EmailCampaignInput): Promise<EmailCampaign> => {
    const response = await apiGo.put(`/v1/email/campaigns/${id}`, data)
    return response.data
  },

  // Social Media
  getSocialPosts: async (limit = 20, offset = 0): Promise<{ posts: SocialPost[]; total: number }> => {
    const response = await apiGo.get(`/v1/social/posts?limit=${limit}&offset=${offset}`)
    return response.data
  },

  createSocialPost: async (data: { content: string; media_urls?: string[]; hashtags?: string[] }): Promise<SocialPost> => {
    const response = await apiGo.post('/v1/social/posts', data)
    return response.data
  },

  scheduleSocialPost: async (postId: string, data: { account_id: string; scheduled_time: string }): Promise<{ message: string }> => {
    const response = await apiGo.post(`/v1/social/posts/${postId}/schedule`, data)
    return response.data
  },

  // Landing Pages
  getLandingPages: async (limit = 20, offset = 0): Promise<{ pages: LandingPage[]; total: number }> => {
    const response = await apiGo.get(`/v1/landing-pages?limit=${limit}&offset=${offset}`)
    return response.data
  },

  createLandingPage: async (data: { name: string; slug?: string; title?: string; html_content?: string }): Promise<LandingPage> => {
    const response = await apiGo.post('/v1/landing-pages', data)
    return response.data
  },

  createLead: async (pageId: string, data: { email: string; first_name?: string; last_name?: string; phone?: string; custom_data?: Record<string, unknown> }): Promise<unknown> => {
    const response = await apiGo.post(`/v1/landing-pages/${pageId}/leads`, data)
    return response.data
  },

  // Automation
  getWorkflows: async (): Promise<{ workflows: AutomationWorkflow[]; total: number }> => {
    const response = await apiGo.get('/v1/automation/workflows')
    return response.data
  },

  createWorkflow: async (data: { name: string; trigger_type: string; trigger_config?: Record<string, unknown> }): Promise<AutomationWorkflow> => {
    const response = await apiGo.post('/v1/automation/workflows', data)
    return response.data
  },

  // Influencers
  getInfluencers: async (limit = 20, offset = 0): Promise<{ influencers: Influencer[]; total: number }> => {
    const response = await apiGo.get(`/v1/influencers?limit=${limit}&offset=${offset}`)
    return response.data
  },

  createInfluencer: async (data: { name: string; email?: string; category?: string; niches?: string[] }): Promise<Influencer> => {
    const response = await apiGo.post('/v1/influencers', data)
    return response.data
  },

  createInfluencerCampaign: async (data: { name: string; campaign_type?: string; budget?: number }): Promise<unknown> => {
    const response = await apiGo.post('/v1/influencers/campaigns', data)
    return response.data
  },

  // Reporting
  getMarketingOverview: async (): Promise<MarketingOverview> => {
    const response = await apiGo.get('/v1/reporting/overview')
    return response.data
  },

  trackEvent: async (data: { event_type: string; event_category?: string; event_action?: string; event_data?: Record<string, unknown> }): Promise<{ message: string }> => {
    const response = await apiGo.post('/v1/reporting/events', data)
    return response.data
  },
}