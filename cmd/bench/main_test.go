package main

import (
	"strings"
	"testing"
	"time"
)

func TestReadStream(t *testing.T) {
	const content = `data: {"choices":[{"delta":{"content":"text"},"finish_reason":"stop"}]}

`
	const usage = `data: {"choices":[],"usage":{"completion_tokens":3}}

`
	const done = "data: [DONE]\n\n"
	for _, bad := range []string{content + done, usage + done, content + usage, content + "data: {\"error\":{}}\n" + usage + done} {
		if _, err := readStream(strings.NewReader(bad), time.Now()); err == nil {
			t.Error("invalid sample accepted")
		}
	}
	got, err := readStream(strings.NewReader(content+usage+done), time.Now().Add(-time.Second))
	if err != nil || got.tokens != 3 || got.total < got.first {
		t.Fatal("invalid sample")
	}
}
