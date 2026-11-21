package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/alexandrmotologa/surfgate/pkg/ranker"
)

// StreamForwarder pipes SSE chunks from upstream LLM to client with zero-buffering flush.
type StreamForwarder struct{}

// ForwardSSE forwards Server-Sent Events while measuring Time to First Token (TTFT).
// If citations are provided, emits a dedicated 'event: citations' frame prior to streaming tokens.
func (sf *StreamForwarder) ForwardSSE(ctx context.Context, w http.ResponseWriter, upstreamResp *http.Response, citations []ranker.Citation) (time.Duration, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return 0, fmt.Errorf("response writer does not support streaming flushes")
	}

	// Copy headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	if len(citations) > 0 {
		if citData, err := json.Marshal(citations); err == nil {
			w.Header().Set("X-Surfgate-Citations", string(citData))
		}
	}

	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	// Emit initial SSE event with citations
	if len(citations) > 0 {
		if citData, err := json.Marshal(citations); err == nil {
			fmt.Fprintf(w, "event: citations\ndata: %s\n\n", citData)
			flusher.Flush()
		}
	}

	startTime := time.Now()
	var ttft time.Duration
	hasReceivedToken := false

	reader := bufio.NewReader(upstreamResp.Body)

	for {
		select {
		case <-ctx.Done():
			return ttft, ctx.Err()
		default:
		}

		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if !hasReceivedToken && bytes.HasPrefix(line, []byte("data:")) && !bytes.Contains(line, []byte("[DONE]")) {
				ttft = time.Since(startTime)
				hasReceivedToken = true
			}

			_, writeErr := w.Write(line)
			if writeErr != nil {
				return ttft, writeErr
			}
			flusher.Flush()
		}

		if err != nil {
			if err == io.EOF {
				break
			}
			return ttft, err
		}
	}

	return ttft, nil
}

// SendSyntheticStreamResponse formats a static text message as an OpenAI SSE stream for testing.
func SendSyntheticStreamResponse(w http.ResponseWriter, text string, model string) error {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("response writer does not support streaming flushes")
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	words := strings.Fields(text)
	streamID := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())

	for i, word := range words {
		chunkText := word + " "
		chunk := map[string]interface{}{
			"id":      streamID,
			"object":  "chat.completion.chunk",
			"created": time.Now().Unix(),
			"model":   model,
			"choices": []map[string]interface{}{
				{
					"index": 0,
					"delta": map[string]string{
						"content": chunkText,
					},
					"finish_reason": nil,
				},
			},
		}
		data, _ := json.Marshal(chunk)
		fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()

		if i < len(words)-1 {
			time.Sleep(10 * time.Millisecond)
		}
	}

	doneChunk := map[string]interface{}{
		"id":      streamID,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]interface{}{
			{
				"index":         0,
				"delta":         map[string]string{},
				"finish_reason": "stop",
			},
		},
	}
	data, _ := json.Marshal(doneChunk)
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", data)
	flusher.Flush()

	return nil
}
