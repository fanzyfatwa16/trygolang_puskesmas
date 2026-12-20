package notification

import (
	"GoLang/internal/contract"
	"GoLang/internal/pb/notificationv1"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"regexp"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCPolicy: event dikirim atas nama petugas yang menjalankan aksinya.
var GRPCPolicy = grpcx.Policy{
	notificationv1.NotificationService_PublishEvent_FullMethodName: {
		middleware.RoleAdmin, middleware.RolePetugas, middleware.RolePerawat, middleware.RoleDokter,
	},
}

// knownEvents: hanya jenis event ini yang diteruskan ke petugas.
var knownEvents = map[string]bool{
	contract.EventVisitRegistered: true, contract.EventTTVDone: true,
	contract.EventVisitExamined: true, contract.EventMedicalRecordFinalized: true,
}

var queueCodeFormat = regexp.MustCompile(`^[A-Z]-[0-9]{3,4}$`)

const maxMessageLength = 200

// GRPCServer melayani panggilan PublishEvent dari visit-svc dan medical-svc.
type GRPCServer struct {
	notificationv1.UnimplementedNotificationServiceServer
	hub *Hub
}

// NewGRPCServer membuat GRPCServer.
func NewGRPCServer(hub *Hub) *GRPCServer {
	return &GRPCServer{hub: hub}
}

// PublishEvent memeriksa isi event, lalu meneruskannya ke Puskesmas dari metadata x-tenant-id.
func (s *GRPCServer) PublishEvent(ctx context.Context, req *notificationv1.PublishEventRequest) (*notificationv1.PublishEventResponse, error) {
	if !knownEvents[req.GetEvent()] {
		return nil, status.Error(codes.InvalidArgument, "jenis event tidak dikenal")
	}
	if req.GetMessage() == "" || utf8.RuneCountInString(req.GetMessage()) > maxMessageLength {
		return nil, status.Errorf(codes.InvalidArgument, "message wajib diisi, maksimal %d karakter", maxMessageLength)
	}
	if _, err := validator.ValidateUUID(req.GetVisitId()); err != nil {
		return nil, status.Error(codes.InvalidArgument, "visit_id wajib berupa UUID")
	}
	if q := req.GetQueueCode(); q != "" && !queueCodeFormat.MatchString(q) {
		return nil, status.Error(codes.InvalidArgument, "format queue_code tidak valid")
	}
	delivered := s.hub.Publish(grpcx.TenantID(ctx), Event{
		Event: req.GetEvent(), Message: req.GetMessage(), VisitID: req.GetVisitId(), QueueCode: req.GetQueueCode(),
	})
	return &notificationv1.PublishEventResponse{Delivered: int32(delivered)}, nil
}
