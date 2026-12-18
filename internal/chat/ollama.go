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
	var out struct {
		Message message         `json:"message"`
		Done    bool            `json:"done"`
		Reason  string          `json:"done_reason"`
		Error   json.RawMessage `json:"error"`
	}

	if json.Unmarshal(data, &out) != nil || !out.Done || out.Error != nil {
		return completion{}, errProvider
	}
	if out.Reason == "" {
		out.Reason = "stop"
	}
	return validate(out.Message, out.Reason)
}
