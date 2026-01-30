package googlespeech

import (
	"context"
	"fmt"
	"io"
	"log"
	"sync"

	speech "cloud.google.com/go/speech/apiv2"
	"cloud.google.com/go/speech/apiv2/speechpb"
	"google.golang.org/api/option"
)

const (
	// DefaultModel for fast real-time transcription
	DefaultModel = "short"
	// DefaultLanguage is the default language for transcription
	DefaultLanguage = "en-US"
	// DefaultRegion is the default region for the Speech API
	DefaultRegion = "us"
	// MaxAudioChunkSize is the maximum size of audio chunks that Google accepts (25.6 KB)
	MaxAudioChunkSize = 25600
)

// TranscriptResult represents a transcription result from the streaming API
type TranscriptResult struct {
	Text      string  `json:"text"`
	IsFinal   bool    `json:"is_final"`
	Stability float32 `json:"stability,omitempty"`
}

// StreamingConfig holds configuration for streaming recognition
type StreamingConfig struct {
	// ProjectID is the Google Cloud project ID
	ProjectID string
	// Region is the Google Cloud region (default: "us")
	Region string
	// Model is the speech recognition model (default: "short")
	Model string
	// LanguageCodes is the list of language codes to recognize (default: ["en-US"])
	LanguageCodes []string
	// InterimResults enables interim (partial) results
	InterimResults bool
	// EnableVoiceActivityEvents enables voice activity detection events
	EnableVoiceActivityEvents bool
}

// DefaultStreamingConfig returns a default streaming configuration
func DefaultStreamingConfig(projectID string) *StreamingConfig {
	return &StreamingConfig{
		ProjectID:                 projectID,
		Region:                    DefaultRegion,
		Model:                     DefaultModel,
		LanguageCodes:             []string{DefaultLanguage},
		InterimResults:            false,
		EnableVoiceActivityEvents: false, // Disable to reduce premature stream closure
	}
}

// Client wraps the Google Cloud Speech-to-Text V2 client
type Client struct {
	client    *speech.Client
	projectID string
}

// NewClient creates a new Speech-to-Text V2 client
// It uses GOOGLE_APPLICATION_CREDENTIALS environment variable for authentication
func NewClient(ctx context.Context, projectID string, opts ...option.ClientOption) (*Client, error) {
	log.Printf("[SPEECH] Creating new Speech client for project: %s", projectID)
	// Create the regional endpoint for the Speech API
	endpoint := fmt.Sprintf("%s-speech.googleapis.com:443", DefaultRegion)
	opts = append(opts, option.WithEndpoint(endpoint))

	client, err := speech.NewClient(ctx, opts...)
	if err != nil {
		log.Printf("[SPEECH] Failed to create client: %v", err)
		return nil, fmt.Errorf("failed to create speech client: %w", err)
	}

	log.Printf("[SPEECH] Speech client created successfully")
	return &Client{
		client:    client,
		projectID: projectID,
	}, nil
}

// Close closes the underlying gRPC connection
func (c *Client) Close() error {
	log.Printf("[SPEECH] Closing Speech client")
	return c.client.Close()
}

// StreamingSession represents an active streaming recognition session
type StreamingSession struct {
	stream     speechpb.Speech_StreamingRecognizeClient
	config     *StreamingConfig
	audioChan  chan []byte
	resultChan chan *TranscriptResult
	errChan    chan error
	done       chan struct{}
	closeOnce  sync.Once
}

