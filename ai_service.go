package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

func fallbackModelsForProvider(p AIProvider) []string {
	switch p.ID {
	case "openai":
		return []string{"gpt-4o-mini", "gpt-4o", "gpt-4.1-mini"}
	case "anthropic":
		return []string{"claude-3-5-haiku-latest", "claude-3-5-sonnet-latest", "claude-3-7-sonnet-latest"}
	case "gemini":
		return []string{"gemini-2.0-flash", "gemini-2.5-flash", "gemini-1.5-flash"}
	case "deepseek":
		return []string{"deepseek-chat", "deepseek-reasoner"}
	default:
		return nil
	}
}

func fetchModelsForProvider(ctx context.Context, p AIProvider) []AIModelOption {
	hasAccount := p.ID == "deepseek" && (p.AccountLoggedIn || strings.TrimSpace(p.AccountToken) != "")
	keyMissing := !p.IsCustom && p.RequiresKey && strings.TrimSpace(p.APIKey) == "" && !hasAccount
	if keyMissing {
		fb := fallbackModelsForProvider(p)
		out := make([]AIModelOption, 0, len(fb))
		for _, m := range fb {
			out = append(out, AIModelOption{
				ProviderID:   p.ID,
				ProviderName: p.Name,
				ModelID:      m,
				Disabled:     true,
				Reason:       "未配置 Key",
			})
		}
		return out
	}

	baseURL := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if baseURL == "" {
		return nil
	}

	client := &http.Client{Timeout: 6 * time.Second}
	var ids []string

	switch p.Protocol {
	case "ollama":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/tags", nil)
		if err == nil {
			if resp, err := client.Do(req); err == nil {
				defer resp.Body.Close()
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					var body struct {
						Models []struct {
							Name string `json:"name"`
						} `json:"models"`
					}
					if json.NewDecoder(resp.Body).Decode(&body) == nil {
						for _, m := range body.Models {
							if strings.TrimSpace(m.Name) != "" {
								ids = append(ids, strings.TrimSpace(m.Name))
							}
						}
					}
				}
			}
		}

	case "gemini":
		u := fmt.Sprintf("%s/models?key=%s", baseURL, strings.TrimSpace(p.APIKey))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err == nil {
			if resp, err := client.Do(req); err == nil {
				defer resp.Body.Close()
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					var body struct {
						Models []struct {
							Name                       string   `json:"name"`
							SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
						} `json:"models"`
					}
					if json.NewDecoder(resp.Body).Decode(&body) == nil {
						for _, m := range body.Models {
							supportsGen := len(m.SupportedGenerationMethods) == 0
							for _, meth := range m.SupportedGenerationMethods {
								if meth == "generateContent" {
									supportsGen = true
									break
								}
							}
							if supportsGen {
								name := strings.TrimPrefix(m.Name, "models/")
								if name != "" {
									ids = append(ids, name)
								}
							}
						}
					}
				}
			}
		}

	case "anthropic":
		modelsURL := baseURL + "/v1/models"
		if strings.HasSuffix(baseURL, "/v1") {
			modelsURL = baseURL + "/models"
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
		if err == nil {
			if k := strings.TrimSpace(p.APIKey); k != "" {
				req.Header.Set("x-api-key", k)
			}
			req.Header.Set("anthropic-version", "2023-06-01")
			if resp, err := client.Do(req); err == nil {
				defer resp.Body.Close()
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					var body struct {
						Data []struct {
							ID string `json:"id"`
						} `json:"data"`
					}
					if json.NewDecoder(resp.Body).Decode(&body) == nil {
						for _, m := range body.Data {
							if strings.TrimSpace(m.ID) != "" {
								ids = append(ids, strings.TrimSpace(m.ID))
							}
						}
					}
				}
			}
		}

	default: // "openai" (OpenAI, DeepSeek, Custom OpenAI-compatible)
		modelsURL := baseURL + "/models"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
		if err == nil {
			reqClient := client
			if k := strings.TrimSpace(p.APIKey); k != "" {
				req.Header.Set("Authorization", "Bearer "+k)
			} else if p.ID == "deepseek" && strings.TrimSpace(p.AccountToken) != "" && isStrictDeepSeekInferenceOrigin(modelsURL) {
				// Strictly bind DeepSeek account token to https://api.deepseek.com with redirects disabled
				req.Header.Set(deepseekTokenHeader, strings.TrimSpace(p.AccountToken))
				reqClient = newStrictDeepSeekHTTPClient(6 * time.Second)
			}
			if resp, err := reqClient.Do(req); err == nil {
				defer resp.Body.Close()
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					var body struct {
						Data []struct {
							ID string `json:"id"`
						} `json:"data"`
					}
					if json.NewDecoder(resp.Body).Decode(&body) == nil {
						for _, m := range body.Data {
							id := strings.TrimSpace(m.ID)
							if id != "" {
								ids = append(ids, id)
							}
						}
					}
				}
			}
		}
	}

	if len(ids) == 0 {
		ids = fallbackModelsForProvider(p)
	}
	sort.Strings(ids)

	// Deduplicate
	seen := make(map[string]bool, len(ids))
	out := make([]AIModelOption, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, AIModelOption{
			ProviderID:   p.ID,
			ProviderName: p.Name,
			ModelID:      id,
			Disabled:     false,
		})
	}
	return out
}

