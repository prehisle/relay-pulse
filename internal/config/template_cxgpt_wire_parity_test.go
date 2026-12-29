package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// cx-gpt 订阅态族：族内所有模板共享**同一套 wire 形态**（`headers` 与 `body` 两块逐字节相同），
// 模型差异全部由 `{{MODEL}}` 占位符承担，故只有元数据字段（model / request_model /
// self_serve_* / _comment）允许各不相同。
//
// 为什么必须逐字节比、不能 unmarshal 后比结构：body 按**原始字节**上 wire
// （loader 存 json.RawMessage、probe 只做 TrimSpace + 占位符替换），缩进空白也是 wire 的
// 一部分；headers 同理，多一个头少一个头都会改变网关看到的客户端指纹。
//
// 为什么值得守：这套形态取自真 codex CLI 抓包（版本与升级记录见 cx-gpt-arith 的 `_comment`），族内各份是**手工同步**的。升 CLI
// 版本、改一个身份头、调一处缩进——只改其中一份不会有任何运行时报错，只会让族内模型悄悄
// 跑在两套形态上，而那时任何跨模型的可用率比较都不再可比。本测试就是那个报错。
//
// 形态依据与改动纪律写在 cx-gpt-arith 的 `_comment` 里（族内单一真相源）。
const cxGPTWireSourceTemplate = "cx-gpt-arith.json"

// cxGPTWireDerivedTemplates 是源之外的族成员。新增订阅态模板必须登记在这里，
// 漏登记会被 TestCxGPTFamilyMembersAreAllClassified 抓住。
var cxGPTWireDerivedTemplates = []string{
	"cx-gpt56-arith.json",
	"cx-gpt56luna-arith.json",
	"cx-gpt56terra-arith.json",
	"cx-gpt61sol-arith.json",
	"cx-gpt61terra-arith.json",
	"cx-gpt62sol-arith.json",
	"cx-gpt6astra-arith.json",
	"cx-gpt6luna-arith.json",
	"cx-gpt6sol-arith.json",
}

// cxGPTPlatformEraTemplates 是**刻意留在旧平台态形态**的 cx-gpt 模板：假 UA
// `Codex-CLI/1.0`、带 `openai-beta: responses=experimental`、probe 档位 5s/10s。
// 2026-09-16 订阅态转正时按站长决定「只转有 A/B 实测依据的 4 个 request_model」，
// gpt-5.4 不在其中。
//
// 豁免必须是**显式登记的决定**，不能靠命名模式碰巧漏掉——否则哪天有人新建一个
// cx-gpt 模板忘了同步形态，守卫会因为「它也没在族名单里」而放过去。
var cxGPTPlatformEraTemplates = []string{
	"cx-gpt54-arith.json",
}

// 下面三张表钉住「订阅态」这件事本身：没有它们，把全族的 headers 一起换成 `{}` 也能通过「逐字节相同」。
//
// 比的是**解码后**的值，不是文件里的字样。生产发出去的就是解码后的值，而同一个键写两遍、
// 头名大小写不同、转义写法，都能让文件里看着有、实际发出去的却是另一个。

// cxGPTWireHeaders 是必须带的请求头和取值（头名小写）。取自真 codex exec 抓包，版本号不钉在这里，
// 见 assertCxGPTWireShape。
var cxGPTWireHeaders = map[string]string{
	"originator":         "codex_exec",
	"chatgpt-account-id": "{{STABLE_UUID2}}",
	// 会话级字段同组同值（理由见 cx-gpt-arith 的 _comment 与 identity.DeriveSessionUUIDv7）。
	// 退回每请求随机不会有任何症状，只会让上游重新看到 288 会话/天/行。
	"session-id":        "{{SESSION_UUID_V7}}",
	"thread-id":         "{{SESSION_UUID_V7}}",
	"x-codex-window-id": "{{SESSION_UUID_V7}}:0",
	// 也在会话组里：codex 源码把 thread_id 原样写进这个头。2026-09-21 曾按 claude-cli 的规律拆成
	// 每请求随机，有网关据此判「会话标识冲突」拒收，2026-12-29 改回。
	"x-client-request-id":   "{{SESSION_UUID_V7}}",
	"x-codex-beta-features": "remote_compaction_v2",
	"x-codex-routing-hint":  "model={{MODEL}}",
	// codex-cli 0.180.0 起必带的三个（2026-12-29 对照 0.159.2 重抓得出）。安装编号与 metadata 里的同值。
	"x-codex-exclude":               "tools",
	"x-codex-exclude-stream-fields": "delta.sequence_number,reasoning.added.encrypted_content",
	"x-codex-installation-id":       "{{STABLE_UUID}}",
}

// cxGPTWireForbiddenHeaders 是不许出现的请求头，值是理由。
var cxGPTWireForbiddenHeaders = map[string]string{
	"openai-beta":     "这是旧平台态形态的头，2026-09-16 随订阅态删掉了；它回来说明有人把模板 revert 回了平台态",
	"accept-encoding": "真客户端会发，模板刻意不发，理由见 cx-gpt-arith 的 _comment",
}

