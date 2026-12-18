package chat

import (
	"context"
	"encoding/json"
)

type ollama struct{ upstream }

func (o ollama) complete(ctx context.Context, model string, messages []message) (completion, error) {
	data, err := o.post(ctx, model, messages)
	if err != nil {
		return completion{}, err
	}
	var out nativeResponse

	if json.Unmarshal(data, &out) != nil || !out.Done || out.Error != nil {
		return completion{}, errProvider
	}
	if out.Reason == "" {
		out.Reason = "stop"
	}
	return validate(out.Message, out.Reason, out.counts())
}

type nativeResponse struct {
	EvalNanos int64           `json:"eval_duration"`
	Prompt    *int64          `json:"prompt_eval_count"`
	Generated *int64          `json:"eval_count"`
	Message   message         `json:"message"`
	Done      bool            `json:"done"`
	Reason    string          `json:"done_reason"`
	Error     json.RawMessage `json:"error"`
}

func (r nativeResponse) counts() *usage {
	u := reportedUsage{Prompt: r.Prompt, Completion: r.Generated}.counts()
	if u != nil {
		u.evalNanos = r.EvalNanos
	}
	return u
}
