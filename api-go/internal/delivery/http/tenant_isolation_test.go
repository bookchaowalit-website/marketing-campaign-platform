package http

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// routeCase says how one route is checked. The keys of the map below are the
// routes of the router, and TestEveryRouteHasAnIsolationCase compares the two:
// a new route without a case fails the build.
//
// A fixture ID is written {key} in a path or a body and stands for the row of
// that name in tenant.ids.
type routeCase struct {
	// path is the concrete path. A {key} in it is the row under test: another
	// organization must get 404 and change nothing, the owner must succeed.
	path string
	body map[string]any
	// refs are body fields that hold the ID of another row. Each one is tried
	// with another organization's ID and must be refused with 404.
	refs map[string]string
	// creates is the table where the new row must carry the caller's organization.
	creates string
	// keeps is the table where the other organization's rows must stay as they
	// are, for a route that changes the caller's rows without naming one.
	keeps string
	// list: the response holds the caller's rows and never another's.
	list bool
	// aggregate: the response is numbers without a marker. It must not move when
	// another organization gets data.
	aggregate bool
	// status is the answer for the owner when it is not a 2xx, with the reason.
	status int
	why    string
	// exempt is the reason a route has nothing to isolate.
	exempt string
}

var routeCases = map[string]routeCase{
	"GET /api/v1/auth/me":                   {exempt: "returns the user named in the token"},
	"PUT /api/v1/auth/me":                   {exempt: "changes the user named in the token"},
	"POST /api/v1/auth/change-password":     {exempt: "changes the user named in the token"},
	"POST /api/v1/auth/logout":              {exempt: "revokes the token it was called with"},
	"POST /api/v1/auth/resend-verification": {exempt: "mails the user named in the token"},

	"GET /api/v1/dashboard": {aggregate: true},

	"GET /api/v1/notifications":              {list: true},
	"GET /api/v1/notifications/unread-count": {aggregate: true},
	"POST /api/v1/notifications/:id/read":    {path: "/notifications/{notification}/read"},
	"POST /api/v1/notifications/read-all":    {keeps: "notifications"},

	"GET /api/v1/campaigns":               {list: true},
	"GET /api/v1/campaigns/:id":           {path: "/campaigns/{campaign}"},
	"POST /api/v1/campaigns":              {body: map[string]any{"name": "New", "type": "Email", "budget": 10, "start_date": "2026-11-01"}, creates: "campaigns"},
	"PUT /api/v1/campaigns/:id":           {path: "/campaigns/{campaign}", body: map[string]any{"name": "Renamed"}},
	"DELETE /api/v1/campaigns/:id":        {path: "/campaigns/{campaign}"},
	"POST /api/v1/campaigns/:id/pause":    {path: "/campaigns/{campaign}/pause"},
	"POST /api/v1/campaigns/:id/activate": {path: "/campaigns/{campaign}/activate"},

	"GET /api/v1/unified-campaigns":              {list: true},
	"GET /api/v1/unified-campaigns/:id":          {path: "/unified-campaigns/{unified}"},
	"POST /api/v1/unified-campaigns":             {body: map[string]any{"name": "New", "channel_category": "online", "channel": "email"}, refs: map[string]string{"group_id": "group"}, creates: "unified_campaignes"},
	"PUT /api/v1/unified-campaigns/:id":          {path: "/unified-campaigns/{unified}", body: map[string]any{"name": "Renamed", "channel_category": "online", "channel": "email"}},
	"DELETE /api/v1/unified-campaigns/:id":       {path: "/unified-campaigns/{unified-unused}"},
	"POST /api/v1/unified-campaigns/:id/submit":  {path: "/unified-campaigns/{unified}/submit"},
	"POST /api/v1/unified-campaigns/:id/approve": {path: "/unified-campaigns/{unified}/approve"},
	"POST /api/v1/unified-campaigns/:id/reject":  {path: "/unified-campaigns/{unified}/reject", body: map[string]any{"reason": "no"}},

	"GET /api/v1/ab-tests":            {list: true},
	"GET /api/v1/ab-tests/:id":        {path: "/ab-tests/{ab-test}"},
	"POST /api/v1/ab-tests":           {body: map[string]any{"name": "New", "variant": "A", "start_date": "2026-11-01"}, refs: map[string]string{"campaign_id": "campaign"}, creates: "ab_tests"},
	"PUT /api/v1/ab-tests/:id":        {path: "/ab-tests/{ab-test}", body: map[string]any{"name": "Renamed"}},
	"DELETE /api/v1/ab-tests/:id":     {path: "/ab-tests/{ab-test}"},
	"POST /api/v1/ab-tests/:id/start": {path: "/ab-tests/{ab-test}/start"},
	"POST /api/v1/ab-tests/:id/stop":  {path: "/ab-tests/{ab-test}/stop"},

	"POST /api/v1/affiliates/register":     {body: map[string]any{}, status: http.StatusInternalServerError, why: "the fixture user is an affiliate already; TestAffiliateRegistration covers the rest"},
	"GET /api/v1/affiliates/me":            {list: true},
	"GET /api/v1/affiliates/dashboard":     {list: true},
	"GET /api/v1/affiliates/stats":         {aggregate: true},
	"GET /api/v1/affiliates/links":         {list: true},
	"POST /api/v1/affiliates/links":        {body: map[string]any{"name": "New", "destination_url": "https://example.test"}, refs: map[string]string{"campaign_id": "campaign"}},
	"DELETE /api/v1/affiliates/links/:id":  {path: "/affiliates/links/{link}"},
	"GET /api/v1/affiliates/commissions":   {list: true},
	"GET /api/v1/affiliates":               {list: true},
	"GET /api/v1/affiliates/:id":           {path: "/affiliates/{affiliate}"},
	"PUT /api/v1/affiliates/:id":           {path: "/affiliates/{affiliate}", body: map[string]any{"commission_rate": 0.2, "commission_type": "percentage"}},
	"POST /api/v1/affiliates/:id/approve":  {path: "/affiliates/{affiliate}/approve"},
	"POST /api/v1/affiliates/:id/suspend":  {path: "/affiliates/{affiliate}/suspend"},
	"GET /api/v1/affiliates/settings":      {list: true},
	"PUT /api/v1/affiliates/settings":      {body: map[string]any{"program_name": "Renamed"}, keeps: "affiliate_settings"},

	"POST /api/v1/integrations/connect":                 {body: map[string]any{"platform": "custom"}, status: http.StatusInternalServerError, why: "no integration exists for the made-up platform; a real one calls the platform"},
	"GET /api/v1/integrations/accounts":                 {list: true},
	"GET /api/v1/integrations/accounts/:id":             {path: "/integrations/accounts/{account}"},
	"POST /api/v1/integrations/accounts/:id/disconnect": {path: "/integrations/accounts/{account}/disconnect"},
	"POST /api/v1/integrations/accounts/:id/sync":       {path: "/integrations/accounts/{account}/sync", body: map[string]any{"sync_type": "full"}, status: http.StatusInternalServerError, why: "the owner gets past the ownership check and stops at the made-up platform"},
	"GET /api/v1/integrations/accounts/:id/products":    {path: "/integrations/accounts/{account}/products"},
	"GET /api/v1/integrations/accounts/:id/orders":      {path: "/integrations/accounts/{account}/orders"},
	"GET /api/v1/integrations/accounts/:id/logs":        {path: "/integrations/accounts/{account}/logs"},
	"POST /api/v1/integrations/accounts/:id/link":       {path: "/integrations/accounts/{account}/link", body: map[string]any{"product_url": "https://example.test/p"}, status: http.StatusInternalServerError, why: "the owner gets past the ownership check and stops at the made-up platform"},
	"GET /api/v1/integrations/dashboard":                {list: true},
	"GET /api/v1/integrations/oauth/:platform":          {exempt: "builds a URL, reads no stored data"},
	"GET /api/v1/integrations/oauth/:platform/callback": {exempt: "exchanges a code with the platform; TestOAuthConnection checks who may finish it"},

	"POST /api/v1/email/campaigns/:id/submit":  {path: "/email/campaigns/{email-draft}/submit"},
	"POST /api/v1/email/campaigns/:id/approve": {path: "/email/campaigns/{email-waiting}/approve"},
	"POST /api/v1/email/campaigns/:id/reject":  {path: "/email/campaigns/{email-waiting}/reject", body: map[string]any{"reason": "no"}},
	"POST /api/v1/sms/campaigns/:id/submit":  {path: "/sms/campaigns/{sms-draft}/submit"},
	"POST /api/v1/sms/campaigns/:id/approve": {path: "/sms/campaigns/{sms-waiting}/approve"},
	"POST /api/v1/sms/campaigns/:id/reject":  {path: "/sms/campaigns/{sms-waiting}/reject", body: map[string]any{"reason": "no"}},
	"POST /api/v1/social-pub/posts/:id/submit":  {path: "/social-pub/posts/{publish-draft}/submit"},
	"POST /api/v1/social-pub/posts/:id/approve": {path: "/social-pub/posts/{publish-waiting}/approve"},
	"POST /api/v1/social-pub/posts/:id/reject":  {path: "/social-pub/posts/{publish-waiting}/reject", body: map[string]any{"reason": "no"}},
	"POST /api/v1/social/posts/:id/submit":  {path: "/social/posts/{post-draft}/submit"},
	"POST /api/v1/social/posts/:id/approve": {path: "/social/posts/{post-waiting}/approve"},
	"POST /api/v1/social/posts/:id/reject":  {path: "/social/posts/{post-waiting}/reject", body: map[string]any{"reason": "no"}},
	"GET /api/v1/email/campaigns/:id":  {path: "/email/campaigns/{email-campaign}"},
	"PUT /api/v1/email/campaigns/:id":  {path: "/email/campaigns/{email-campaign}", body: map[string]any{"name": "New", "subject": "Hello"}, refs: map[string]string{"list_ids[]": "list"}},
	"PUT /api/v1/sms/campaigns/:id":    {path: "/sms/campaigns/{sms-campaign}", body: map[string]any{"name": "New", "message_template": "Hello"}, refs: map[string]string{"list_id": "sms-list"}},

	"GET /api/v1/email/lists":                   {list: true},
	"POST /api/v1/email/lists":                  {body: map[string]any{"name": "New"}, creates: "email_lists"},
	"GET /api/v1/email/subscribers":             {list: true},
	"POST /api/v1/email/subscribers":            {body: map[string]any{"email": "new@example.test"}, refs: map[string]string{"list_ids[]": "list"}, creates: "email_subscribers"},
	"POST /api/v1/email/subscribers/:id/consent": {path: "/email/subscribers/{subscriber}/consent", body: map[string]any{"source": "form", "wording_version": "v1", "obtained_at": "2026-11-01T09:00:00Z"}},
	"GET /api/v1/email/campaigns":               {list: true},
	"POST /api/v1/email/campaigns":              {body: map[string]any{"name": "New", "subject": "Hello"}, refs: map[string]string{"list_ids[]": "list"}, creates: "email_campaigns"},
	"POST /api/v1/email/campaigns/:id/send":     {path: "/email/campaigns/{email-campaign}/send"},
	"GET /api/v1/email/campaigns/:id/analytics": {path: "/email/campaigns/{email-campaign}/analytics"},
	"POST /api/v1/email/ab-tests":               {body: map[string]any{}, refs: map[string]string{"campaign_id_a": "email-draft", "campaign_id_b": "email-campaign-2"}},
	"GET /api/v1/email/ab-tests":                {list: true},
	"POST /api/v1/email/ab-tests/:id/complete":  {path: "/email/ab-tests/{email-ab-test}/complete"},
	"POST /api/v1/email/track":                  {body: map[string]any{"event_type": "opened"}, refs: map[string]string{"send_id": "send"}, creates: "email_events"},

	"GET /api/v1/social/posts":               {list: true},
	"POST /api/v1/social/posts":              {body: map[string]any{"content": "New", "media_urls": []string{"https://example.test/a.png"}, "hashtags": []string{"new"}}, creates: "social_posts"},
	"POST /api/v1/social/posts/:id/schedule": {path: "/social/posts/{social-post}/schedule", body: map[string]any{"scheduled_time": "2027-01-01T09:00:00Z"}, refs: map[string]string{"account_id": "social-account"}},

	"GET /api/v1/social-pub/oauth/:platform":          {exempt: "builds a URL, reads no stored data"},
	"POST /api/v1/social-pub/connect":                 {exempt: "needs a live answer from Facebook; TestOAuthConnection checks who may finish it"},
	"GET /api/v1/social-pub/accounts":                 {list: true},
	"POST /api/v1/social-pub/accounts/:id/disconnect": {path: "/social-pub/accounts/{publish-account}/disconnect"},
	"GET /api/v1/social-pub/posts":                    {list: true},
	"GET /api/v1/social-pub/posts/scheduled":          {list: true},
	"POST /api/v1/social-pub/posts":                   {body: map[string]any{"content": "New"}, refs: map[string]string{"account_id": "publish-account"}, creates: "social_publish_posts"},
	"POST /api/v1/social-pub/posts/:id/publish":       {path: "/social-pub/posts/{scheduled-post}/publish", status: http.StatusInternalServerError, why: "the owner gets past the ownership check and stops at the made-up platform"},
	"DELETE /api/v1/social-pub/posts/:id":             {path: "/social-pub/posts/{publish-post}"},
	"GET /api/v1/social-pub/posts/:id/analytics":      {path: "/social-pub/posts/{publish-post}/analytics", status: http.StatusInternalServerError, why: "the owner gets past the ownership check and stops at the made-up platform"},

	"GET /api/v1/landing-pages":            {list: true},
	"POST /api/v1/landing-pages":           {body: map[string]any{"name": "New", "slug": "new"}, creates: "landing_pages"},
	"POST /api/v1/landing-pages/:id/leads": {path: "/landing-pages/{page}/leads", body: map[string]any{"email": "lead@example.test"}},

	"GET /api/v1/automation/workflows":  {list: true},
	"POST /api/v1/automation/workflows": {body: map[string]any{"name": "New", "trigger_type": "form_submission"}, creates: "automation_workflows"},

	"GET /api/v1/influencers":            {list: true},
	"POST /api/v1/influencers":           {body: map[string]any{"name": "New", "email": "influencer@example.test", "category": "tech", "niches": []string{"go"}}, creates: "influencers"},
	"POST /api/v1/influencers/campaigns": {body: map[string]any{"name": "New", "campaign_type": "brand_awareness", "budget": 5}, creates: "influencer_campaigns"},

	"GET /api/v1/reporting/overview": {aggregate: true},
	"POST /api/v1/reporting/events":  {body: map[string]any{"event_type": "page_view"}, creates: "analytics_events_unified"},

	"POST /api/v1/budget/periods":                 {body: map[string]any{"name": "New", "period_type": "monthly", "start_date": "2026-11-01", "end_date": "2026-11-30", "total_budget": 10}, creates: "budget_periods"},
	"GET /api/v1/budget/periods":                  {list: true},
	"GET /api/v1/budget/periods/:id":              {path: "/budget/periods/{period}"},
	"POST /api/v1/budget/periods/:id/allocations": {path: "/budget/periods/{period}/allocations", body: map[string]any{"channel": "search", "channel_category": "online", "allocated_amount": 5}},
	"PUT /api/v1/budget/allocations/:id":          {path: "/budget/allocations/{allocation}", body: map[string]any{"allocated_amount": 6}},
	"POST /api/v1/budget/transactions":            {body: map[string]any{"channel": "search", "amount": 5}, refs: map[string]string{"campaign_id": "unified", "allocation_id": "allocation"}, creates: "budget_transactions"},
	"GET /api/v1/budget/transactions":             {list: true},
	"GET /api/v1/budget/alerts":                   {list: true},

	"POST /api/v1/calendar/events":       {body: map[string]any{"event_type": "custom", "title": "New", "start_time": "2026-11-01T09:00:00Z"}, refs: map[string]string{"campaign_id": "unified"}, creates: "marketing_calendar"},
	"GET /api/v1/calendar/events":        {list: true},
	"GET /api/v1/calendar/events/:id":    {path: "/calendar/events/{event}"},
	"PUT /api/v1/calendar/events/:id":    {path: "/calendar/events/{event}", body: map[string]any{"title": "Renamed"}, refs: map[string]string{"campaign_id": "unified"}},
	"DELETE /api/v1/calendar/events/:id": {path: "/calendar/events/{event}"},
	"POST /api/v1/calendar/views":        {body: map[string]any{"name": "New", "view_type": "month"}, creates: "calendar_views"},
	"GET /api/v1/calendar/views":         {list: true},

	"POST /api/v1/approval/workflows":            {body: map[string]any{"name": "New", "trigger_type": "custom", "approval_order": "any"}, creates: "approval_workflows"},
	"GET /api/v1/approval/workflows":             {list: true},
	"POST /api/v1/approval/requests":             {body: map[string]any{"entity_type": "campaign", "entity_id": uuid.NewString(), "title": "New"}, refs: map[string]string{"workflow_id": "workflow"}, creates: "approval_requests"},
	"GET /api/v1/approval/requests":              {list: true},
	"GET /api/v1/approval/requests/:id":          {path: "/approval/requests/{request}"},
	"POST /api/v1/approval/requests/:id/respond": {path: "/approval/requests/{request}/respond", body: map[string]any{"action": "approved", "comments": "ok"}},

	"POST /api/v1/ads/platforms/connect":      {body: map[string]any{"platform": "google_ads", "account_id": "new-account"}, creates: "ad_platforms"},
	"GET /api/v1/ads/platforms":               {list: true},
	"POST /api/v1/ads/campaigns":              {body: map[string]any{"name": "New", "budget": 5, "targeting": map[string]any{}}, refs: map[string]string{"platform_id": "ad-platform", "unified_campaign_id": "unified"}, creates: "ad_campaigns"},
	"GET /api/v1/ads/campaigns":               {list: true},
	"GET /api/v1/ads/campaigns/:id":           {path: "/ads/campaigns/{ad-campaign}"},
	"POST /api/v1/ads/campaigns/:id/sync":     {path: "/ads/campaigns/{ad-campaign}/sync"},
	"POST /api/v1/ads/campaigns/:id/pause":    {path: "/ads/campaigns/{ad-campaign}/pause"},
	"POST /api/v1/ads/campaigns/:id/activate": {path: "/ads/campaigns/{ad-campaign}/activate"},

	"GET /api/v1/sms/lists":               {list: true},
	"POST /api/v1/sms/lists":              {body: map[string]any{"name": "New"}, creates: "sms_lists"},
	"GET /api/v1/sms/subscribers":         {list: true},
	"POST /api/v1/sms/subscribers":        {body: map[string]any{"phone": "+10000000000", "custom_fields": map[string]any{}}, refs: map[string]string{"list_id": "sms-list"}, creates: "sms_subscribers"},
	"GET /api/v1/sms/campaigns":           {list: true},
	"POST /api/v1/sms/campaigns":          {body: map[string]any{"name": "New", "message_template": "Hello"}, refs: map[string]string{"list_id": "sms-list"}, creates: "sms_campaigns"},
	"POST /api/v1/sms/campaigns/:id/send": {path: "/sms/campaigns/{sms-campaign}/send"},
}

