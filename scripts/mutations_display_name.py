"""写入前查重的变异清单，配合 meta 仓 bite-test：

python3 .claude/skills/bite-test/scripts/bite_test.py --repo relay-pulse --runner 'go test' --runner-flags '' \\
    --spec relay-pulse/scripts/mutations_display_name.py
"""
SRC = "internal/config/display_name.go"
SPELLING = ["./internal/config/", "-run", "TestCreate_RejectsChannelNameTakenUnderAnotherSpellingOfTheProvider", "-count=1"]
OTHERS = ["./internal/config/", "-run", "TestCreate_AnotherProviderMayUseTheSameChannelName", "-count=1"]
DISABLED = ["./internal/config/", "-run", "TestDisabledChannelFreesItsNameUnderAnotherSpellingUntilReenabled", "-count=1"]
STILL_HOLDS = ["./internal/config/", "-run", "TestCreate_DisabledChannelStillHoldsItsDisplayName", "-count=1"]
LOADER = ["./internal/config/", "-run", "TestLoaderAcceptsChannelNameTakenUnderAnotherSpellingOfTheProvider", "-count=1"]

MUTATIONS = [
    ("不再按同一家查", SRC, "{byDisplayName, byProviderSlug}", "{byDisplayName, byDisplayName}", SPELLING),
    ("服务商代号区分大小写", SRC, "strings.ToLower(strings.TrimSpace(r.monitor.Provider))", "strings.TrimSpace(r.monitor.Provider)", SPELLING),
    ("不看是哪一家，只看通道名", SRC, "strings.ToLower(strings.TrimSpace(r.monitor.Provider))", "strings.ToLower(\"\")", OTHERS),
    ("停用的通道也占名字", SRC, "return key, owner, !r.monitor.Disabled", "return key, owner, true", DISABLED),
    ("子行不跟父行一起停用", SRC, "child.monitor.Disabled = child.monitor.Disabled || parent.monitor.Disabled", "child.monitor.Disabled = child.monitor.Disabled || false", DISABLED),
    ("停用的通道在整组相同时也不占名字", SRC, "return key, owner, true", "return key, owner, !r.monitor.Disabled", STILL_HOLDS),
    ("loader 也按同一家查", SRC, "return displayKey{provider: provider, service: m.Service, channel: channel},",
     "return displayKey{provider: strings.ToLower(m.Provider + provider[:0]), service: m.Service, channel: channel},", LOADER),
]
