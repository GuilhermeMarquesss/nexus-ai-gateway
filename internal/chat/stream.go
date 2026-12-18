package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const maxEvent = 256 << 10

func lines(body io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(io.LimitReader(body, maxResponse))
	s.Buffer(make([]byte, 4096), maxEvent)
	return s
}

func (o ollama) stream(ctx context.Context, model string, messages []message, _ bool, emit func(string) error) (completion, error) {
	body, err := o.open(ctx, model, messages, true, false)
	if err != nil {
		return completion{}, err
	}
	defer body.Close()
	s := lines(body)
	for s.Scan() {
		var part nativeResponse
		if !utf8.Valid(s.Bytes()) || json.Unmarshal(s.Bytes(), &part) != nil || part.Error != nil || part.Message.Role != "assistant" {
			return completion{}, errProvider
		}
		if part.Message.Content != "" {
			if err := emit(part.Message.Content); err != nil {
				return completion{}, err
			}
		}
		if part.Done {
			reason := part.Reason
			if reason == "" {
				reason = "stop"
			}
			if reason != "stop" && reason != "length" {
				return completion{}, errProvider
			}
			return completion{Reason: reason, Usage: part.counts()}, nil
		}
	}
	return completion{}, errProvider
}

type compatibleChunk struct {
	Object  string          `json:"object"`
	Error   json.RawMessage `json:"error"`
	Usage   *reportedUsage  `json:"usage"`
	Choices []struct {
		Index  *int    `json:"index"`
		Delta  message `json:"delta"`
		Reason string  `json:"finish_reason"`
	} `json:"choices"`
}

func (o openAICompatible) stream(ctx context.Context, model string, messages []message, include bool, emit func(string) error) (completion, error) {
	body, err := o.open(ctx, model, messages, true, include)
	if err != nil {
		return completion{}, err
	}
	defer body.Close()
	var out completion
	s := lines(body)
	var event strings.Builder
	for s.Scan() {
		line := s.Text()
		if line != "" {
			if data, ok := strings.CutPrefix(line, "data:"); ok {
				event.WriteString(strings.TrimPrefix(data, " "))
				event.WriteByte('\n')
				if event.Len() > maxEvent {
					return completion{}, errProvider
				}
			}
			continue
		}
		if event.Len() == 0 {
			continue
		}
		data := strings.TrimSuffix(event.String(), "\n")
		event.Reset()
		if data == "[DONE]" && out.Reason != "" {
			return out, nil
		}
		var part compatibleChunk
		if !utf8.ValidString(data) || json.Unmarshal([]byte(data), &part) != nil || part.Error != nil || part.Object != "chat.completion.chunk" {
			return completion{}, errProvider
		}
		if part.Usage != nil {
			out.Usage = part.Usage.counts()
		}
		if len(part.Choices) == 0 && part.Usage != nil && out.Reason != "" {
			continue
		}
		if len(part.Choices) != 1 || out.Reason != "" {
			return completion{}, errProvider
		}
		choice := part.Choices[0]
		if choice.Index == nil || *choice.Index != 0 || (choice.Delta.Role != "" && choice.Delta.Role != "assistant") {
			return completion{}, errProvider
		}
		switch choice.Reason {
		case "", "stop", "length":
			out.Reason = choice.Reason
		default:
			return completion{}, errProvider
		}
		if choice.Delta.Content != "" {
			if err := emit(choice.Delta.Content); err != nil {
				return completion{}, err
			}
		}
	}
	return completion{}, errProvider
}

// Return false only while the handler can still send an HTTP error.
func serveStream(ctx context.Context, w *observation, target route, in request, used **usage, report func(error)) bool {
	include := in.Options != nil && in.Options.Include
	rc := http.NewResponseController(w)
	started := false
	created := time.Now().Unix()
	id := "chatcmpl-" + w.Header().Get("X-Request-ID")
	send := func(data string) error {
		deadline := time.Now().Add(10 * time.Second)
		if end, ok := ctx.Deadline(); ok && end.Before(deadline) && ctx.Err() == nil {
			deadline = end
		}
		_ = rc.SetWriteDeadline(deadline)
		if _, err := io.WriteString(w, "data: "+data+"\n\n"); err != nil {
			return err
		}
		return rc.Flush()
	}
	chunk := func(delta map[string]string, reason any, counts *usage) error {
		choices := []any{}
		if delta != nil {
			choices = append(choices, map[string]any{"index": 0, "delta": delta, "finish_reason": reason})
		}
		payload := map[string]any{"id": id, "object": "chat.completion.chunk", "created": created, "model": in.Model, "choices": choices}
		if include {
			payload["usage"] = counts
		}
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		return send(string(data))
	}
	emit := func(text string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		delta := map[string]string{"content": text}
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("X-Accel-Buffering", "no")
			started = true
			w.interrupted = true
			delta["role"] = "assistant"
		}
		if err := chunk(delta, nil, nil); err != nil {
			return errDownstream
		}
		if delta["role"] != "" {
			w.firstText()
		}
		return nil
	}
	out, err := target.provider.stream(ctx, target.model, in.Messages, true, emit)
	if err == nil && !started {
		err = errProvider
	}
	report(err)
	if err == nil {
		*used = out.Usage
	}
	if !started {
		return false
	}
	if ctx.Err() == context.Canceled {
		return true
	}
	if err != nil || ctx.Err() != nil {
		code := "provider_error"
		if ctx.Err() == context.DeadlineExceeded {
			code = "provider_timeout"
		}
		_ = send(`{"error":{"message":"Stream interrupted.","type":"server_error","param":null,"code":"` + code + `"}}`)
		return true
	}
	if chunk(map[string]string{}, out.Reason, nil) != nil {
		return true
	}
	if include && chunk(nil, nil, out.Usage) != nil {
		return true
	}
	if send("[DONE]") == nil {
		w.interrupted = false
	}
	return true
}
