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

// StreamEvent represents different events from the streaming session
type StreamEvent struct {
	Type       string            // "transcript", "stream_ended", "error"
	Transcript *TranscriptResult // Set when Type == "transcript"
	Error      error             // Set when Type == "error"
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

// ReconnectingSession manages auto-reconnecting streaming sessions
type ReconnectingSession struct {
	client        *Client
	config        *StreamingConfig
	audioChan     chan []byte
	eventChan     chan StreamEvent
	done          chan struct{}
	closeOnce     sync.Once
	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
	streamCount   int
	waitingHeader bool

	buffer         [][]byte
	bufferBytes    int
	bufferMaxBytes int
	bufferMu       sync.Mutex
	bufferSignal   chan struct{}
}

// NewReconnectingSession creates a session that auto-reconnects when the stream closes
func (c *Client) NewReconnectingSession(ctx context.Context, config *StreamingConfig) (*ReconnectingSession, error) {
	log.Printf("[SPEECH] Creating new ReconnectingSession")
	if config == nil {
		config = DefaultStreamingConfig(c.projectID)
	}
	if config.ProjectID == "" {
		config.ProjectID = c.projectID
	}

	sessionCtx, cancel := context.WithCancel(ctx)

	rs := &ReconnectingSession{
		client:         c,
		config:         config,
		audioChan:      make(chan []byte, 100),
		eventChan:      make(chan StreamEvent, 100),
		done:           make(chan struct{}),
		ctx:            sessionCtx,
		cancel:         cancel,
		streamCount:    0,
		waitingHeader:  false,
		bufferMaxBytes: 512 * 1024, // ~0.5s of audio
		bufferSignal:   make(chan struct{}, 1),
	}

	// Start the reconnecting stream manager
	go rs.manageStreams()

	log.Printf("[SPEECH] ReconnectingSession created, stream manager started")
	return rs, nil
}

// SendAudio sends audio data to the current streaming session
func (rs *ReconnectingSession) SendAudio(audio []byte) error {
	// Copy incoming bytes to avoid holding references
	chunk := append([]byte(nil), audio...)

	if rs.isWaitingHeader() {
		rs.appendToBuffer(chunk)
		return nil
	}

	select {
	case <-rs.done:
		log.Printf("[SPEECH] SendAudio: session is closed (done channel)")
		return fmt.Errorf("session closed")
	case rs.audioChan <- chunk:
		return nil
	default:
		// Buffer full, drop oldest and add new (prevent blocking)
		log.Printf("[SPEECH] SendAudio: buffer full, dropping oldest chunk")
		select {
		case <-rs.audioChan:
		default:
		}
		rs.audioChan <- chunk
		return nil
	}
}

// Events returns the channel for receiving stream events
func (rs *ReconnectingSession) Events() <-chan StreamEvent {
	return rs.eventChan
}

// Close closes the reconnecting session
func (rs *ReconnectingSession) Close() error {
	log.Printf("[SPEECH] Close() called on ReconnectingSession")
	rs.closeOnce.Do(func() {
		log.Printf("[SPEECH] Closing session: cancelling context and closing done channel")
		rs.cancel()
		close(rs.done)
	})
	return nil
}

// drainAudioBuffer removes all pending audio chunks from the buffer
// This is called when reconnecting to discard old audio that lacks proper headers
func (rs *ReconnectingSession) drainAudioBuffer() int {
	count := 0
	for {
		select {
		case <-rs.audioChan:
			count++
		default:
			return count
		}
	}
}

// setWaitingHeader updates the waitingHeader flag
func (rs *ReconnectingSession) setWaitingHeader(wait bool) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.waitingHeader = wait
	log.Printf("[SPEECH] setWaitingHeader -> %v", wait)
}

// isWaitingHeader reads the waitingHeader flag
func (rs *ReconnectingSession) isWaitingHeader() bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.waitingHeader
}

