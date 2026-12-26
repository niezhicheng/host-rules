package core

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hostrules/pkg/agentstream"
	"hostrules/server/global"
	"hostrules/server/initialize"
	hostruleService "hostrules/server/service/hostrule"
	"hostrules/server/transport"

	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// ErrRestart tells main to replace the process after a database switch.
var ErrRestart = errors.New("restart after database switch")

// RunServer serves the admin API and the agent gRPC stream on one listener.
func RunServer() error {
	router := initialize.Routers()
	streams := grpc.NewServer(grpc.MaxRecvMsgSize(64<<10), grpc.MaxSendMsgSize(64<<10))
	agentstream.RegisterControlServer(streams, &transport.Control{})
	defer streams.Stop()

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)
	protocols.SetUnencryptedHTTP2(true)
	system := global.GVA_CONFIG.System
	server := &http.Server{
		Addr:              system.Addr,
		Handler:           transport.Multiplex(router, streams),
		Protocols:         protocols,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      85 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if pool := hostruleService.IdentityPool(); pool != nil {
		// 页面不携带客户端证书；gRPC 和 Agent 接口在业务层要求出示主机证书。
		server.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			ClientCAs:  pool,
			ClientAuth: tls.VerifyClientCertIfGiven,
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() {
		global.GVA_LOG.Info("server run success", zap.String("address", system.Addr), zap.Bool("tls", system.TLSCert != ""))
		if system.TLSCert != "" {
			done <- server.ListenAndServeTLS(system.TLSCert, system.TLSKey)
			return
		}
		done <- server.ListenAndServe()
	}()

	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		streams.Stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	case <-global.RestartSignal():
		streams.Stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return err
		}
		return ErrRestart
	}
}
