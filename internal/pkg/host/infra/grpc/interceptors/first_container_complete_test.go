package interceptors

import (
	"context"
	"testing"

	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	grpc_mock "github.com/spaulg/solo/test/mocks/grpc"
)

func TestFirstPreExecuteCompleteTestSuite(t *testing.T) {
	suite.Run(t, new(FirstPreExecuteCompleteTestSuite))
}

type FirstPreExecuteCompleteTestSuite struct {
	suite.Suite
}

func (t *FirstPreExecuteCompleteTestSuite) TestSuccessfulFirstPreExecuteCompleteUnaryInterceptor() {
	expectedFirstPreExecuteComplete := "true"
	md := metadata.MD{}
	md.Set(workflowcommon.FirstPreExecuteContainer.String()+"_complete", expectedFirstPreExecuteComplete)
	ctx := metadata.NewIncomingContext(context.Background(), md)

	info := &grpc.UnaryServerInfo{}
	req := new(interface{})
	expectedResult := new(interface{})

	interceptor := NewFirstContainerCompleteInterceptor()
	result, err := interceptor.FirstContainerCompleteUnaryInterceptor(ctx, req, info, func(ctx context.Context, _ any) (any, error) {
		firstPreExecuteComplete, ok := ctx.Value(FirstContainerComplete(workflowcommon.FirstPreExecuteContainer)).(string)

		t.True(ok)
		t.Equal(expectedFirstPreExecuteComplete, firstPreExecuteComplete)

		return expectedResult, nil
	})

	t.Equal(expectedResult, result)
	t.NoError(err)
}

func (t *FirstPreExecuteCompleteTestSuite) TestFirstPreExecuteCompleteUnaryInterceptorWithMetadataLoadError() {
	ctx := context.Background()

	info := &grpc.UnaryServerInfo{}
	req := new(interface{})
	expectedResult := new(interface{})

	interceptor := NewFirstContainerCompleteInterceptor()
	_, err := interceptor.FirstContainerCompleteUnaryInterceptor(ctx, req, info, func(_ context.Context, _ any) (any, error) {
		return expectedResult, nil
	})

	t.ErrorContains(err, "failed to load metadata from incoming context")
}

func (t *FirstPreExecuteCompleteTestSuite) TestSuccessfulFirstPreExecuteCompleteStreamInterceptor() {
	expectedFirstPreExecuteComplete := "true"
	md := metadata.MD{}
	md.Set(workflowcommon.FirstPreExecuteContainer.String()+"_complete", expectedFirstPreExecuteComplete)
	ctx := metadata.NewIncomingContext(context.Background(), md)

	info := &grpc.StreamServerInfo{}
	srv := new(interface{})

	ss := &grpc_mock.MockServerStream{}
	ss.On("Context").Return(ctx)

	interceptor := NewFirstContainerCompleteInterceptor()
	err := interceptor.FirstContainerCompleteStreamInterceptor(srv, ss, info, func(_ any, stream grpc.ServerStream) error {
		firstPreExecuteComplete, ok := stream.Context().Value(FirstContainerComplete(workflowcommon.FirstPreExecuteContainer)).(string)

		t.True(ok)
		t.Equal(expectedFirstPreExecuteComplete, firstPreExecuteComplete)

		return nil
	})

	t.NoError(err)
	ss.AssertExpectations(t.T())
}

func (t *FirstPreExecuteCompleteTestSuite) TestFirstPreExecuteCompleteStreamInterceptorWithMetadataLoadError() {
	ctx := context.Background()

	info := &grpc.StreamServerInfo{}
	srv := new(interface{})

	ss := &grpc_mock.MockServerStream{}
	ss.On("Context").Return(ctx)

	interceptor := NewFirstContainerCompleteInterceptor()
	err := interceptor.FirstContainerCompleteStreamInterceptor(srv, ss, info, func(_ any, _ grpc.ServerStream) error {
		return nil
	})

	t.ErrorContains(err, "failed to load metadata from incoming context")
	ss.AssertExpectations(t.T())
}
