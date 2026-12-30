// The rules for sending campaigns as the pages show them. The server checks all
// of them again: nothing here is what keeps a mail from going out.

type ChipColor = 'default' | 'success' | 'warning' | 'error' | 'info'

/** The server's own words for a refused request, or the fallback. */
export function serverMessage(error: unknown, fallback: string): string {
  const message = (error as { response?: { data?: { error?: unknown } } })?.response?.data?.error
  return typeof message === 'string' && message ? message : fallback
}

// --- consent ---------------------------------------------------------------

export const emptyConsent = { source: '', wording: '', time: '' }

export const consentComplete = (c: typeof emptyConsent) =>
  Boolean(c.source.trim() && c.wording.trim() && c.time) && new Date(c.time).getTime() <= Date.now()

/** The form holds local time, the server wants the exact moment. */
export const consentRequest = (c: typeof emptyConsent) => ({
  source: c.source.trim(),
  wording_version: c.wording.trim(),
  obtained_at: new Date(c.time).toISOString(),
})

export function consentLabel(s: { consent_state: string; status: string }): { label: string; color: ChipColor } {
  if (s.consent_state === 'withdrawn') return { label: s.status === 'complained' ? 'Reported spam' : 'Unsubscribed', color: 'default' }
  if (s.consent_state === 'granted') return s.status === 'active' ? { label: 'Agreed', color: 'success' } : { label: `Agreed, ${s.status}`, color: 'warning' }
  return { label: 'Not recorded', color: 'warning' }
}

// --- approval --------------------------------------------------------------

const statuses: Record<string, { label: string; color: ChipColor }> = {
  draft: { label: 'Draft', color: 'default' },
  awaiting_approval: { label: 'Awaiting approval', color: 'warning' },
  approved: { label: 'Approved', color: 'info' },
  rejected: { label: 'Rejected', color: 'error' },
  scheduled: { label: 'Scheduled', color: 'info' },
  sending: { label: 'Sending', color: 'info' },
  sent: { label: 'Sent', color: 'success' },
  failed: { label: 'Failed', color: 'error' },
}

export const campaignStatus = (status: string) => statuses[status] ?? { label: status, color: 'default' as ChipColor }

export type CampaignAction = 'edit' | 'submit' | 'approve' | 'reject' | 'send'

/** The steps that the server accepts in a state. */
export function campaignActions(status: string, canApprove: boolean): CampaignAction[] {
  switch (status) {
    case 'draft': case 'rejected': case 'failed': case 'scheduled': return ['edit', 'submit']
    case 'awaiting_approval': return canApprove ? ['approve', 'reject', 'edit'] : ['edit']
    case 'approved': return ['send', 'edit']
    default: return []
  }
}

// --- the form of an email campaign -----------------------------------------

export const emptyCampaign = {
  name: '', subject: '', html_content: '', list_ids: [] as string[],
  utm_source: '', utm_medium: '', utm_campaign: '', utm_content: '', planned_budget: '0',
}
export type CampaignForm = typeof emptyCampaign

type SavedCampaign = Omit<CampaignForm, 'planned_budget' | 'list_ids'> & {
  planned_budget: number; list_ids?: string[]; from_name?: string; from_email?: string
}

/** Fills the form. Fields that it does not show are kept, so saving does not empty them. */
export const campaignForm = (c: SavedCampaign): CampaignForm => {
  const { name, subject, html_content, utm_source, utm_medium, utm_campaign, utm_content, from_name, from_email } = c
  return {
    name, subject, html_content, utm_source, utm_medium, utm_campaign, utm_content,
    list_ids: c.list_ids ?? [], planned_budget: String(c.planned_budget), ...{ from_name, from_email },
  }
}

export const campaignRequest = (form: CampaignForm) => ({
  ...form, name: form.name.trim(), subject: form.subject.trim(), planned_budget: Number(form.planned_budget),
})

export function budgetProblem(amount: string): string | undefined {
  return amount.trim() !== '' && Number(amount) >= 0 && Number(amount) <= 999_999_999_999 ? undefined : 'Enter 0 or more'
}

type UTM = Pick<CampaignForm, 'utm_source' | 'utm_medium' | 'utm_campaign' | 'utm_content'>

/** Says per field what the server would refuse. Without any UTM there is nothing to refuse. */
export function utmProblems(form: UTM): Partial<Record<keyof UTM, string>> {
  const problems: Partial<Record<keyof UTM, string>> = {}
  const fields = ['utm_source', 'utm_medium', 'utm_campaign', 'utm_content'] as const
  if (fields.every((field) => form[field] === '')) return problems
  for (const field of fields) {
    const value = form[field]
    if (value === '') {
      if (field !== 'utm_content') problems[field] = 'Source, medium and campaign belong together'
    } else if (value !== value.toLowerCase()) problems[field] = 'Use lower case'
    else if (/[\s@]/.test(value)) problems[field] = 'No spaces or @'
    else if ([...value].length > 100) problems[field] = 'At most 100 characters'
    else if (field === 'utm_campaign' && !/^[a-z0-9-]+_[0-9]{4}(0[1-9]|1[0-2])_[a-z0-9][a-z0-9_-]*$/.test(value)) {
      problems[field] = 'Use product_yyyymm_topic'
    }
  }
  return problems
}
