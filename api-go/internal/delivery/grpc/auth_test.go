package grpc

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	httpDelivery "github.com/bookmarketing/marketing-saas/api-go/internal/delivery/http"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/repository"
	"github.com/bookmarketing/marketing-saas/api-go/internal/testdb"
	pb "github.com/bookmarketing/marketing-saas/api-go/pkg/grpc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// The gRPC server reads the same data as the HTTP API, so it has the same rules.
func TestCallsAreLimitedToTheCallersOrganization(t *testing.T) {
	signingKey := uuid.NewString()
	t.Setenv("JWT_SECRET", signingKey)
	db := testdb.Open(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	user := func(organization string) context.Context {
		id := uuid.NewString()
		exec(`INSERT INTO users (id, email, password_hash) VALUES ($1, $2, $3)`, id, id+"@example.test", uuid.NewString())
		if organization != "" {
			exec(`INSERT INTO organizations (id, name, slug) VALUES ($1, 'Example', $2)`, organization, organization)
			exec(`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')`, organization, id)
		}
		signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id": id, "email": id + "@example.test", "role": "user", "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString([]byte(signingKey))
		if err != nil {
			t.Fatal(err)
		}
		return metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer "+signed)
	}
	alphaOrg, betaOrg, campaign := uuid.NewString(), uuid.NewString(), uuid.NewString()
	alpha, beta, nobody := user(alphaOrg), user(betaOrg), user("")
	exec(`INSERT INTO campaigns (id, organization_id, name, type, status, start_date) VALUES ($1, $2, 'Alpha', 'Email', 'active', NOW())`, campaign, alphaOrg)

	server := NewGRPCServer(httpDelivery.NewRouter(db).AuthService(),
		service.NewCampaignService(repository.NewCampaignRepository(db)),
		service.NewDashboardService(repository.NewDashboardRepository(db))).newServer()
	listener := bufconn.Listen(1 << 20)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	campaigns, analytics := pb.NewCampaignServiceClient(connection), pb.NewAnalyticsServiceClient(connection)

	for name, check := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"no token":             {context.Background(), codes.Unauthenticated},
		"bad token":            {metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer nonsense"), codes.Unauthenticated},
		"no organization":      {nobody, codes.PermissionDenied},
		"another organization": {beta, codes.NotFound},
		"owner":                {alpha, codes.OK},
	} {
		if _, err := campaigns.GetCampaign(check.ctx, &pb.GetCampaignRequest{Id: campaign}); status.Code(err) != check.want {
			t.Errorf("%s: got %v, want %v", name, err, check.want)
		}
	}
	stream, err := analytics.StreamMetrics(context.Background(), &pb.StreamMetricsRequest{})
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("a stream without a token: got %v", err)
	}

	stored := func() string {
		var value string
		if err := db.QueryRow(`SELECT COALESCE((SELECT status FROM campaigns WHERE id = $1), 'deleted')`, campaign).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if answer, err := campaigns.PauseCampaign(beta, &pb.PauseCampaignRequest{Id: campaign}); err != nil || answer.Success {
		t.Errorf("pause by another organization: %v %v", answer, err)
	}
	if answer, err := campaigns.DeleteCampaign(beta, &pb.DeleteCampaignRequest{Id: campaign}); err != nil || answer.Success {
		t.Errorf("delete by another organization: %v %v", answer, err)
	}
	if stored() != "active" {
		t.Errorf("LEAK: another organization changed the campaign: %s", stored())
	}
	for ctx, want := range map[context.Context]int64{alpha: 1, beta: 0} {
		list, err := campaigns.ListCampaigns(ctx, &pb.ListCampaignsRequest{Limit: 10})
		if err != nil || int64(list.Total) != want {
			t.Errorf("list: got %v %v, want %d", list, err, want)
		}
		dashboard, err := analytics.GetDashboard(ctx, &pb.GetDashboardRequest{})
		if err != nil || dashboard.TotalCampaigns != want {
			t.Errorf("dashboard: got %v %v, want %d", dashboard, err, want)
		}
	}
	if got, err := campaigns.GetCampaign(alpha, &pb.GetCampaignRequest{Id: campaign}); err != nil || got.Id != campaign || got.Name == "" || got.Status != "active" || got.StartDate == "" {
		t.Errorf("the answer must hold the campaign: %v %v", got, err)
	}
	if _, err := campaigns.CreateCampaign(alpha, &pb.CreateCampaignRequest{Name: "New"}); status.Code(err) != codes.Unimplemented {
		t.Errorf("a call that stores nothing must not report success: %v", err)
	}
	if answer, err := campaigns.PauseCampaign(alpha, &pb.PauseCampaignRequest{Id: campaign}); err != nil || !answer.Success || stored() != "paused" {
		t.Errorf("pause by the owner: %v %v", answer, err)
	}
}