func (rs *ReconnectingSession) appendToBuffer(data []byte) {
	rs.bufferMu.Lock()
	rs.buffer = append(rs.buffer, data)
	rs.bufferBytes += len(data)
	for rs.bufferBytes > rs.bufferMaxBytes && len(rs.buffer) > 0 {
		rs.bufferBytes -= len(rs.buffer[0])
		rs.buffer = rs.buffer[1:]
	}
	rs.bufferMu.Unlock()

	select {
	case rs.bufferSignal <- struct{}{}:
	default:
	}
}

func (rs *ReconnectingSession) clearBuffer() {
	rs.bufferMu.Lock()
	rs.buffer = nil
	rs.bufferBytes = 0
	rs.bufferMu.Unlock()
}

func (rs *ReconnectingSession) popBufferedAudio() ([]byte, bool) {
	rs.bufferMu.Lock()
	defer rs.bufferMu.Unlock()
	if len(rs.buffer) == 0 {
		return nil, false
	}
	chunk := rs.buffer[0]
	rs.buffer = rs.buffer[1:]
	rs.bufferBytes -= len(chunk)
	return chunk, true
}

// looksLikeWebMHeader checks for the EBML signature at the start of the chunk
func looksLikeWebMHeader(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	return data[0] == 0x1A && data[1] == 0x45 && data[2] == 0xDF && data[3] == 0xA3
}

func (rs *ReconnectingSession) processAudioChunk(stream speechpb.Speech_StreamingRecognizeClient, audio []byte, audioChunkCount *int) error {
	// If we're waiting for a fresh header, inspect the chunk
	if rs.isWaitingHeader() {
		if looksLikeWebMHeader(audio) {
			log.Printf("[SPEECH] runSingleStream: detected new WebM header chunk, resuming audio transmission")
			rs.setWaitingHeader(false)
		} else {
			log.Printf("[SPEECH] runSingleStream: dropping chunk while waiting for header (size=%d)", len(audio))
			return nil
		}
	}

	*audioChunkCount++
	if *audioChunkCount%50 == 0 {
		log.Printf("[SPEECH] runSingleStream: sent %d audio chunks so far", *audioChunkCount)
	}

	// Split large chunks to comply with Google's 25.6KB limit
	// This is especially important for iPhone Safari which generates larger chunks
	if len(audio) <= MaxAudioChunkSize {
		// Small enough, send as-is
		req := &speechpb.StreamingRecognizeRequest{
			StreamingRequest: &speechpb.StreamingRecognizeRequest_Audio{
				Audio: audio,
			},
		}
		if err := stream.Send(req); err != nil {
			if err != io.EOF {
				log.Printf("[SPEECH] runSingleStream: failed to send audio chunk #%d: %v", *audioChunkCount, err)
			} else {
				log.Printf("[SPEECH] runSingleStream: stream closed (EOF) while sending audio")
			}
			return err
		}
	} else {
		// Too large, split into smaller chunks
		log.Printf("[SPEECH] runSingleStream: splitting oversized chunk (%d bytes) into smaller chunks", len(audio))
		for offset := 0; offset < len(audio); offset += MaxAudioChunkSize {
			end := offset + MaxAudioChunkSize
			if end > len(audio) {
				end = len(audio)
			}
			subChunk := audio[offset:end]

			req := &speechpb.StreamingRecognizeRequest{
				StreamingRequest: &speechpb.StreamingRecognizeRequest_Audio{
					Audio: subChunk,
				},
			}
			if err := stream.Send(req); err != nil {
				if err != io.EOF {
					log.Printf("[SPEECH] runSingleStream: failed to send audio sub-chunk #%d (offset %d): %v", *audioChunkCount, offset, err)
				} else {
					log.Printf("[SPEECH] runSingleStream: stream closed (EOF) while sending audio sub-chunk")
				}
				return err
			}
		}
	}
	return nil
}