// publicRoutes need no token. The tracking ones take the organization from the
// row they name; see TestPublicTracking.
var publicRoutes = map[string]bool{
	"GET /health":                               true,
	"POST /api/v1/auth/register":                true,
	"POST /api/v1/auth/login":                   true,
	"POST /api/v1/auth/refresh":                 true,
	"POST /api/v1/auth/forgot-password":         true,
	"POST /api/v1/auth/reset-password":          true,
	"POST /api/v1/auth/verify-email":            true,
	"GET /api/v1/email/track/open":              true,
	"GET /api/v1/email/track/click":             true,
	"GET /api/v1/email/unsubscribe":             true,
	"POST /api/v1/email/unsubscribe":            true,
	"GET /api/v1/sms/stop":                      true,
	"POST /api/v1/sms/stop":                     true,
	"POST /api/v1/affiliates/track/click":       true,
	"POST /api/v1/affiliates/track/signup":      true,
	"POST /api/v1/affiliates/track/conversion":  true,
}

func TestEveryRouteHasAnIsolationCase(t *testing.T) {
	api := newIsolationAPI(t)
	registered := map[string]bool{}
	for _, route := range api.engine.Routes() {
		key := route.Method + " " + route.Path
		registered[key] = true
		_, covered := routeCases[key]
		if covered == publicRoutes[key] {
			t.Errorf("%s must be in exactly one of routeCases and publicRoutes", key)
		}
		if publicRoutes[key] {
			continue
		}
		path := pathParameter.ReplaceAllString(route.Path, uuid.NewString())
		if got := api.request(t, route.Method, path, "", nil).Code; got != http.StatusUnauthorized {
			t.Errorf("%s without a token: got %d, want 401", key, got)
		}
	}
	for key := range routeCases {
		if !registered[key] {
			t.Errorf("%s has a case but the router does not have it", key)
		}
	}
	for key := range publicRoutes {
		if !registered[key] {
			t.Errorf("%s is listed as public but the router does not have it", key)
		}
	}
}

