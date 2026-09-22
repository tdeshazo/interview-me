package embeddings

import (
	"context"
	"errors"
	"fmt"

	"github.com/tdeshazo/interview-me/internal/embeddings/pb"
)

var ErrMissingGRPCClient = errors.New("missing embeddings gRPC client")

// EmbedGRPC sends a gRPC request to the embeddings service and returns embeddings.
func EmbedGRPC(ctx context.Context, client pb.EmbeddingServiceClient, embedRequest EmbedRequest) (EmbedResponse, error) {
	if client == nil {
		return EmbedResponse{}, ErrMissingGRPCClient
	}

	if len(embedRequest.Texts) == 0 {
		return EmbedResponse{}, ErrMissingTexts
	}

	batchSize, err := intToInt32(embedRequest.BatchSize)
	if err != nil {
		return EmbedResponse{}, fmt.Errorf("invalid batch size: %w", err)
	}

	grpcRequest := &pb.EmbedRequest{
		Texts:     embedRequest.Texts,
		Normalize: &embedRequest.Normalize,
		BatchSize: &batchSize,
	}

	if embedRequest.MaxLength != nil {
		maxLength, err := intToInt32(*embedRequest.MaxLength)
		if err != nil {
			return EmbedResponse{}, fmt.Errorf("invalid max length: %w", err)
		}

		grpcRequest.MaxLength = &maxLength
	}

	grpcResponse, err := client.Embed(ctx, grpcRequest)
	if err != nil {
		return EmbedResponse{}, fmt.Errorf("send embeddings gRPC request: %w", err)
	}

	if grpcResponse == nil {
		return EmbedResponse{}, errors.New("decode embeddings gRPC response: nil response")
	}

	embeddings := make([][]float32, len(grpcResponse.GetEmbeddings()))
	for index, embedding := range grpcResponse.GetEmbeddings() {
		embeddings[index] = append([]float32(nil), embedding.GetValues()...)
	}

	return EmbedResponse{
		Model:      grpcResponse.GetModel(),
		Dim:        int(grpcResponse.GetDim()),
		Embeddings: embeddings,
	}, nil
}

func intToInt32(value int) (int32, error) {
	converted := int32(value)
	if int(converted) != value {
		return 0, fmt.Errorf("%d is out of int32 range", value)
	}

	return converted, nil
}