// manageStreams handles creating and reconnecting Google Speech streams
func (rs *ReconnectingSession) manageStreams() {
	log.Printf("[SPEECH] manageStreams: starting stream manager loop")
	defer func() {
		log.Printf("[SPEECH] manageStreams: exiting, closing eventChan")
		close(rs.eventChan)
	}()

	for {
		// Check if we should exit BEFORE creating a new stream
		select {
		case <-rs.done:
			log.Printf("[SPEECH] manageStreams: done channel closed, exiting (user closed)")
			return
		case <-rs.ctx.Done():
			log.Printf("[SPEECH] manageStreams: context cancelled, exiting (user closed). Reason: %v", rs.ctx.Err())
			return
		default:
			// Continue to create stream
		}

		rs.streamCount++
		log.Printf("[SPEECH] manageStreams: creating stream #%d", rs.streamCount)

		// Create a new stream
		err := rs.runSingleStream()

		// Check WHY the stream ended
		select {
		case <-rs.done:
			log.Printf("[SPEECH] manageStreams: stream #%d ended, done channel closed (user closed), NOT reconnecting", rs.streamCount)
			return
		case <-rs.ctx.Done():
			log.Printf("[SPEECH] manageStreams: stream #%d ended, context cancelled (user closed), NOT reconnecting. Reason: %v", rs.streamCount, rs.ctx.Err())
			return
		default:
			// Context still active, this was Google closing the stream
			if err != nil {
				log.Printf("[SPEECH] manageStreams: stream #%d ended by Google: %v - WILL RECONNECT", rs.streamCount, err)
			} else {
				log.Printf("[SPEECH] manageStreams: stream #%d ended cleanly by Google (EOF) - WILL RECONNECT", rs.streamCount)
			}
		}

		// Send stream_ended event so client knows we're reconnecting
		select {
		case rs.eventChan <- StreamEvent{Type: "stream_ended"}:
			log.Printf("[SPEECH] manageStreams: sent stream_ended event")
		case <-rs.done:
			log.Printf("[SPEECH] manageStreams: couldn't send stream_ended, done channel closed")
			return
		case <-rs.ctx.Done():
			log.Printf("[SPEECH] manageStreams: couldn't send stream_ended, context cancelled")
			return
		}

		// Expect a fresh header from browser after restart
		rs.setWaitingHeader(true)
		rs.clearBuffer()

		// CRITICAL: Drain the audio buffer to discard OLD audio chunks
		// The browser will restart MediaRecorder and send fresh audio with headers
		// We must discard any buffered audio from before the restart
		drainedCount := rs.drainAudioBuffer()
		log.Printf("[SPEECH] manageStreams: drained %d old audio chunks from buffer", drainedCount)

		// Immediately proceed to reconnect. The new stream will ignore audio
		// until a fresh WebM header arrives (handled in runSingleStream).
		log.Printf("[SPEECH] manageStreams: proceeding to reconnect immediately (waiting for header while streaming)")
	}
}

