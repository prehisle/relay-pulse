"""内联探测解压回流（internal/probe/inline.go）与 zstd 窗口上限（internal/monitor/probe.go）的变异清单。

  cd /workspace/zdy/rp && python3 .claude/skills/bite-test/scripts/bite_test.py --repo relay-pulse \\
    --runner 'go test' --runner-flags '' --spec relay-pulse/scripts/mutations_probe_decode.py
"""

INLINE = "internal/probe/inline.go"
PROBE = "internal/monitor/probe.go"
INLINE_TESTS = ["./internal/probe/", "-run", "TestInlineProbe_ReadsCompressedResponse", "-count=1"]
ZSTD_TESTS = ["./internal/monitor/", "-run", "TestDecompressBody_ZstdWindowIsCapped", "-count=1"]

CALL = "body, truncated := monitor.DecompressBodyLimited(resp, body, p.maxBodyBytes, cfg.Provider, cfg.Service, cfg.Channel, cfg.Model)"

MUTATIONS = [
    ("内联探测不解压（改动前的样子）", INLINE, CALL, "truncated := false", INLINE_TESTS),
    ("只解 2xx，错误信息留成乱码", INLINE, CALL,
     "truncated := false\n\tif resp.StatusCode < 300 {\n\t\t" + CALL.replace(":=", "=") + "\n\t}", INLINE_TESTS),
    ("解压不受调用方给的上限约束", INLINE, CALL, CALL.replace("p.maxBodyBytes", "DefaultMaxResponseBytes"), INLINE_TESTS),
    ("解压后超限照样往下判", INLINE, "	if truncated {\n", "	if truncated && false {\n", INLINE_TESTS),
    ("压缩过的响应跳过回显检测", INLINE, "if result.Status != 0 && containsAny(body, keyForms) {",
     'if result.Status != 0 && resp.Header.Get("Content-Encoding") == "" && containsAny(body, keyForms) {', INLINE_TESTS),
    ("zstd 窗口用解码库的默认上限", PROBE, ", zstd.WithDecoderMaxWindow(maxZstdWindow))", ")", ZSTD_TESTS),
    ("zstd 窗口上限收得比规范还紧", PROBE, "const maxZstdWindow = 8 << 20", "const maxZstdWindow = 4 << 20", ZSTD_TESTS),
    ("zstd 窗口上限放到 16 MB", PROBE, "const maxZstdWindow = 8 << 20", "const maxZstdWindow = 16 << 20", ZSTD_TESTS),
]