var pathParameter = regexp.MustCompile(`:[a-z]+`)

var placeholder = regexp.MustCompile(`\{([a-z0-9-]+)\}`)

// fill puts the owner's row IDs into a path.
func fill(t *testing.T, path string, owner *tenant) string {
	return "/api/v1" + placeholder.ReplaceAllStringFunc(path, func(match string) string {
		id := owner.ids[strings.Trim(match, "{}")]
		if id == "" {
			t.Fatalf("no fixture row %s", match)
		}
		return id
	})
}

// payload builds the body with the caller's own rows, except the field named
// foreign, which points at the other tenant's row.
func (c routeCase) payload(t *testing.T, caller, other *tenant, foreign string) any {
	if c.body == nil && c.refs == nil {
		return nil
	}
	body := map[string]any{}
	for name, value := range c.body {
		body[name] = value
	}
	for name, key := range c.refs {
		owner := caller
		if name == foreign {
			owner = other
		}
		id := owner.ids[key]
		if id == "" {
			t.Fatalf("no fixture row %s", key)
		}
		if field, isList := strings.CutSuffix(name, "[]"); isList {
			body[field] = []string{id}
		} else {
			body[name] = id
		}
	}
	return body
}

func TestTenantIsolation(t *testing.T) {
	api := newIsolationAPI(t)
	keys := make([]string, 0, len(routeCases))
	for key := range routeCases {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		c := routeCases[key]
		t.Run(key, func(t *testing.T) {
			if c.exempt != "" {
				t.Log("nothing to isolate: " + c.exempt)
				return
			}
			method, route, _ := strings.Cut(key, " ")
			if c.aggregate {
				api.checkAggregate(t, method, route)
				return
			}
			alpha, beta := api.newTenant(t, "alpha"), api.newTenant(t, "beta")
			if c.list {
				for _, pair := range [][2]*tenant{{alpha, beta}, {beta, alpha}} {
					caller, other := pair[0], pair[1]
					result := api.request(t, method, route, caller.bearer, nil)
					text := result.Body.String()
					if result.Code != http.StatusOK || !caller.isIn(text) {
						t.Errorf("%s does not see its own row: %d %.300s", caller.marker, result.Code, text)
					}
					if other.isIn(text) {
						t.Errorf("LEAK: %s sees rows of %s", caller.marker, other.marker)
					}
				}
				return
			}

			refuse := func(what, path string, body any) {
				t.Helper()
				before := api.fingerprint(t)
				result := api.request(t, method, path, beta.bearer, body)
				if result.Code != http.StatusNotFound {
					t.Errorf("LEAK: %s: got %d, want 404: %.300s", what, result.Code, result.Body)
				}
				if alpha.isIn(result.Body.String()) {
					t.Errorf("LEAK: %s: the answer holds data of %s", what, alpha.marker)
				}
				if changed := changedTables(before, api.fingerprint(t)); len(changed) > 0 {
					t.Errorf("LEAK: %s: changed %v", what, changed)
				}
			}
			// The positive control below runs as beta for a new row and as the
			// owner, alpha, for an existing one. It shows that the 404 above
			// comes from the ownership check and not from a broken request.
			caller, path := beta, route
			if c.path != "" {
				path = fill(t, c.path, alpha)
				refuse("another organization's row", path, c.payload(t, beta, alpha, ""))
			}
			for name := range c.refs {
				ownPath := route
				if c.path != "" {
					ownPath = fill(t, c.path, beta)
				}
				refuse("another organization's "+name, ownPath, c.payload(t, beta, alpha, name))
			}
			if c.path != "" {
				caller = alpha
			}

			owned := func(x *tenant) int {
				if c.creates == "" {
					return 0
				}
				for _, column := range api.columns[c.creates] {
					if column.name == "organization_id" || column.name == "org_id" {
						return api.count(t, "SELECT COUNT(*) FROM "+c.creates+" WHERE "+column.name+" = $1", x.org)
					}
				}
				t.Fatalf("%s has no organization column", c.creates)
				return 0
			}
			kept := func() string {
				if c.keeps == "" {
					return ""
				}
				var rows string
				if err := api.db.QueryRow("SELECT string_agg(r::text, '|' ORDER BY r::text) FROM "+c.keeps+" r WHERE organization_id = $1", alpha.org).Scan(&rows); err != nil {
					t.Fatal(err)
				}
				return rows
			}
			mine, theirs, untouched := owned(beta), owned(alpha), kept()
			result := api.request(t, method, path, caller.bearer, c.payload(t, caller, nil, ""))
			if c.status == 0 && !isSuccess(result.Code) || c.status != 0 && result.Code != c.status {
				t.Errorf("the owner's request: got %d %.300s", result.Code, result.Body)
			}
			if c.creates != "" && (owned(beta) != mine+1 || owned(alpha) != theirs) {
				t.Errorf("the new row in %s does not belong to the caller's organization", c.creates)
			}
			if kept() != untouched {
				t.Errorf("LEAK: the request changed another organization's rows in %s", c.keeps)
			}
		})
	}
}