// FetchAllAIModels concurrently gathers models from all configured providers.
// Non-custom providers without an API Key have their models returned with Disabled=true.
func FetchAllAIModels(providers []AIProvider) []AIModelOption {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	results := make([][]AIModelOption, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Add(1)
		go func(idx int, prov AIProvider) {
			defer wg.Done()
			results[idx] = fetchModelsForProvider(ctx, prov)
		}(i, p)
	}
	wg.Wait()

	var all []AIModelOption
	for _, list := range results {
		all = append(all, list...)
	}
	return all
}

// TranslateOCRLines translates each recognized OCR line into targetLang using the configured AI provider & model,
// preserving strict 1-to-1 line correspondence so each translation can be overlaid back in place on the image.
func TranslateOCRLines(provider AIProvider, modelID string, targetLang string, lines []OCRLine) ([]string, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(modelID) == "" {
		return nil, fmt.Errorf("请先在「屏幕截图」设置中选择翻译模型")
	}
	hasAccount := provider.ID == "deepseek" && strings.TrimSpace(provider.AccountToken) != ""
	if !provider.IsCustom && provider.RequiresKey && strings.TrimSpace(provider.APIKey) == "" && !hasAccount {
		return nil, fmt.Errorf("提供商 %s 尚未配置 API Key 或登录账号", provider.Name)
	}
	if strings.TrimSpace(targetLang) == "" {
		targetLang = "简体中文"
	}

	inputs := make([]string, len(lines))
	for i, ln := range lines {
		inputs[i] = ln.Text
	}
	inJSON, _ := json.Marshal(inputs)

	systemPrompt := fmt.Sprintf(
		"You are a precise image OCR translator. Translate every string in the input JSON array into %s. "+
			"Keep translations concise so they fit the original image bounding box. "+
			"Return ONLY a valid JSON array of strings with the EXACT SAME length (%d) and order as the input. "+
			"Do not wrap in markdown code fences or add any explanation.",
		targetLang, len(inputs),
	)
	userPrompt := string(inJSON)

	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()

	rawText, err := callAIProviderChat(ctx, provider, modelID, systemPrompt, userPrompt)
	if err != nil {
		return nil, err
	}

	parsed, err := parseTranslatedArray(rawText, len(inputs))
	if err != nil {
		return nil, err
	}
	return parsed, nil
}

