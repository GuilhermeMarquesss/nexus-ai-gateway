package chat

import (
	"context"
	"encoding/json"
)

type openAICompatible struct{ upstream }

func (o openAICompatible) complete(ctx context.Context, model string, messages []message) (completion, error) {
	data, err := o.post(ctx, model, messages)
	if err != nil {
		return completion{}, err
	}
	var out struct {
		Usage   reportedUsage   `json:"usage"`
		Object  string          `json:"object"`
		Error   json.RawMessage `json:"error"`
		Choices []struct {
			Index   *int    `json:"index"`
			Message message `json:"message"`
			Reason  string  `json:"finish_reason"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &out) != nil || out.Object != "chat.completion" || out.Error != nil || len(out.Choices) != 1 {
		return completion{}, errProvider
	}
	choice := out.Choices[0]
	if choice.Index == nil || *choice.Index != 0 {
		return completion{}, errProvider
	}
	return validate(choice.Message, choice.Reason, out.Usage.counts())
}
