package grpc

import (
	"context"
	"errors"
	"fmt"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/listen"
	pb "github.com/bookmarketing/marketing-saas/api-go/pkg/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"net"
	"time"
)

// GRPCServer represents the gRPC server. A call that it does not implement
// answers Unimplemented, through the embedded servers.
type GRPCServer struct {
	pb.UnimplementedCampaignServiceServer
	pb.UnimplementedABTestServiceServer
	pb.UnimplementedAnalyticsServiceServer
	authService      *service.AuthService
	campaignService  *service.CampaignService
	dashboardService *service.DashboardService
}

// NewGRPCServer creates a new gRPC server
func NewGRPCServer(authService *service.AuthService, campaignService *service.CampaignService, dashboardService *service.DashboardService) *GRPCServer {
	return &GRPCServer{
		authService:      authService,
		campaignService:  campaignService,
		dashboardService: dashboardService,
	}
}

// Start starts the gRPC server
func (s *GRPCServer) Start(port string) error {
	lis, err := net.Listen("tcp", listen.Address(port))
	if err != nil {
		return fmt.Errorf("failed to listen: %v", err)
	}

	fmt.Printf("gRPC server started on port %s\n", port)
	return s.newServer().Serve(lis)
}

// newServer registers the services behind the authentication interceptors.
func (s *GRPCServer) newServer() *grpc.Server {
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(s.authenticateUnary),
		grpc.StreamInterceptor(s.authenticateStream),
	)

	pb.RegisterCampaignServiceServer(grpcServer, s)
	pb.RegisterABTestServiceServer(grpcServer, s)
	pb.RegisterAnalyticsServiceServer(grpcServer, s)

	reflection.Register(grpcServer)

	return grpcServer
}

// GetCampaign implements CampaignService.GetCampaign
func (s *GRPCServer) GetCampaign(ctx context.Context, req *pb.GetCampaignRequest) (*pb.CampaignResponse, error) {
	campaign, err := s.campaignService.GetCampaign(ctx, organizationID(ctx), req.Id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "campaign not found")
	}
	if err != nil {
		return nil, err
	}

	return campaignToProto(campaign), nil
}

// ListCampaigns implements CampaignService.ListCampaigns
func (s *GRPCServer) ListCampaigns(ctx context.Context, req *pb.ListCampaignsRequest) (*pb.ListCampaignsResponse, error) {
	campaigns, err := s.campaignService.GetAllCampaigns(ctx, organizationID(ctx), int(req.Limit), int(req.Offset))
	if err != nil {
		return nil, err
	}

	response := &pb.ListCampaignsResponse{
		Total: int32(len(campaigns)),
	}

	for _, c := range campaigns {
		response.Campaigns = append(response.Campaigns, campaignToProto(c))
	}

	return response, nil
}

// DeleteCampaign implements CampaignService.DeleteCampaign
func (s *GRPCServer) DeleteCampaign(ctx context.Context, req *pb.DeleteCampaignRequest) (*pb.DeleteResponse, error) {
	err := s.campaignService.DeleteCampaign(ctx, organizationID(ctx), req.Id)
	if err != nil {
		return &pb.DeleteResponse{Success: false, Message: err.Error()}, nil
	}
	return &pb.DeleteResponse{Success: true, Message: "Campaign deleted successfully"}, nil
}

// PauseCampaign implements CampaignService.PauseCampaign
func (s *GRPCServer) PauseCampaign(ctx context.Context, req *pb.PauseCampaignRequest) (*pb.OperationResponse, error) {
	err := s.campaignService.PauseCampaign(ctx, organizationID(ctx), req.Id)
	if err != nil {
		return &pb.OperationResponse{Success: false, Message: err.Error()}, nil
	}
	return &pb.OperationResponse{Success: true, Message: "Campaign paused successfully"}, nil
}

// ActivateCampaign implements CampaignService.ActivateCampaign
func (s *GRPCServer) ActivateCampaign(ctx context.Context, req *pb.ActivateCampaignRequest) (*pb.OperationResponse, error) {
	err := s.campaignService.ActivateCampaign(ctx, organizationID(ctx), req.Id)
	if err != nil {
		return &pb.OperationResponse{Success: false, Message: err.Error()}, nil
	}
	return &pb.OperationResponse{Success: true, Message: "Campaign activated successfully"}, nil
}

// GetDashboard implements AnalyticsService.GetDashboard
func (s *GRPCServer) GetDashboard(ctx context.Context, req *pb.GetDashboardRequest) (*pb.DashboardResponse, error) {
	dashboard, err := s.dashboardService.GetOverview(ctx, organizationID(ctx))
	if err != nil {
		return nil, err
	}

	response := &pb.DashboardResponse{
		TotalCampaigns:  dashboard.TotalCampaigns,
		ActiveCampaigns: dashboard.ActiveCampaigns,
		TotalSpend:      dashboard.TotalSpend,
		TotalRevenue:    dashboard.TotalRevenue,
		Roi:             dashboard.ROI,
		ConversionRate:  dashboard.ConversionRate,
	}

	for _, channel := range dashboard.TopChannels {
		response.TopChannels = append(response.TopChannels, &pb.ChannelPerformance{
			Name:  channel.Name,
			Value: channel.Value,
		})
	}

	return response, nil
}

func campaignToProto(c *domain.Campaign) *pb.CampaignResponse {
	response := &pb.CampaignResponse{
		Id:                c.ID,
		Name:              c.Name,
		Type:              c.Type,
		Status:            c.Status,
		Budget:            c.Budget,
		Spent:             c.Spent,
		Impressions:       c.Impressions,
		Clicks:            c.Clicks,
		Conversions:       c.Conversions,
		Ctr:               c.CTR(),
		ConversionRate:    c.ConversionRate(),
		BudgetUtilization: c.BudgetUtilization(),
		StartDate:         c.StartDate.Format(time.RFC3339),
		CreatedAt:         c.CreatedAt.Format(time.RFC3339),
		UpdatedAt:         c.UpdatedAt.Format(time.RFC3339),
	}
	if c.EndDate != nil {
		end := c.EndDate.Format(time.RFC3339)
		response.EndDate = &end
	}
	return response
}