// checkAggregate compares the answer for an organization before and after
// another one gets data.
func (api *isolationAPI) checkAggregate(t *testing.T, method, route string) {
	t.Helper()
	beta := api.newTenant(t, "beta")
	before := api.request(t, method, route, beta.bearer, nil)
	alpha := api.newTenant(t, "alpha")
	api.exec(t, `UPDATE campaigns SET spent = 999 WHERE id = $1`, alpha.ids["campaign"])
	api.exec(t, `UPDATE affiliates SET total_clicks = 999 WHERE id = $1`, alpha.ids["affiliate"])
	api.insert(t, alpha, "extra", "landing_page_leads", row{"page_id": alpha.ids["page"]})
	api.insert(t, alpha, "extra-notification", "notifications", row{"user_id": alpha.user, "type": "sent", "link": "/sms"})

	after := api.request(t, method, route, beta.bearer, nil)
	other := api.request(t, method, route, alpha.bearer, nil)
	if before.Code != http.StatusOK || other.Code != http.StatusOK {
		t.Fatalf("got %d and %d: %.300s", before.Code, other.Code, before.Body)
	}
	if before.Body.String() != after.Body.String() {
		t.Errorf("LEAK: the numbers moved with another organization's data:\n%s\n%s", before.Body, after.Body)
	}
	if other.Body.String() == after.Body.String() {
		t.Errorf("both organizations get the same numbers, so this proves nothing: %s", after.Body)
	}
}

