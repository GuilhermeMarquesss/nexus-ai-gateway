// Command bench compares two local SSE endpoints from the same Docker network.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const prompt = "Write the numbers from 1 to 12 separated by commas. Only output the numbers."

var incomplete = errors.New("incomplete or invalid SSE response")

type sample struct {
	first, total time.Duration
	tokens       int
}

func readStream(r io.Reader, start time.Time) (sample, error) {
	s := bufio.NewScanner(io.LimitReader(r, 4<<20))
	s.Buffer(make([]byte, 4096), 256<<10)
	var result sample
	finished := false
	for s.Scan() {
		data, ok := strings.CutPrefix(s.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" && finished && result.first > 0 && result.tokens > 0 {
			result.total = time.Since(start)
			return result, nil
		}
		var chunk struct {
			Error   json.RawMessage `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Reason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				Tokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil || chunk.Error != nil {
			return sample{}, incomplete
		}
		for _, c := range chunk.Choices {
			if result.first == 0 && c.Delta.Content != "" {
				result.first = time.Since(start)
			}
			if c.Reason == "stop" || c.Reason == "length" {
				finished = true
			}
		}
		if chunk.Usage != nil {
			result.tokens = chunk.Usage.Tokens
		}
	}
	return sample{}, incomplete
}

func run(client *http.Client, key string, gateway bool) (sample, error) {
	host, model := "ollama:11434", "qwen2.5:0.5b"
	if gateway {
		host, model = "gateway:8090", "local-compat"
	}
	payload := map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": prompt}}, "stream": true, "stream_options": map[string]bool{"include_usage": true}}
	if !gateway {
		payload["max_tokens"] = 512
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return sample{}, err
	}
	req, err := http.NewRequest("POST", "http://"+host+"/v1/chat/completions", bytes.NewReader(data))
	if err != nil {
		return sample{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if gateway {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	start := time.Now()
	res, err := client.Do(req)
	if err != nil {
		return sample{}, errors.New("transport failure")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return sample{}, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	result, err := readStream(res.Body, start)
	if err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	}
	return result, err
}

func main() {
	pairs := flag.Int("pairs", 10, "number of measured pairs")
	flag.Parse()
	key, err := os.ReadFile("/run/client.key")
	if err != nil || len(bytes.TrimSpace(key)) == 0 || *pairs < 1 || *pairs > 1000 {
		fmt.Fprintln(os.Stderr, "expected a local client key and 1 to 1000 pairs")
		os.Exit(1)
	}
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}, Timeout: 130 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	fmt.Println("pair,path,first_text_ms,total_ms,output_tokens")
	for i := 0; i <= *pairs; i++ {
		for j := 0; j < 2; j++ {
			gateway := (i+j)%2 == 1
			path := "direct"
			if gateway {
				path = "gateway"
			}
			result, err := run(client, strings.TrimSpace(string(key)), gateway)
			if err != nil {
				fmt.Fprintf(os.Stderr, "pair %d %s: %v\n", i, path, err)
				os.Exit(1)
			}
			if i > 0 {
				fmt.Printf("%d,%s,%.3f,%.3f,%d\n", i, path, result.first.Seconds()*1000, result.total.Seconds()*1000, result.tokens)
			}
		}
	}
}