// runSingleStream runs a single Google Speech streaming session
func (rs *ReconnectingSession) runSingleStream() error {
	log.Printf("[SPEECH] runSingleStream: creating new gRPC stream")

	// Create stream with fresh context (child of main context)
	stream, err := rs.client.client.StreamingRecognize(rs.ctx)
	if err != nil {
		log.Printf("[SPEECH] runSingleStream: failed to create gRPC stream: %v", err)
		return fmt.Errorf("failed to create stream: %w", err)
	}

	// Build the recognizer path
	region := rs.config.Region
	if region == "" {
		region = DefaultRegion
	}
	recognizerPath := fmt.Sprintf("projects/%s/locations/%s/recognizers/_", rs.config.ProjectID, region)

	// Build the recognition config
	model := rs.config.Model
	if model == "" {
		model = DefaultModel
	}
	languageCodes := rs.config.LanguageCodes
	if len(languageCodes) == 0 {
		languageCodes = []string{DefaultLanguage}
	}

	log.Printf("[SPEECH] runSingleStream: sending config (model=%s, languages=%v)", model, languageCodes)

	// Send the initial config request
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
					InterimResults:            rs.config.InterimResults,
					EnableVoiceActivityEvents: rs.config.EnableVoiceActivityEvents,
					// VoiceActivityTimeout: &speechpb.StreamingRecognitionFeatures_VoiceActivityTimeout{
					// 	// Keep stream open for 30 seconds of silence before closing
					// 	SpeechEndTimeout: durationpb.New(10 * time.Second),
					// 	// Time to wait before starting speech detection
					// 	SpeechStartTimeout: durationpb.New(10 * time.Second),
					// },
				},
			},
		},
	}

	if err := stream.Send(configReq); err != nil {
		log.Printf("[SPEECH] runSingleStream: failed to send config: %v", err)
		return fmt.Errorf("failed to send config: %w", err)
	}

	log.Printf("[SPEECH] runSingleStream: stream started successfully, listening for audio and results")

	// Channel to signal stream completion
	streamDone := make(chan error, 1)

	// Goroutine to receive results
	go func() {
		log.Printf("[SPEECH] runSingleStream.receiver: starting result receiver goroutine")
		for {
			resp, err := stream.Recv()
			if err == io.EOF {
				log.Printf("[SPEECH] runSingleStream.receiver: received EOF from Google")
				streamDone <- nil
				return
			}
			if err != nil {
				log.Printf("[SPEECH] runSingleStream.receiver: received error from Google: %v", err)
				streamDone <- err
				return
			}

			// Process results
			for _, result := range resp.Results {
				if len(result.Alternatives) > 0 {
					text := result.Alternatives[0].Transcript
					isFinal := result.IsFinal
					log.Printf("[SPEECH] runSingleStream.receiver: transcript (final=%v): %q", isFinal, text)

					event := StreamEvent{
						Type: "transcript",
						Transcript: &TranscriptResult{
							Text:      text,
							IsFinal:   isFinal,
							Stability: result.Stability,
						},
					}
					select {
					case rs.eventChan <- event:
					case <-rs.done:
						log.Printf("[SPEECH] runSingleStream.receiver: done channel closed while sending event")
						return
					case <-rs.ctx.Done():
						log.Printf("[SPEECH] runSingleStream.receiver: context cancelled while sending event")
						return
					}
				}
			}
		}
	}()

	// Send audio until stream ends or session closes
	audioChunkCount := 0
	for {
		// Prefer buffered audio (captured during reconnect) before reading live audio
		if audio, ok := rs.popBufferedAudio(); ok {
			if err := rs.processAudioChunk(stream, audio, &audioChunkCount); err != nil {
				stream.CloseSend()
				return err
			}
			continue
		}

		select {
		case <-rs.done:
			log.Printf("[SPEECH] runSingleStream: done channel closed (user closed), closing stream")
			stream.CloseSend()
			return nil

		case <-rs.ctx.Done():
			log.Printf("[SPEECH] runSingleStream: context cancelled (user closed), closing stream. Reason: %v", rs.ctx.Err())
			stream.CloseSend()
			return rs.ctx.Err()

		case err := <-streamDone:
			// Stream ended (Google closed it)
			if err != nil {
				log.Printf("[SPEECH] runSingleStream: Google closed stream with error: %v", err)
			} else {
				log.Printf("[SPEECH] runSingleStream: Google closed stream cleanly (EOF)")
			}
			stream.CloseSend()
			return err

		case <-rs.bufferSignal:
			// New buffered audio available (likely header). Loop to process it.
			continue

		case audio, ok := <-rs.audioChan:
			if !ok {
				log.Printf("[SPEECH] runSingleStream: audioChan closed, closing stream")
				stream.CloseSend()
				return nil
			}
			if err := rs.processAudioChunk(stream, audio, &audioChunkCount); err != nil {
				stream.CloseSend()
				return err
			}
			continue
		}
	}
}

// =========================================================================
// Legacy single-session API (kept for backwards compatibility)
// =========================================================================

// StreamingSession represents an active streaming recognition session (legacy)
type StreamingSession struct {
	stream     speechpb.Speech_StreamingRecognizeClient
	config     *StreamingConfig
	audioChan  chan []byte
	resultChan chan *TranscriptResult
	errChan    chan error
	done       chan struct{}
	closeOnce  sync.Once
}

// NewStreamingSession starts a new streaming recognition session (legacy - use NewReconnectingSession)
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