// NewStreamingSession starts a new streaming recognition session
func (c *Client) NewStreamingSession(ctx context.Context, config *StreamingConfig) (*StreamingSession, error) {
	if config == nil {
		config = DefaultStreamingConfig(c.projectID)
	}
	if config.ProjectID == "" {
		config.ProjectID = c.projectID
	}

	stream, err := c.client.StreamingRecognize(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create streaming session: %w", err)
	}

	region := config.Region
	if region == "" {
		region = DefaultRegion
	}
	recognizerPath := fmt.Sprintf("projects/%s/locations/%s/recognizers/_", config.ProjectID, region)

	model := config.Model
	if model == "" {
		model = DefaultModel
	}
	languageCodes := config.LanguageCodes
	if len(languageCodes) == 0 {
		languageCodes = []string{DefaultLanguage}
	}

	configReq := &speechpb.StreamingRecognizeRequest{
		Recognizer: recognizerPath,
		StreamingRequest: &speechpb.StreamingRecognizeRequest_StreamingConfig{
			StreamingConfig: &speechpb.StreamingRecognitionConfig{
				Config: &speechpb.RecognitionConfig{
					DecodingConfig: &speechpb.RecognitionConfig_AutoDecodingConfig{
						AutoDecodingConfig: &speechpb.AutoDetectDecodingConfig{},
					},
					Model:         model,
					LanguageCodes: languageCodes,
					Features: &speechpb.RecognitionFeatures{
						EnableAutomaticPunctuation: true,
					},
				},
				StreamingFeatures: &speechpb.StreamingRecognitionFeatures{
					InterimResults:            config.InterimResults,
					EnableVoiceActivityEvents: config.EnableVoiceActivityEvents,
				},
			},
		},
	}

	if err := stream.Send(configReq); err != nil {
		return nil, fmt.Errorf("failed to send config: %w", err)
	}

	session := &StreamingSession{
		stream:     stream,
		config:     config,
		audioChan:  make(chan []byte, 100),
		resultChan: make(chan *TranscriptResult, 100),
		errChan:    make(chan error, 1),
		done:       make(chan struct{}),
	}

	go session.sendAudio(ctx)
	go session.receiveResults(ctx)

	return session, nil
}

func (s *StreamingSession) SendAudio(audio []byte) error {
	select {
	case <-s.done:
		return fmt.Errorf("session closed")
	case s.audioChan <- audio:
		return nil
	}
}

func (s *StreamingSession) Results() <-chan *TranscriptResult {
	return s.resultChan
}

func (s *StreamingSession) Errors() <-chan error {
	return s.errChan
}

func (s *StreamingSession) Close() error {
	var closeErr error
	s.closeOnce.Do(func() {
		close(s.done)
		close(s.audioChan)
		closeErr = s.stream.CloseSend()
	})
	return closeErr
}

func (s *StreamingSession) sendAudio(ctx context.Context) {
	defer s.stream.CloseSend()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case audio, ok := <-s.audioChan:
			if !ok {
				return
			}
			if len(audio) <= MaxAudioChunkSize {
				req := &speechpb.StreamingRecognizeRequest{
					StreamingRequest: &speechpb.StreamingRecognizeRequest_Audio{
						Audio: audio,
					},
				}
				if err := s.stream.Send(req); err != nil {
					if err != io.EOF {
						select {
						case s.errChan <- fmt.Errorf("failed to send audio: %w", err):
						default:
						}
					}
					return
				}
				continue
			}

			for offset := 0; offset < len(audio); offset += MaxAudioChunkSize {
				end := offset + MaxAudioChunkSize
				if end > len(audio) {
					end = len(audio)
				}
				req := &speechpb.StreamingRecognizeRequest{
					StreamingRequest: &speechpb.StreamingRecognizeRequest_Audio{
						Audio: audio[offset:end],
					},
				}
				if err := s.stream.Send(req); err != nil {
					if err != io.EOF {
						select {
						case s.errChan <- fmt.Errorf("failed to send audio: %w", err):
						default:
						}
					}
					return
				}
			}
		}
	}
}

func (s *StreamingSession) receiveResults(ctx context.Context) {
	defer close(s.resultChan)

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		default:
			resp, err := s.stream.Recv()
			if err == io.EOF {
				return
			}
			if err != nil {
				select {
				case s.errChan <- fmt.Errorf("failed to receive response: %w", err):
				default:
				}
				return
			}

			for _, result := range resp.Results {
				if len(result.Alternatives) > 0 {
					transcript := &TranscriptResult{
						Text:      result.Alternatives[0].Transcript,
						IsFinal:   result.IsFinal,
						Stability: result.Stability,
					}
					select {
					case s.resultChan <- transcript:
					case <-s.done:
						return
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}
}
