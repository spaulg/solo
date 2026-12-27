package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"github.com/spaulg/solo/internal/pkg/common/infra/grpc/services"
	"github.com/spaulg/solo/internal/pkg/host/infra/certificate"
	"github.com/spaulg/solo/internal/pkg/host/infra/certificate/self_signed"
	"github.com/spaulg/solo/test/mocks/host/infra/container"
)

const testServerName = "solo.test"

func TestAsynchronousServerTestSuite(t *testing.T) {
	suite.Run(t, new(AsynchronousServerTestSuite))
}

type AsynchronousServerTestSuite struct {
	suite.Suite

	mockOrchestrator  *container.MockOrchestrator
	serverCredentials credentials.TransportCredentials
	clientCredentials credentials.TransportCredentials
}

// slowWorkflowServer has a handler that takes a while to return once its stream
// has been cancelled.
type slowWorkflowServer struct {
	services.UnimplementedWorkflowServer

	started  chan struct{}
	returned atomic.Bool
}

func (t *slowWorkflowServer) RunWorkflowStream(
	stream grpc.BidiStreamingServer[services.RunWorkflowStreamRequest, services.WorkflowStreamResponse],
) error {
	close(t.started)
	<-stream.Context().Done()

	time.Sleep(100 * time.Millisecond)
	t.returned.Store(true)

	return stream.Context().Err()
}

func (t *AsynchronousServerTestSuite) SetupTest() {
	t.mockOrchestrator = &container.MockOrchestrator{}
	t.mockOrchestrator.On("GetHostGatewayHostname").Return(testServerName)
	t.mockOrchestrator.On("ResolveContainerNameFromMetadata", mock.Anything).Return("test_project-php-1", "php-1", nil)

	certificateAuthority, err := self_signed.NewCertificateAuthority()
	t.Require().NoError(err)

	serverCertificate, err := certificateAuthority.GenerateCertificate(
		certificate.WithCommonName(testServerName),
		certificate.WithDNSNames([]string{testServerName}),
		certificate.WithDuration(time.Hour),
		certificate.WithKeyUsage(x509.KeyUsageDigitalSignature),
		certificate.WithExtKeyUsage([]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}),
	)
	t.Require().NoError(err)

	clientCertificate, err := certificateAuthority.GenerateCertificate(
		certificate.WithCommonName("service:php"),
		certificate.WithDuration(time.Hour),
		certificate.WithKeyUsage(x509.KeyUsageDigitalSignature),
		certificate.WithExtKeyUsage([]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}),
	)
	t.Require().NoError(err)

	caPool := x509.NewCertPool()
	caPool.AddCert(certificateAuthority.GetCACertificate().Leaf)

	t.serverCredentials = credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{*serverCertificate},
		ClientCAs:    caPool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS13,
	})

	t.clientCredentials = credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{*clientCertificate},
		RootCAs:      caPool,
		ServerName:   testServerName,
		MinVersion:   tls.VersionTLS13,
	})
}

func (t *AsynchronousServerTestSuite) TestStop_WaitsForRunningHandler() {
	workflowServer := &slowWorkflowServer{started: make(chan struct{})}
	server := NewAsynchronousServer(t.mockOrchestrator, 0, t.T().TempDir(), t.serverCredentials, workflowServer)
	t.Require().NoError(server.Start())

	client, err := grpc.NewClient(
		fmt.Sprintf("127.0.0.1:%d", atomic.LoadUint32(&server.port)),
		grpc.WithTransportCredentials(t.clientCredentials),
	)
	t.Require().NoError(err)

	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err = services.NewWorkflowClient(client).RunWorkflowStream(ctx)
	t.Require().NoError(err)

	select {
	case <-workflowServer.started:
	case <-ctx.Done():
		t.FailNow("Handler did not start")
	}

	server.Stop()

	t.True(workflowServer.returned.Load(), "Stop returned while a handler was still running")
}
