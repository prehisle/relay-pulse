package monitor

import "testing"

// Antigravity 的回包只有 data: 行、没有 event: 行，且比 Gemini 多包一层 response。
// 帧的形状取自 2027-01-02 经 ccyou 的真实回包，签名与 id 已缩短。
func TestExtractTextFromSSE_Antigravity(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "正文分两帧，末尾带空文本与安全信号帧",
			body: `data: {"response": {"candidates": [{"content": {"role": "model","parts": [{"text": "RP_ANSWER="}]}}],"modelVersion": "gemini-4-neon"},"traceId": "a","metadata": {}}` + "\n\n" +
				`data: {"response": {"candidates": [{"content": {"role": "model","parts": [{"text": "75"}]}}]},"traceId": "a","metadata": {}}` + "\n\n" +
				`data: {"response": {"candidates": [{"content": {"role": "model","parts": [{"thoughtSignature": "x","text": ""}]},"finishReason": "STOP"}]},"traceId": "a"}` + "\n\n" +
				`data: {"response": {},"traceId": "a","metadata": {"safetySignals": {}}}` + "\n\n",
			want: "RP_ANSWER=75",
		},
		{
			name: "答案只出现在思考里不算正文",
			body: `data: {"response": {"candidates": [{"content": {"parts": [{"thought": true,"text": "RP_ANSWER=75"}]}}]}}` + "\n\n",
			want: "",
		},
		{
			name: "不带外层的 Gemini 流同样排除思考",
			body: `data: {"candidates": [{"content": {"parts": [{"thought": true,"text": "想一想"},{"text": "RP_ANSWER=75"}]}}]}` + "\n\n",
			want: "RP_ANSWER=75",
		},
		{
			name: "带未知事件类型的外层不放行",
			body: `data: {"type": "codex.future","response": {"candidates": [{"content": {"parts": [{"text": "RP_ANSWER=75"}]}}]}}` + "\n\n",
			want: "",
		},
		{
			name: "Anthropic 正文帧上附带的外层不算正文",
			body: `data: {"type": "content_block_delta","delta": {"type": "thinking_delta","thinking": "想一想"},"response": {"candidates": [{"content": {"parts": [{"text": "RP_ANSWER=75"}]}}]}}` + "\n\n",
			want: "",
		},
		{
			name: "Chat 帧上附带的外层不算正文",
			body: `data: {"choices": [{"delta": {"content": "wrong"}}],"response": {"candidates": [{"content": {"parts": [{"text": "RP_ANSWER=75"}]}}]}}` + "\n\n",
			want: "wrong",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AggregateResponseText([]byte(tt.body)); got != tt.want {
				t.Errorf("AggregateResponseText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSSEDigest_AntigravityFinishReason(t *testing.T) {
	var d SSEDigest
	d.absorb(map[string]any{"response": map[string]any{"candidates": []any{map[string]any{"finishReason": "MAX_TOKENS"}}}})
	if d.StopReason != "MAX_TOKENS" {
		t.Errorf("StopReason = %q, want MAX_TOKENS", d.StopReason)
	}
}
