package server

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/encoding/protojson"

	genericoptions "github.com/kart-io/gokit/pkg/options"
)

// GRPCGatewayServer 代表一个 GRPC 网关服务器.
type GRPCGatewayServer struct {
	srv *http.Server
}

// NewGRPCGatewayServer 创建一个新的 GRPC 网关服务器实例.
func NewGRPCGatewayServer(
	insecureOptions *genericoptions.InsecureServingOptions,
	grpcOptions *genericoptions.GRPCOptions,
	secureOptions *genericoptions.SecureServingOptions,
	registerHandler func(mux *runtime.ServeMux, conn *grpc.ClientConn) error,
) (*GRPCGatewayServer, error) {
	var tlsConfig *tls.Config
	if secureOptions != nil && secureOptions.Enabled {
		tlsConfig = secureOptions.MustTLSConfig()
		tlsConfig.InsecureSkipVerify = true
	}

	dialOptions := []grpc.DialOption{
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff:           backoff.DefaultConfig,
			MinConnectTimeout: 10 * time.Second,
		}),
	}
	if tlsConfig != nil {
		dialOptions = append(dialOptions, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)))
	} else {
		dialOptions = append(dialOptions, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.NewClient(grpcOptions.Addr, dialOptions...)
	if err != nil {
		slog.Error("failed to dial context", "error", err)
		return nil, err
	}

	gwmux := runtime.NewServeMux(runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
		MarshalOptions: protojson.MarshalOptions{
			// 设置序列化 protobuf 数据时，枚举类型的字段以数字格式输出.
			UseEnumNumbers: true,
		},
	}))
	if err := registerHandler(gwmux, conn); err != nil {
		slog.Error("failed to register handler", "error", err)
		return nil, err
	}

	return &GRPCGatewayServer{
		srv: &http.Server{
			Addr:      insecureOptions.Addr,
			Handler:   gwmux,
			TLSConfig: tlsConfig,
		},
	}, nil
}

// Run 启动 GRPC 网关服务器并阻塞直到服务器停止或出错.
func (s *GRPCGatewayServer) Run(ctx context.Context) error {
	slog.Info("start to listening the incoming requests", "protocol", protocolName(s.srv), "addr", s.srv.Addr)
	serveFn := func() error { return s.srv.ListenAndServe() }
	if s.srv.TLSConfig != nil {
		serveFn = func() error { return s.srv.ListenAndServeTLS("", "") }
	}

	if err := serveFn(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("failed to serve HTTP(s) server", "error", err)
		return err
	}
	return nil
}

// GracefulStop 优雅地关闭 GRPC 网关服务器.
func (s *GRPCGatewayServer) GracefulStop(ctx context.Context) error {
	slog.Info("gracefully stop HTTP(s) server")
	if err := s.srv.Shutdown(ctx); err != nil {
		slog.Error("http(s) server forced to shutdown", "error", err)
		return err
	}
	return nil
}
