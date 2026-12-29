package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
const (
	cxGPTWireSourceTemplate = "cx-gpt-arith.json"

	// cxGPTWireMinHeadersBytes / cxGPTWireMinBodyBytes 防「块提取返回空串或半截 →
	// 比较恒真 → 守卫真空通过」。取值是当前实际长度的一半有余，不贴着写。
	cxGPTWireMinHeadersBytes = 600
	cxGPTWireMinBodyBytes    = 300
)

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

// cxGPTWireRequiredHeaderMarkers 是订阅态身份头的存在性断言。
//
// 这几条是**非真空保障的核心**：没有它们，把全族的 headers 全部替换成 `{}` 也能让
// 「逐字节相同」通过。它们同时钉住了「订阅态」这件事本身的语义——真 codex CLI 发的是
// originator + 整包 turn metadata，缺了就不再是我们 A/B 验证过的那个形态。
var cxGPTWireRequiredHeaderMarkers = []string{
	`"originator": "codex_exec"`,
	`"x-codex-turn-metadata"`,
	`"chatgpt-account-id": "{{STABLE_UUID2}}"`,
	`{{UNIX_MS}}`,
	// 会话级字段同组同值（理由见 cx-gpt-arith 的 _comment 与 identity.DeriveSessionUUIDv7）。
	// x-client-request-id 也在这一组：codex 源码把 thread_id 原样写进这个头。2026-09-21 曾按
	// claude-cli 的规律拆成每请求随机，有网关据此判「会话标识冲突」拒收，2026-12-29 改回。
	`"session-id": "{{SESSION_UUID_V7}}"`,
	`"thread-id": "{{SESSION_UUID_V7}}"`,
	`"x-codex-window-id": "{{SESSION_UUID_V7}}:0"`,
	`\"session_id\":\"{{SESSION_UUID_V7}}\"`,
	`\"thread_id\":\"{{SESSION_UUID_V7}}\"`,
	`\"window_id\":\"{{SESSION_UUID_V7}}:0\"`,
	`\"context_window_id\":\"{{SESSION_UUID_V7}}\"`,
	`"x-client-request-id": "{{SESSION_UUID_V7}}"`,
	// 轮次级独立成组：turn 与 root-turn 同值、但与会话组不同（真抓包的关系）。
	`\"turn_id\":\"{{RAND_UUID_V7_2}}\"`,
	`\"root_turn_id\":\"{{RAND_UUID_V7_2}}\"`,
	// codex-cli 0.159.2 起 turn metadata 必带的四个字段（2026-09-30 对照 0.155.1 重抓得出）。
	// 版本串报 0.159.2 却缺它们＝自相矛盾的形态；全族一起删掉时「逐字节相同」照样通过，
	// 只能靠这里钉。reasoning_effort 必须与 body 的 reasoning.effort 同值，见下方 body 标记。
	`\"turn_trigger\":\"exec\"`,
	`\"analytics_enabled\":true`,
	`\"model\":\"{{MODEL}}\"`,
	`\"reasoning_effort\":\"low\"`,
	// codex-cli 0.180.0 起必带的三个头和一个 metadata 字段（2026-12-29 对照 0.159.2 重抓得出），
	// 钉在这里的理由同上。安装编号在头里和 metadata 里是同一个值（真抓包的关系），两处都要钉。
	`"x-codex-exclude": "tools"`,
	`"x-codex-exclude-stream-fields": "delta.sequence_number,reasoning.added.encrypted_content"`,
	`"x-codex-installation-id": "{{STABLE_UUID}}"`,
	`\"installation_id\":\"{{STABLE_UUID}}\"`,
	`\"history_initialization\":\"new\"`,
}

// cxGPTWireForbiddenHeaderMarkers 钉死「不许回来的东西」：订阅态抓包里没有的，和刻意不照抄的。
// `openai-beta` 是旧平台态形态的头，2026-09-16 随订阅态一并删除；它悄悄回来
// 意味着有人把某份模板 revert 回了平台态，而那正是本守卫要抓的分裂。
var cxGPTWireForbiddenHeaderMarkers = []string{
	"openai-beta",
	"Codex-CLI/1.0",
	// 会话级字段退回每请求随机 = revert 掉 2026-09-21 那次改动。它不会有任何运行时
	// 症状（请求照发、探针照绿），只会让上游重新看到 288 会话/天/行。
	`"session-id": "{{RAND_UUID_V7}}"`,
	`"thread-id": "{{RAND_UUID_V7}}"`,
	// 请求编号退回每请求随机 = 重新与 thread-id 对不上，校验会话元数据的网关会拒收（探针假红）。
	`"x-client-request-id": "{{RAND_UUID_V7}}"`,
	// 真客户端发 accept-encoding: zstd,gzip，模板刻意不发：写上它，Go 就不再自动解压，
	// 探针拿压缩后的字节去找答案，中转商一压缩就恒红。
	"accept-encoding",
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

// assertCxGPTWireShape 检查一份模板的 wire 形态确实是订阅态、且块长度不是空壳。
// 这是「逐字节相同」之外的第二道闸：相同但都错，仍然是错。
func assertCxGPTWireShape(t *testing.T, name, headers, body string) {
	t.Helper()

	if len(headers) < cxGPTWireMinHeadersBytes {
		t.Errorf("%s 的 headers 只有 %d 字节（期望至少 %d）——块提取可能没真正跑起来，或形态被掏空",
			name, len(headers), cxGPTWireMinHeadersBytes)
	}
	if len(body) < cxGPTWireMinBodyBytes {
		t.Errorf("%s 的 body 只有 %d 字节（期望至少 %d）——块提取可能没真正跑起来，或形态被掏空",
			name, len(body), cxGPTWireMinBodyBytes)
	}
	for _, marker := range cxGPTWireRequiredHeaderMarkers {
		if !strings.Contains(headers, marker) {
			t.Errorf("%s 的 headers 缺少订阅态标记 %s——这已经不是 2026-09-16 A/B 验证过的那个形态",
				name, marker)
		}
	}
	// 头名不分大小写，写成 Accept-Encoding 同样算数。
	lowerHeaders := strings.ToLower(headers)
	for _, marker := range cxGPTWireForbiddenHeaderMarkers {
		if strings.Contains(lowerHeaders, strings.ToLower(marker)) {
			t.Errorf("%s 的 headers 出现了不该有的 %q，理由见 cxGPTWireForbiddenHeaderMarkers 的注释", name, marker)
		}
	}
	for _, marker := range cxGPTWireRequiredBodyMarkers {
		if !strings.Contains(body, marker) {
			t.Errorf("%s 的 body 缺少必需标记 %s", name, marker)
		}
	}

	// 客户端版本在 version 头和 UA 里一共写了三处，升版本时漏改一处，请求就自相矛盾。
	// 只比三处是否一致，不钉具体版本号：版本号该是多少由抓包定，写死在这里只会多一处要改的地方。
	var parsed map[string]string
	if err := json.Unmarshal([]byte(headers), &parsed); err != nil {
		t.Fatalf("%s 的 headers 不是字符串到字符串的 JSON 对象: %v", name, err)
	}
	version, ua := parsed["version"], parsed["user-agent"]
	if version == "" || !strings.HasPrefix(ua, fmt.Sprintf("codex_exec/%s (", version)) ||
		!strings.HasSuffix(ua, fmt.Sprintf("(codex_exec; %s)", version)) {
		t.Errorf("%s 的客户端版本三处不一致：version=%q，user-agent=%q", name, version, ua)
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