// cxGPTWireTurnMetadata 是 x-codex-turn-metadata 里必须有的字段。缺了某版 CLI 必发的字段、
// 却报着那一版的版本号，本身就是破绽。
var cxGPTWireTurnMetadata = map[string]any{
	"installation_id":   "{{STABLE_UUID}}",
	"session_id":        "{{SESSION_UUID_V7}}",
	"thread_id":         "{{SESSION_UUID_V7}}",
	"window_id":         "{{SESSION_UUID_V7}}:0",
	"context_window_id": "{{SESSION_UUID_V7}}",
	// 轮次级独立成组：turn 与 root-turn 同值、但与会话组不同（真抓包的关系）。
	"turn_id":      "{{RAND_UUID_V7_2}}",
	"root_turn_id": "{{RAND_UUID_V7_2}}",
	// {{UNIX_MS}} 换成的那个数。占位符带上引号就成了字符串，写死一个数就不是它，都会在这里红。
	"turn_started_at_unix_ms": 1798525442123.0,
	// 0.159.2 起多出来的四个（2026-09-30 对照 0.155.1 重抓得出）。
	// reasoning_effort 必须与 body 的 reasoning.effort 同值，见下方 body 标记。
	"turn_trigger":      "exec",
	"analytics_enabled": true,
	"model":             "{{MODEL}}",
	"reasoning_effort":  "low",
	// 0.180.0 起多出来的一个。
	"history_initialization": "new",
}

var cxGPTPlaceholder = regexp.MustCompile(`\{\{([A-Z0-9_]+)\}\}`)

// fillCxGPTPlaceholders 把占位符换成一眼看得出的值。metadata 要先换再解析，和生产同一个次序：
// 生产只在头的原文里找占位符，写成转义形式的它不认识，会原样发出去。
func fillCxGPTPlaceholders(s string) string {
	return cxGPTPlaceholder.ReplaceAllString(strings.ReplaceAll(s, "{{UNIX_MS}}", "1798525442123"), "<$1>")
}

var cxGPTWireRequiredBodyMarkers = []string{
	// prompt_cache_key 跟会话走：真 codex 的缓存键就是会话级的，一边发着稳定的
	// session-id、一边每请求换缓存键，这个组合本身不是任何真实客户端的形态。
	`"prompt_cache_key": "{{SESSION_UUID_V7}}"`,
	`"model": "{{MODEL}}"`,
	`"{{PROMPT}}"`,
	// 与 turn metadata 里的 reasoning_effort 成对：两处声明的档位不一致，不是真客户端会发的形态。
	`"effort": "low"`,
}

// extractJSONObjectBlock 按**原始文本**取出顶层 `"<key>": { … }` 的大括号块。
//
// 刻意不 unmarshal：本测试要比的就是字节，解析再序列化会把缩进差异抹平，
// 而缩进正是最隐蔽的一类漂移。字符串内的大括号与转义引号都不参与配平。
func extractJSONObjectBlock(t *testing.T, name, raw, key string) string {
	t.Helper()

	marker := "\n\t\"" + key + "\": "
	i := strings.Index(raw, marker)
	if i < 0 {
		t.Fatalf("%s 里找不到顶层字段 %q（缩进漂了或字段被删）——本守卫无法比较，视为失败", name, key)
	}
	start := i + len(marker)
	if start >= len(raw) || raw[start] != '{' {
		t.Fatalf("%s 的 %q 不是一个 JSON 对象——形态已变，本守卫的假设不再成立", name, key)
	}

	depth, inStr, esc := 0, false, false
	for j := start; j < len(raw); j++ {
		c := raw[j]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return raw[start : j+1]
			}
		}
	}
	t.Fatalf("%s 的 %q 大括号不配平——文件被截断", name, key)
	return ""
}

func readCxGPTTemplate(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("读取 cx-gpt 族模板 %s 失败: %v", name, err)
	}
	return string(raw)
}