// Affiliate links and codes are public by design. A tracking call works without
// a token and must only touch the organization of the row it names.
func TestPublicTracking(t *testing.T) {
	api := newIsolationAPI(t)
	alpha, beta := api.newTenant(t, "alpha"), api.newTenant(t, "beta")
	value := func(query, id string) string {
		var text string
		if err := api.db.QueryRow(query, id).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	code := value(`SELECT affiliate_code FROM affiliates WHERE id = $1`, alpha.ids["affiliate"])
	ownLink := value(`SELECT link_code FROM affiliate_links WHERE id = $1`, alpha.ids["link"])
	foreignLink := value(`SELECT link_code FROM affiliate_links WHERE id = $1`, beta.ids["link"])
	referral := value(`SELECT referral_code FROM referrals WHERE id = $1`, alpha.ids["referral"])
	betaRows := func() string {
		return value(`SELECT a::text || l::text FROM affiliates a JOIN affiliate_links l ON l.affiliate_id = a.id WHERE a.id = $1`, beta.ids["affiliate"])
	}
	before := betaRows()

	for _, step := range []struct {
		path string
		body map[string]any
	}{
		{"click", map[string]any{"affiliate_code": code, "link_code": ownLink}},
		{"click", map[string]any{"affiliate_code": code, "link_code": foreignLink}},
		{"signup", map[string]any{"referral_code": referral, "referred_user_id": alpha.user}},
		{"conversion", map[string]any{"referral_code": referral, "order_id": "order-1", "order_amount": 10}},
	} {
		result := api.request(t, http.MethodPost, "/api/v1/affiliates/track/"+step.path, "", step.body)
		if !isSuccess(result.Code) {
			t.Errorf("%s: got %d %s", step.path, result.Code, result.Body)
		}
	}
	if betaRows() != before {
		t.Error("LEAK: tracking for one affiliate changed another organization's rows")
	}

	events := `SELECT COUNT(*) FROM email_events WHERE organization_id = $1`
	mine, theirs := api.count(t, events, alpha.org), api.count(t, events, beta.org)
	api.request(t, http.MethodGet, "/api/v1/email/track/open?send_id="+alpha.ids["send"], "", nil)
	if api.count(t, events, alpha.org) != mine+1 || api.count(t, events, beta.org) != theirs {
		t.Error("an opened mail must be recorded for the organization that sent it")
	}
}

func TestAffiliateRegistration(t *testing.T) {
	api := newIsolationAPI(t)
	alpha := api.newEmptyTenant(t, "alpha")
	result := api.request(t, http.MethodPost, "/api/v1/affiliates/register", alpha.bearer, map[string]any{"website": "https://example.test"})
	if !isSuccess(result.Code) {
		t.Fatalf("got %d %s", result.Code, result.Body)
	}
	if api.count(t, `SELECT COUNT(*) FROM affiliates WHERE user_id = $1 AND organization_id = $2`, alpha.user, alpha.org) != 1 {
		t.Error("the affiliate does not belong to the user's organization")
	}

	// A new organization has nobody but its owner to approve anyone, so the
	// owner starts active. Every other member still waits for approval.
	member := api.newUser(t, "member")
	api.exec(t, `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'member')`, alpha.org, member.user)
	if result := api.request(t, http.MethodPost, "/api/v1/affiliates/register", member.bearer, map[string]any{}); !isSuccess(result.Code) {
		t.Fatalf("got %d %s", result.Code, result.Body)
	}
	for _, x := range []struct{ user, status string }{{alpha.user, "active"}, {member.user, "pending"}} {
		if api.count(t, `SELECT COUNT(*) FROM affiliates WHERE user_id = $1 AND status = $2`, x.user, x.status) != 1 {
			t.Errorf("the affiliate of %s is not %s", x.user, x.status)
		}
	}
}
