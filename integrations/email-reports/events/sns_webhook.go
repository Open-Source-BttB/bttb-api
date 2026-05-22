package events

import (
	"bttb/integrations/email-reports/ingest"
	"bttb/models"
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	lru "github.com/hashicorp/golang-lru/v2"
)

type snsEnvelope struct {
	Type             string `json:"Type"`
	MessageID        string `json:"MessageId"`
	TopicArn         string `json:"TopicArn"`
	Subject          string `json:"Subject"`
	Message          string `json:"Message"`
	Timestamp        string `json:"Timestamp"`
	SignatureVersion string `json:"SignatureVersion"`
	Signature        string `json:"Signature"`
	SigningCertURL   string `json:"SigningCertURL"`
	SubscribeURL     string `json:"SubscribeURL"`
	Token            string `json:"Token"`
}

type sesMessage struct {
	NotificationType string `json:"notificationType"`
	Mail             struct {
		Timestamp   time.Time `json:"timestamp"`
		MessageID   string    `json:"messageId"`
		Destination []string  `json:"destination"`
	} `json:"mail"`
	Bounce struct {
		Timestamp         time.Time `json:"timestamp"`
		BounceType        string    `json:"bounceType"`
		BounceSubType     string    `json:"bounceSubType"`
		BouncedRecipients []struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"bouncedRecipients"`
	} `json:"bounce"`
	Complaint struct {
		Timestamp             time.Time `json:"timestamp"`
		ComplaintFeedbackType string    `json:"complaintFeedbackType"`
		ComplainedRecipients  []struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"complainedRecipients"`
	} `json:"complaint"`
	Delivery struct {
		Timestamp  time.Time `json:"timestamp"`
		Recipients []string  `json:"recipients"`
	} `json:"delivery"`
	Send struct {
		Timestamp time.Time `json:"timestamp"`
	} `json:"send"`
	Reject struct {
		Timestamp time.Time `json:"timestamp"`
	} `json:"reject"`
	RenderingFailure struct {
		Timestamp  time.Time `json:"timestamp"`
		Recipients []string  `json:"recipients"`
	} `json:"renderingFailure"`
	DeliveryDelay struct {
		Timestamp         time.Time `json:"timestamp"`
		DelayedRecipients []struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"delayedRecipients"`
	} `json:"deliveryDelay"`
}

var (
	certCacheOnce sync.Once
	certCache     *lru.Cache[string, *x509.Certificate]
	httpClient    = &http.Client{Timeout: 10 * time.Second}
)

func SNSWebhookHandler(c *gin.Context) {
	if ingest.ShouldThrottle() {
		c.Status(http.StatusServiceUnavailable)
		return
	}

	var envelope snsEnvelope
	if err := c.ShouldBindJSON(&envelope); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid sns payload"})
		return
	}
	if err := verifyEnvelope(envelope); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid sns signature"})
		return
	}

	switch strings.TrimSpace(envelope.Type) {
	case "SubscriptionConfirmation":
		if err := confirmSubscription(envelope.SubscribeURL); err != nil {
			c.AbortWithError(http.StatusBadGateway, err)
			return
		}
		c.Status(http.StatusOK)
		return
	case "Notification":
		if err := handleSESNotification(c.Request.Context(), envelope); err != nil {
			c.AbortWithError(http.StatusBadGateway, err)
			return
		}
		c.Status(http.StatusOK)
		return
	case "UnsubscribeConfirmation":
		c.Status(http.StatusOK)
		return
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported sns message type"})
	}
}

func handleSESNotification(ctx context.Context, envelope snsEnvelope) error {
	var message sesMessage
	if err := json.Unmarshal([]byte(envelope.Message), &message); err != nil {
		return err
	}

	rawPayload := []byte(envelope.Message)
	events, err := buildEventsFromSESMessage(ctx, message, rawPayload)
	if err != nil {
		return err
	}
	for _, event := range events {
		if !ingest.Enqueue(event) {
			// Keep non-blocking behavior; dropping is acceptable on the hot path.
			continue
		}
	}
	return nil
}

func buildEventsFromSESMessage(ctx context.Context, message sesMessage, rawPayload []byte) ([]ingest.Event, error) {
	providerID := strings.TrimSpace(message.Mail.MessageID)
	if providerID == "" {
		return nil, nil
	}

	switch normalizeNotificationType(message.NotificationType) {
	case "bounce":
		out := make([]ingest.Event, 0, len(message.Bounce.BouncedRecipients))
		for _, recipient := range message.Bounce.BouncedRecipients {
			send, _ := models.GetEmailSendByProviderAndRecipient(ctx, providerID, recipient.EmailAddress)
			out = append(out, newEventFromSend(send, ingest.Event{
				EventType:     ingest.EventTypeBounce,
				ProviderID:    stringPtr(providerID),
				OccurredAt:    chooseTime(message.Bounce.Timestamp, message.Mail.Timestamp),
				Payload:       rawPayload,
				BounceType:    stringPtr(message.Bounce.BounceType),
				BounceSubtype: stringPtr(message.Bounce.BounceSubType),
			}))
		}
		return out, nil
	case "complaint":
		out := make([]ingest.Event, 0, len(message.Complaint.ComplainedRecipients))
		for _, recipient := range message.Complaint.ComplainedRecipients {
			send, _ := models.GetEmailSendByProviderAndRecipient(ctx, providerID, recipient.EmailAddress)
			out = append(out, newEventFromSend(send, ingest.Event{
				EventType:     ingest.EventTypeComplaint,
				ProviderID:    stringPtr(providerID),
				OccurredAt:    chooseTime(message.Complaint.Timestamp, message.Mail.Timestamp),
				Payload:       rawPayload,
				ComplaintType: stringPtr(message.Complaint.ComplaintFeedbackType),
			}))
		}
		return out, nil
	case "delivery":
		out := make([]ingest.Event, 0, len(message.Delivery.Recipients))
		for _, recipient := range message.Delivery.Recipients {
			send, _ := models.GetEmailSendByProviderAndRecipient(ctx, providerID, recipient)
			out = append(out, newEventFromSend(send, ingest.Event{
				EventType:  ingest.EventTypeDelivery,
				ProviderID: stringPtr(providerID),
				OccurredAt: chooseTime(message.Delivery.Timestamp, message.Mail.Timestamp),
				Payload:    rawPayload,
			}))
		}
		return out, nil
	case "send":
		out := make([]ingest.Event, 0, len(message.Mail.Destination))
		for _, recipient := range message.Mail.Destination {
			send, _ := models.GetEmailSendByProviderAndRecipient(ctx, providerID, recipient)
			out = append(out, newEventFromSend(send, ingest.Event{
				EventType:  ingest.EventTypeSend,
				ProviderID: stringPtr(providerID),
				OccurredAt: chooseTime(message.Send.Timestamp, message.Mail.Timestamp),
				Payload:    rawPayload,
			}))
		}
		return out, nil
	case "reject":
		out := make([]ingest.Event, 0, len(message.Mail.Destination))
		for _, recipient := range message.Mail.Destination {
			send, _ := models.GetEmailSendByProviderAndRecipient(ctx, providerID, recipient)
			out = append(out, newEventFromSend(send, ingest.Event{
				EventType:  ingest.EventTypeReject,
				ProviderID: stringPtr(providerID),
				OccurredAt: chooseTime(message.Reject.Timestamp, message.Mail.Timestamp),
				Payload:    rawPayload,
			}))
		}
		return out, nil
	case "rendering_failure":
		out := make([]ingest.Event, 0, len(message.RenderingFailure.Recipients))
		for _, recipient := range message.RenderingFailure.Recipients {
			send, _ := models.GetEmailSendByProviderAndRecipient(ctx, providerID, recipient)
			out = append(out, newEventFromSend(send, ingest.Event{
				EventType:  ingest.EventTypeRenderingFailure,
				ProviderID: stringPtr(providerID),
				OccurredAt: chooseTime(message.RenderingFailure.Timestamp, message.Mail.Timestamp),
				Payload:    rawPayload,
			}))
		}
		return out, nil
	case "delivery_delay":
		out := make([]ingest.Event, 0, len(message.DeliveryDelay.DelayedRecipients))
		for _, recipient := range message.DeliveryDelay.DelayedRecipients {
			send, _ := models.GetEmailSendByProviderAndRecipient(ctx, providerID, recipient.EmailAddress)
			out = append(out, newEventFromSend(send, ingest.Event{
				EventType:  ingest.EventTypeDeliveryDelay,
				ProviderID: stringPtr(providerID),
				OccurredAt: chooseTime(message.DeliveryDelay.Timestamp, message.Mail.Timestamp),
				Payload:    rawPayload,
			}))
		}
		return out, nil
	default:
		return nil, nil
	}
}

func newEventFromSend(send *models.EmailSend, event ingest.Event) ingest.Event {
	if send == nil {
		return event
	}
	event.EmailSendID = &send.ID
	event.EmailID = &send.EmailID
	return event
}

func verifyEnvelope(envelope snsEnvelope) error {
	cert, err := fetchSigningCert(envelope.SigningCertURL)
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil {
		return err
	}
	canonical, err := buildCanonicalString(envelope)
	if err != nil {
		return err
	}
	pubKey, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("sns cert is not rsa")
	}

	switch strings.TrimSpace(envelope.SignatureVersion) {
	case "1":
		sum := sha1.Sum([]byte(canonical))
		return rsa.VerifyPKCS1v15(pubKey, crypto.SHA1, sum[:], signature)
	case "2":
		sum := sha256.Sum256([]byte(canonical))
		return rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, sum[:], signature)
	default:
		return errors.New("unsupported sns signature version")
	}
}

func buildCanonicalString(envelope snsEnvelope) (string, error) {
	var buf bytes.Buffer
	writeField := func(name string, value string) {
		if strings.TrimSpace(value) == "" {
			return
		}
		buf.WriteString(name)
		buf.WriteByte('\n')
		buf.WriteString(value)
		buf.WriteByte('\n')
	}

	switch strings.TrimSpace(envelope.Type) {
	case "Notification":
		writeField("Message", envelope.Message)
		writeField("MessageId", envelope.MessageID)
		writeField("Subject", envelope.Subject)
		writeField("Timestamp", envelope.Timestamp)
		writeField("TopicArn", envelope.TopicArn)
		writeField("Type", envelope.Type)
	case "SubscriptionConfirmation", "UnsubscribeConfirmation":
		writeField("Message", envelope.Message)
		writeField("MessageId", envelope.MessageID)
		writeField("SubscribeURL", envelope.SubscribeURL)
		writeField("Timestamp", envelope.Timestamp)
		writeField("Token", envelope.Token)
		writeField("TopicArn", envelope.TopicArn)
		writeField("Type", envelope.Type)
	default:
		return "", errors.New("unsupported sns message type")
	}

	return buf.String(), nil
}

func fetchSigningCert(certURL string) (*x509.Certificate, error) {
	initCertCache()
	if cert, ok := certCache.Get(certURL); ok {
		return cert, nil
	}

	parsed, err := url.Parse(strings.TrimSpace(certURL))
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "https" {
		return nil, errors.New("sns cert url must use https")
	}
	if !strings.HasPrefix(parsed.Hostname(), "sns.") || !strings.HasSuffix(parsed.Hostname(), ".amazonaws.com") {
		return nil, errors.New("sns cert host is not allowed")
	}

	resp, err := httpClient.Get(parsed.String())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(body)
	if block == nil {
		return nil, errors.New("invalid sns cert pem")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	certCache.Add(certURL, cert)
	return cert, nil
}

func confirmSubscription(subscribeURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(subscribeURL))
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" {
		return errors.New("sns subscribe url must use https")
	}
	if !strings.HasPrefix(parsed.Hostname(), "sns.") || !strings.HasSuffix(parsed.Hostname(), ".amazonaws.com") {
		return errors.New("sns subscribe host is not allowed")
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, parsed.String(), nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return errors.New("sns subscribe confirmation failed")
	}
	return nil
}

func initCertCache() {
	certCacheOnce.Do(func() {
		certCache, _ = lru.New[string, *x509.Certificate](128)
	})
}

func normalizeNotificationType(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.ReplaceAll(value, " ", "_")
	return value
}

func chooseTime(primary time.Time, fallback time.Time) time.Time {
	if !primary.IsZero() {
		return primary.UTC()
	}
	if !fallback.IsZero() {
		return fallback.UTC()
	}
	return time.Now().UTC()
}

func stringPtr(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}
