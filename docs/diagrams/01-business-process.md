# 01 — Business process (As-Is / To-Be)

BookMarketing (repo `marketing-campaign-platform`) คือ dashboard รวมงาน marketing สำหรับทีมเล็กหรือ solopreneur (`PRODUCT.md` §Who this is for)
ยัง **ไม่มี deployment** ใดเลย (`specs/001-next16-ci-sentry/spec.md` §5) ภาพ As-Is จึงเป็น process ที่โค้ดรองรับเมื่อรันในเครื่อง (`npm run dev` / `docker/docker-compose.yml`) ไม่ใช่การใช้งานจริงของลูกค้า

Last reviewed: 2026-11-27 · commit `6c9d03e`

## As-Is — campaign lifecycle ที่โค้ดรองรับวันนี้

```mermaid
flowchart TD
  A(["Marketer opens dashboard"]) --> B{"Has account?"}
  B -->|"no"| C["POST /api/v1/auth/register: role user, JWT 24 h + refresh 7 d"]
  B -->|"yes"| D["POST /api/v1/auth/login"]
  C --> E["Verification email sent in background via EMAIL_PROVIDER, default stub"]
  C --> F["Dashboard home: GET /api/v1/dashboard"]
  D --> F
  F --> G{"Which campaign model?"}
  G -->|"classic"| H["Create campaign in campaigns, status draft, org = hard-coded demo org"]
  H --> H2["Activate or pause: POST /campaigns/:id/activate or /pause"]
  G -->|"unified"| U1["Create unified campaign, status draft, org from JWT = empty string"]
  U1 --> U2["Submit: approval_status pending, also the DB default"]
  U2 --> U3{"Any logged-in user approves or rejects"}
  U3 -->|"approve"| U4["approval_status approved"]
  U3 -->|"reject"| U5["approval_status rejected + reason"]
  F --> X{"Execute on a channel, admin role only"}
  X -->|"email"| X1["POST /email/campaigns/:id/send: loop over active subscribers, SendEmail per recipient"]
  X -->|"sms"| X2["POST /sms/campaigns/:id/send: Twilio if configured, otherwise refused, nothing marked as sent"]
  X -->|"ppc"| X3["Create or sync ad campaigns in ad_campaigns"]
  X1 --> T["Public pixel and click tracking: /email/track/open, /email/track/click"]
  F --> R["Research: SEO, competitors, analytics from api-python"]
  R --> R2{"SEO source configured?"}
  R2 -->|"no"| R3["503, the page says no source is connected"]
  R2 -->|"yes"| R4["GSC, Ahrefs or SEMrush APIs"]
  F --> Y["Measure: analytics summary, channels, funnel: totals of the campaigns in PostgreSQL"]
```

Sources: `api-go/internal/delivery/http/router.go`, `api-go/internal/delivery/http/auth_handler.go`, `api-go/internal/application/service/auth_service.go`, `api-go/internal/delivery/http/campaign_handler.go` , `api-go/internal/delivery/http/organization.go`, `api-go/internal/delivery/http/unified_campaign_handler.go`, `api-go/internal/infrastructure/repository/unified_campaign_repository.go`, `api-go/internal/application/service/email_campaign_service.go`, `api-go/internal/application/service/sms_service.go`, `api-go/internal/application/service/email_factory.go`, `api-python/app/api/seo.py`, `api-python/app/services/seo_data_sources.py`, `api-python/app/services/analytics_service.py`, `PRODUCT.md`

ข้อสังเกตจากโค้ด

- ทุก handler ใช้ org ของผู้เรียกจาก `organizationID(c)` ซึ่ง `AuthMiddleware` หาจาก `organization_members` ทุก request (ไม่รับจาก client); ไม่มี org = 403, id ของ org อื่น = 404
- Approve/reject unified campaign ไม่มี role check: user ที่ login แล้วทุกคนเรียกได้ (`router.go` group `unified` ไม่มี `AdminOnlyMiddleware`)
- Approval workflow แยก (`/approval/requests/:id/respond`) ตัดสินผลตาม `approval_order` `any` / `sequential` / `parallel` (`approval_service.go`) แต่ไม่ผูกกับ `unified-campaigns/:id/submit` (สอง flow ไม่เรียกกัน)
- ตัวเลข analytics และ dashboard รวมจากตารางแคมเปญของ org เท่านั้น ไม่มีค่าประมาณ; รายได้มีเฉพาะที่บันทึกใน `unified_campaignes.revenue` (`revenue_recorded: false` = ไม่ทราบ ไม่ใช่ศูนย์)

## To-Be

แหล่ง To-Be ที่มีใน repo: `PRODUCT.md` §Next improvements และ `specs/` (SPEC-001 ทำเสร็จแล้ว ไม่มี spec ใหม่) ไม่มี `docs/UPGRADE-PLAN.md` และ GitHub issues

```mermaid
flowchart TD
  A(["Register creates user, org and membership (done)"]) --> D["AuthMiddleware resolves the org from organization_members (done)"]
  D --> E["Product decision: invitations, several orgs per user, org roles"]
  E --> F["go test and vitest smoke for auth, campaigns, SEO unwrap"]
  F --> G["api-python runs on a Python 3.11 Docker target"]
  G --> H{"Owner: deploy this dashboard or correct the registry live_url"}
```

Sources: `PRODUCT.md` §Next improvements, §Trust boundaries, `specs/001-next16-ci-sentry/spec.md` §5 Known gaps

## Gap

| ID | As-Is → To-Be | Status | Owner | Evidence |
|---|---|---|---|---|
| G1 | org ใน handler เคยเป็น demo org คงที่หรือ `""` → org จริงจาก membership | done | claude | `middleware.go`, `017_tenant_isolation.up.sql`, `tenant_isolation_test.go`; การเชิญสมาชิกและสลับ org ยังไม่มี (`PRODUCT.md` Next improvements ข้อ 1) |
| G2 | smoke test auth + campaigns + SEO unwrap มีน้อย (Go มีไฟล์ test เดียว) → `go test` และ vitest smoke ครอบคลุม | doing | claude | `PRODUCT.md` Next improvements ข้อ 2; `web/tests/` (health, csv, sentry เท่านั้น) |
| G3 | api-python ใช้ Python 3.11 Docker target | done | claude | `api-python/Dockerfile` (`python:3.11-slim`) |
| G4 | dashboard ยังไม่ deploy → deploy หรือแก้ registry `live_url` | decide | owner | `specs/001-next16-ci-sentry/spec.md` §5 |
| G5 | classic `campaigns` กับ unified campaigns แยกกัน, approval workflow แยกจาก unified submit → ไม่มี To-Be ที่เขียนไว้ | decide | owner | ไม่มีเอกสาร (ดู Open questions) |
| G6 | approve/reject unified campaign ไม่มี role check → ไม่มี To-Be ที่เขียนไว้ | decide | owner | `api-go/internal/delivery/http/router.go` (group `unified`) |

## Open questions

- To-Be ของ campaign process ทั้งเส้น (ใครอนุมัติ, ใช้ classic หรือ unified เป็นหลัก, จะรวม approval workflow เข้ากับ unified submit หรือไม่) ไม่มีเอกสาร: ต้องให้ owner ตัดสิน
- จะ deploy dashboard นี้หรือไม่ (`bookmarketing.bookchaowalit.com` ไม่ resolve; `marketing.bookchaowalit.com` เป็นของ repo `marketing-bookmarketing-web`)
- Classic `campaigns` กับ unified campaigns จะเก็บไว้ทั้งคู่หรือรวมเป็นอันเดียว (G5)
