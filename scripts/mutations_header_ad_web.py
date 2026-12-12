# HeaderAd 前端守卫的变异清单（bite-test）。在 meta 仓根目录执行（runner 需把原 node_modules 软链进副本）：
#   python3 .claude/skills/bite-test/scripts/bite_test.py --repo relay-pulse/frontend \
#       --runner <软链 node_modules 后 exec npx vitest run 的脚本绝对路径> --runner-flags '' \
#       --spec relay-pulse/scripts/mutations_header_ad_web.py
T = ["src/components/headerAd.test.tsx"]
F = "src/components/HeaderAd.tsx"
H = "src/hooks/useMonitorData.ts"
MUTATIONS = [
    ("链接校验放宽为任意 https 前缀", F, r"!/^https:\/\/[^/@?#:]/i.test(url)", r"!/^https:/i.test(url)", T),
    ("链接不再用浏览器解析器核对凭据", F, "u.username === '' && u.password === ''", "true", T),
    ("链接不再拦非法端口", F, "    return false; // 非法端口", "    return true; // 非法端口", T),
    ("链接不再拒绝不安全字符", F, "if (hasUnsafeChars(url) || !/^https", "if (!/^https", T),
    # 图片的不安全字符由 AD_ASSET_PATH（站内）与 isSafeLink（https）各自覆盖，不再单列。
    ("不安全字符漏掉控制字符", F, r"[\p{Cc}\p{Cf}", r"[\p{Cf}", T),
    ("不安全字符漏掉格式字符", F, r"\p{Cc}\p{Cf}\p{Z}", r"\p{Cc}\p{Z}", T),
    ("不安全字符漏掉反斜杠", F, r"\s\\]/u", r"\s]/u", T),
    ("链接校验整体失效", F, "if (!isSafeLink(ad.link_url) || ", "if (", T),
    ("站内图片规则放宽为 / 开头即可（协议相对 //host 也会放行）", F, "return AD_ASSET_PATH.test(url) || ", "return url.startsWith('/') || ", T),
    ("站内图片扩展名放行 svg/gif", F, "\\.(png|jpe?g|webp)$/i;", "\\.(png|jpe?g|webp|svg|gif)$/i;", T),
    ("站内图片允许子目录", F, "[A-Za-z0-9._-]*\\.(png", "[A-Za-z0-9._/-]*\\.(png", T),
    ("图片非站内时一律放行", F, "|| isSafeLink(url);\n}", "|| true;\n}", T),
    ("主图加载失败不再隐藏", F, "onError={markFailed(ad.image_url)}", "onError={() => undefined}", T),
    ("浅色图加载失败不再退回主图", F, "onError={markFailed(lightSrc)}", "onError={() => undefined}", T),
    ("浅色图不再校验地址", F, "    isSafeImage(ad.image_url_light) &&\n", "", T),
    ("主图失败判断丢失（浅色图失败也整体隐藏）", F, "|| failed.includes(ad.image_url)) {", "|| failed.length > 0) {", T),
    ("主图不带深色主题类（浅色主题下两张同时显示）", F, "${lightSrc ? ' header-ad-dark' : ''}", "", T),
    ("浅色图不带主题类", F, "${imgClass} header-ad-light`}", "${imgClass}`}", T),
    ("浅色图与主图相同时仍当两张",  F, "    ad.image_url_light !== ad.image_url &&\n", "", T),
    ("地址变化时不在渲染期重置（A→B→A 回来仍隐藏）", F, "    setFailState({ key: srcKey, srcs: [] });\n", "", T),
    ("角标回到右上角", F, "absolute bottom-0 right-0", "absolute top-0 right-0", T),
    ("类型守卫丢掉浅色图", H, "if (typeof image_url_light === 'string' && image_url_light !== '') ad.image_url_light = image_url_light;", "", T),
    ("类型守卫放行非字符串浅色图", H, "typeof image_url_light === 'string' && ", "", T),
    ("去掉 sponsored 标注", F, 'rel="sponsored noopener noreferrer"', 'rel="noopener noreferrer"', T),
    ("去掉广告角标文字", F, "        {label}\n      </span>", "      </span>", T),
    ("类型守卫放行非字符串链接", H, "typeof link_url !== 'string')", "false)", T),
    # 「去掉 typeof raw !== 'object'」不列：对原始值解构得到的字段全是 undefined，后面的字符串检查照样拒绝，变异语义不变。
]