func callAIProviderChat(ctx context.Context, p AIProvider, modelID, systemPrompt, userPrompt string) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if baseURL == "" {
		return "", fmt.Errorf("提供商 %s 未配置 Base URL", p.Name)
	}
	client := &http.Client{Timeout: 35 * time.Second}

	switch p.Protocol {
	case "anthropic":
		endpoint := baseURL + "/v1/messages"
		if strings.HasSuffix(baseURL, "/v1") {
			endpoint = baseURL + "/messages"
		}
		payload := map[string]any{
			"model":      modelID,
			"max_tokens": 4096,
			"system":     systemPrompt,
			"messages": []map[string]string{
				{"role": "user", "content": userPrompt},
			},
		}
		bodyBytes, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("anthropic-version", "2023-06-01")
		if k := strings.TrimSpace(p.APIKey); k != "" {
			req.Header.Set("x-api-key", k)
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Anthropic HTTP %d: %s", resp.StatusCode, truncateErr(string(raw)))
		}
		var out struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", err
		}
		for _, c := range out.Content {
			if c.Text != "" {
				return c.Text, nil
			}
		}
		return "", fmt.Errorf("Anthropic 返回内容为空")

	case "gemini":
		endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", baseURL, modelID, strings.TrimSpace(p.APIKey))
		payload := map[string]any{
			"systemInstruction": map[string]any{
				"parts": []map[string]string{{"text": systemPrompt}},
			},
			"contents": []map[string]any{
				{
					"role":  "user",
					"parts": []map[string]string{{"text": userPrompt}},
				},
			},
		}
		bodyBytes, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Gemini HTTP %d: %s", resp.StatusCode, truncateErr(string(raw)))
		}
		var out struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", err
		}
		if len(out.Candidates) > 0 && len(out.Candidates[0].Content.Parts) > 0 {
			return out.Candidates[0].Content.Parts[0].Text, nil
		}
		return "", fmt.Errorf("Gemini 返回内容为空")

	case "ollama":
		endpoint := baseURL + "/api/chat"
		payload := map[string]any{
			"model":  modelID,
			"stream": false,
			"messages": []map[string]string{
				{"role": "system", "content": systemPrompt},
				{"role": "user", "content": userPrompt},
			},
		}
		bodyBytes, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Ollama HTTP %d: %s", resp.StatusCode, truncateErr(string(raw)))
		}
		var out struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", err
		}
		return out.Message.Content, nil

	default: // OpenAI-compatible (OpenAI, DeepSeek, Custom OpenAI)
		endpoint := baseURL + "/chat/completions"
		payload := map[string]any{
			"model":       modelID,
			"temperature": 0.2,
			"messages": []map[string]string{
				{"role": "system", "content": systemPrompt},
				{"role": "user", "content": userPrompt},
			},
		}
		bodyBytes, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		reqClient := client
		if k := strings.TrimSpace(p.APIKey); k != "" {
			req.Header.Set("Authorization", "Bearer "+k)
		} else if p.ID == "deepseek" && strings.TrimSpace(p.AccountToken) != "" {
			if !isStrictDeepSeekInferenceOrigin(endpoint) {
				return "", fmt.Errorf("安全策略：DeepSeek 账号令牌仅允许发送至官方 %s", deepseekInferenceOrigin)
			}
			req.Header.Set(deepseekTokenHeader, strings.TrimSpace(p.AccountToken))
			reqClient = newStrictDeepSeekHTTPClient(35 * time.Second)
		}
		resp, err := reqClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("API HTTP %d: %s", resp.StatusCode, truncateErr(string(raw)))
		}
		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", err
		}
		if len(out.Choices) > 0 {
			return out.Choices[0].Message.Content, nil
		}
		return "", fmt.Errorf("模型返回内容为空")
	}
}

func parseTranslatedArray(raw string, expected int) ([]string, error) {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "```") {
		if idx := strings.Index(cleaned, "\n"); idx >= 0 {
			cleaned = cleaned[idx+1:]
		}
		cleaned = strings.TrimSuffix(strings.TrimSpace(cleaned), "```")
		cleaned = strings.TrimSpace(cleaned)
	}
	start := strings.Index(cleaned, "[")
	end := strings.LastIndex(cleaned, "]")
	if start >= 0 && end > start {
		cleaned = cleaned[start : end+1]
	}

	var arr []string
	if err := json.Unmarshal([]byte(cleaned), &arr); err != nil {
		// Fallback: split by newline if model returned plain lines
		rawLines := strings.Split(strings.TrimSpace(raw), "\n")
		if len(rawLines) == expected {
			return rawLines, nil
		}
		return nil, fmt.Errorf("解析翻译结果失败: %v", err)
	}
	for len(arr) < expected {
		arr = append(arr, "")
	}
	if len(arr) > expected {
		arr = arr[:expected]
	}
	return arr, nil
}

func truncateErr(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 180 {
		return s[:180] + "..."
	}
	return s
}