// assertCxGPTWireShape 检查一份模板发出去的确实是订阅态形态。
// 这是「逐字节相同」之外的第二道闸：相同但都错，仍然是错。
func assertCxGPTWireShape(t *testing.T, name, headers, body string) {
	t.Helper()

	var declared map[string]string
	if err := json.Unmarshal([]byte(headers), &declared); err != nil {
		t.Fatalf("%s 的 headers 不是字符串到字符串的 JSON 对象: %v", name, err)
	}
	sent := make(map[string]string, len(declared))
	for key, value := range declared {
		header := strings.ToLower(key)
		if _, dup := sent[header]; dup {
			t.Errorf("%s 的 headers 里有两个只差大小写的 %s，发出去的是哪个全看 map 遍历顺序", name, header)
		}
		sent[header] = value
	}

	for header, want := range cxGPTWireHeaders {
		if sent[header] != want {
			t.Errorf("%s 的请求头 %s 是 %q，应为 %q——这已经不是对照抓包验证过的那个形态", name, header, sent[header], want)
		}
	}
	for header, why := range cxGPTWireForbiddenHeaders {
		if value, ok := sent[header]; ok {
			t.Errorf("%s 不该有请求头 %s（现在是 %q）：%s", name, header, value, why)
		}
	}

	// 客户端版本在 version 头和 UA 里一共写了三处，升版本时漏改一处，请求就自相矛盾。
	// 只比三处是否一致，不钉具体版本号：版本号该是多少由抓包定，写死在这里只会多一处要改的地方。
	version, ua := sent["version"], sent["user-agent"]
	if version == "" || !strings.HasPrefix(ua, fmt.Sprintf("codex_exec/%s (", version)) ||
		!strings.HasSuffix(ua, fmt.Sprintf("(codex_exec; %s)", version)) {
		t.Errorf("%s 的客户端版本三处不一致：version=%q，user-agent=%q", name, version, ua)
	}

	var metadata map[string]any
	rawMetadata := fillCxGPTPlaceholders(sent["x-codex-turn-metadata"])
	if err := json.Unmarshal([]byte(rawMetadata), &metadata); err != nil {
		t.Fatalf("%s 的 x-codex-turn-metadata 不是 JSON 对象: %v", name, err)
	}
	for field, want := range cxGPTWireTurnMetadata {
		if s, ok := want.(string); ok {
			want = fillCxGPTPlaceholders(s)
		}
		if metadata[field] != want {
			t.Errorf("%s 的 turn metadata 里 %s 是 %#v，应为 %#v", name, field, metadata[field], want)
		}
		// 这个头是整串原样发出去的，写了两遍上游就会看到两遍，解析时只留最后一个会漏掉这件事。
		if n := strings.Count(rawMetadata, `"`+field+`":`); n != 1 {
			t.Errorf("%s 的 turn metadata 里 %s 写了 %d 遍", name, field, n)
		}
	}

	for _, marker := range cxGPTWireRequiredBodyMarkers {
		if !strings.Contains(body, marker) {
			t.Errorf("%s 的 body 缺少必需标记 %s", name, marker)
		}
	}
}

// TestCxGPTSubscriptionFamilyShareWireShape 锁死族内 headers/body 的逐字节一致。
func TestCxGPTSubscriptionFamilyShareWireShape(t *testing.T) {
	const templatesDir = "../../templates"

	srcRaw := readCxGPTTemplate(t, templatesDir, cxGPTWireSourceTemplate)
	srcHeaders := extractJSONObjectBlock(t, cxGPTWireSourceTemplate, srcRaw, "headers")
	srcBody := extractJSONObjectBlock(t, cxGPTWireSourceTemplate, srcRaw, "body")
	assertCxGPTWireShape(t, cxGPTWireSourceTemplate, srcHeaders, srcBody)

	for _, name := range cxGPTWireDerivedTemplates {
		raw := readCxGPTTemplate(t, templatesDir, name)
		headers := extractJSONObjectBlock(t, name, raw, "headers")
		body := extractJSONObjectBlock(t, name, raw, "body")
		assertCxGPTWireShape(t, name, headers, body)

		if headers != srcHeaders {
			t.Errorf("%s 的 headers 与源 %s 不是逐字节相同——族内客户端指纹已分裂，跨模型可用率不再可比\n  源 %d 字节 / 本 %d 字节",
				name, cxGPTWireSourceTemplate, len(srcHeaders), len(headers))
		}
		if body != srcBody {
			t.Errorf("%s 的 body 与源 %s 不是逐字节相同——body 按原始字节上 wire，空白差异同样会改变请求\n  源 %d 字节 / 本 %d 字节",
				name, cxGPTWireSourceTemplate, len(srcBody), len(body))
		}
	}
}

// TestCxGPTFamilyMembersAreAllClassified 防止新增 cx-gpt 模板漏登记：
// templates/ 下每个 cx-gpt*.json 都必须要么是订阅态族成员、要么在平台态豁免名单里。
// 漏登记的那个不受形态守卫保护，能悄悄用一套没验证过的形态上生产。
func TestCxGPTFamilyMembersAreAllClassified(t *testing.T) {
	const templatesDir = "../../templates"

	entries, err := os.ReadDir(templatesDir)
	if err != nil {
		t.Fatalf("读取内置模板目录失败: %v", err)
	}

	classified := map[string]string{cxGPTWireSourceTemplate: "订阅态源"}
	for _, name := range cxGPTWireDerivedTemplates {
		classified[name] = "订阅态派生"
	}
	for _, name := range cxGPTPlatformEraTemplates {
		classified[name] = "平台态豁免"
	}

	found := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") || !strings.HasPrefix(name, "cx-gpt") {
			continue
		}
		found++
		if _, ok := classified[name]; !ok {
			t.Errorf("模板 %s 没有归类：它既不在订阅态族名单里、也不在平台态豁免名单里，因而不受 wire 形态守卫保护。"+
				"新建 cx-gpt 模板时请显式登记到 cxGPTWireDerivedTemplates 或 cxGPTPlatformEraTemplates", name)
		}
	}

	if want := len(classified); found != want {
		t.Errorf("目录里扫到 %d 个 cx-gpt 模板、名单里登记了 %d 个——名单里有文件已被删除（删模板要同步改名单）",
			found, want)
	}
}
