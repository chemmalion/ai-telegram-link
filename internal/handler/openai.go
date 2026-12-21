package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
	"github.com/openai/openai-go/v2/responses"
)

// AIClient defines the OpenAI operations required by Handler.
type AIClient interface {
	CreateResponse(ctx context.Context, params responses.ResponseNewParams) (string, error)
	TranscribeAudio(ctx context.Context, r io.Reader) (string, error)
}

// OpenAIClient implements AIClient using a reusable OpenAI API client.
type OpenAIClient struct {
	client openai.Client
}

var _ AIClient = (*OpenAIClient)(nil)

// NewOpenAIClient constructs a reusable OpenAIClient with the supplied API key.
func NewOpenAIClient(apiKey string) (*OpenAIClient, error) {
	cleanKey := strings.TrimSpace(apiKey)
	if cleanKey == "" {
		return nil, errors.New("handler: OpenAI API key is required")
	}
	return &OpenAIClient{
		client: openai.NewClient(option.WithAPIKey(cleanKey)),
	}, nil
}

// CreateResponse sends a Responses API request and returns its output text.
func (c *OpenAIClient) CreateResponse(ctx context.Context, params responses.ResponseNewParams) (string, error) {
	resp, err := c.client.Responses.New(ctx, params)
	if err != nil {
		return "", err
	}
	return resp.OutputText(), nil
}

// TranscribeAudio transcribes audio content from r using Whisper.
func (c *OpenAIClient) TranscribeAudio(ctx context.Context, r io.Reader) (string, error) {
	tResp, err := c.client.Audio.Transcriptions.New(ctx, openai.AudioTranscriptionNewParams{
		File:  r,
		Model: openai.AudioModelWhisper1,
	})
	if err != nil {
		return "", err
	}
	return tResp.Text, nil
}

var (
	// ErrMediaTooLarge reports that a downloaded media payload exceeded the configured byte limit.
	ErrMediaTooLarge = errors.New("media exceeds size limit")
	errMediaRead     = errors.New("read media body")
)

// HTTPStatusError reports a non-200 HTTP response when fetching media.
type HTTPStatusError struct {
	StatusCode int
}

// Error implements the error interface.
func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("unexpected HTTP status %d", e.StatusCode)
}

// MediaFetcher downloads bounded remote media payloads.
type MediaFetcher interface {
	Fetch(ctx context.Context, url string, maxBytes int64) ([]byte, error)
}

// HTTPMediaFetcher downloads remote media using an injected *http.Client with strict size bounds.
type HTTPMediaFetcher struct {
	client *http.Client
}

var _ MediaFetcher = (*HTTPMediaFetcher)(nil)

// NewHTTPMediaFetcher creates an HTTPMediaFetcher using client (or a default timeout client if nil).
func NewHTTPMediaFetcher(client *http.Client) *HTTPMediaFetcher {
	if client == nil {
		client = &http.Client{Timeout: audioHTTPTimeout}
	}
	return &HTTPMediaFetcher{client: client}
}

// Fetch downloads url using ctx, enforcing HTTP 200 status and maxBytes size limit.
func (f *HTTPMediaFetcher) Fetch(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode}
	}
	if maxBytes > 0 && resp.ContentLength > maxBytes {
		return nil, ErrMediaTooLarge
	}

	var reader io.Reader = resp.Body
	if maxBytes > 0 {
		reader = io.LimitReader(resp.Body, maxBytes+1)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errMediaRead, err)
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return nil, ErrMediaTooLarge
	}
	return data, nil
}

func reasoningEffortToConst(val string) openai.ReasoningEffort {
	switch val {
	case "minimal":
		return openai.ReasoningEffortMinimal
	case "low":
		return openai.ReasoningEffortLow
	case "high":
		return openai.ReasoningEffortHigh
	default:
		return openai.ReasoningEffortMedium
	}
}
