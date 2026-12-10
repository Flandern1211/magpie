# Magpie R1

本轮 6 项修复，均已在对应 issue 下回复分支、提交、compare 链接与测试方式

基线 `5d9c8e93e`（v0.1.6070）；6 个修复分支已发布到 `Flandern1211/magpie`，本地汇总分支为 `fix/small-issues-20261210`

## 公开发布记录（6 项）

每项均附有 Issue 回复链接，以及对应的 fork 提交

| Issue 或原帖回复 | 改动 | 发布提交 |
| --- | --- | --- |
| [#9175](https://github.com/yetone/magpie/issues/9175#issuecomment-7577245066) | 路由页在宽窗口下不再把“账户与密钥”挤成 336px 的窄侧栏：改为取页面 34%（至多 480px），并保证请求列仍有 764px 的一行宽度 | [088800e73](https://github.com/Flandern1211/magpie/commit/088800e738544c5e83a934e44dadd2c181526aad) |
| [#9501](https://github.com/yetone/magpie/issues/9501#issuecomment-7577617915) | OpenCode 的 gzip 请求体不再被 socket 判定拒掉，改走 WebSocket；对话复用读 `x-opencode-session` | [2a26da6e1](https://github.com/Flandern1211/magpie/commit/2a26da6e1a96d779ce76e5d7f42785c7c1f761fb) |
| [#9499](https://github.com/yetone/magpie/issues/9499#issuecomment-7577618329) | Google 原生 Decisions 回答里补上路由模型，`/v1/systemone` 响应带上 `model`，usage 也记上 `served` | [13efbb188](https://github.com/Flandern1211/magpie/commit/13efbb188ad8407fc30ea353d59c006344be81ab) |
| [#8902](https://github.com/yetone/magpie/issues/8902#issuecomment-7577619535) | 路由不再为名为 ship / steward 的技能写与 Claude Code 内置命令同名的命令桩，旧桩在下次同步被删除 | [e1e074e01](https://github.com/Flandern1211/magpie/commit/e1e074e0145755edb4a42f600d5aeb7ee824d89a) |
| [#9232](https://github.com/yetone/magpie/issues/9232#issuecomment-7577620286) | Warn 不再推进重叠游标，被包裹或重叠的内层 Mask/Block 规则照常脱敏 | [dc1ad02cc](https://github.com/Flandern1211/magpie/commit/dc1ad02cc1781b586d2356ff27409425303bf165) |
| [#9460](https://github.com/yetone/magpie/issues/9460#issuecomment-7577618838) | 工具 schema 的 type 列表（`["number","null"]`）写成单一类型加 nullable，发给 Gemini 中继不再被 Google Proto 拒绝 | [3f57ff69a](https://github.com/Flandern1211/magpie/commit/3f57ff69ae4a699c99a047ac34c0fd485049ff54) |

对应分支：`fix/9175-routing-account-width`、`fix/9501-opencode-gzip-socket`、`fix/9499-google-decide-model`、`fix/8902-router-builtin-command`、`fix/9232-redact-warn-inner-mask`、`fix/9460-gemini-type-list`，均在 `Flandern1211/magpie`。

## 验证

- #9175 旧 CSS 下 routing-accounts-wide 2/2 失败（1200px 页面账号列 336px），修复后 2/2 通过；routing-columns 2/2、routing-request-model 5/5、routing-accounts-narrow 5/5、routing-list-containment 10/10、routing-scroll-end 10/10，合计 36/36；另 routing-rows-widths/stage-wide/own-columns/account-windows-fit 51/51；真实应用里强制并排实测请求列 776px、账号列 408px（旧版 848/336）；WebKit 未安装未跑，routing-rows-fit 在基线同样失败
- #9501 旧实现下 socket 轮次为 0（请求退回 HTTP），修复后 gzip 请求体按 socket 一轮读取并保持，`x-opencode-session` 进入 keep key；聚焦用例连续 5 次通过，Codex/OpenCode socket 相关用例 20.592s 通过；真实 opencode-go 的 Chat 与 Responses 请求均为 HTTP 200，但本机 preset 走 Chat/HTTP，未触达真实 socket，WebSocket 行为由 localhost 真实握手回归覆盖
- #9499 旧实现下 Google decide 回答的 model 为空，修复后带上路由模型名、usage 记上 served；聚焦用例连续 5 次通过，provider 的 Decisions 用例 1.594s、gateway 的 System One 用例 3.619s 通过；`DecideAnswer`/`DecideResult` 只改了 `internal/provider` 内部签名，仓库内调用方同步更新，无外部 API 变化；本机无 Google Decisions 账号，未做真实上游验证
- #8902 旧实现下 /ship 与 /steward 仍被写出命令桩、旧桩不被清理，修复后四条断言全绿；聚焦用例三次重复通过，`-run 'TestSkillRouter'` 171.6s 通过，go vet 与 gofmt 干净；回归使用真实临时文件系统和实际 router/sync 代码，未改动真实 Library 配置
- #9232 旧实现下四个子用例里内层值原样输出、0 脱敏，修复后 redact/masking/maskrec 全绿，gateway 脱敏子集 163.037s 通过，go vet 与 gofmt 干净；回归调用实际 `Mask` 路径，未改动真实脱敏配置
- #9460 旧实现下中继收到 `"type":["string","null"]` 并被 Google Proto 拒绝（400 INVALID_ARGUMENT），修复后收到 `"type":"string"` 与 `"nullable":true`，非 Gemini 模型保持原样；gateway 的 Gemini/Schema/TypeList 相关用例 46.349s 通过，连续 5 次无 flake，go vet 干净；改写以模型名包含 gemini 为准，且只取列表里的第一个非 null 类型；本机无 Databricks/Gemini 中继，未做真实上游验证

## 集成验证

- 合并树聚焦 Go 回归通过：gateway 的 TestOpenCodeGzipTurnGoesOverWebSocket / TestGoogleSystemOneNamesTheModel / TestGeminiRelayTypeList 1.839s，library 的 TestSkillRouterSkipsClaudeBuiltinCommands 2.667s，redact/masking/maskrec 4.661s/7.646s/1.402s
- 受影响的 gateway、provider、library、redact、gui 五个包 `go vet` 干净
- Routing 的六个 Playwright 文件在合并树 36/36 通过（Chromium）
- Windows 发布形态构建通过：`dist/magpie-small-fixes.exe`，图标与版本资源为 0.1.6070
- 变更范围：22 个文件，+623/−32，未新增抽象层，未改动公共 API、配置语义或项目目标
- 6 个修复分支已推到 `Flandern1211/magpie`，对应 issue 已用英文回复分支、提交、compare 链接、测试方式与未覆盖项
- 未运行完整仓库套件：internal/gui 与 internal/library 整包在本机会超时（已知），WebKit 未验证

## 未覆盖与待处理

- 真实上游未覆盖：#9501 的真实 socket（本机 preset 走 Chat/HTTP）、#9499 的真实 Google Decisions、#9460 的真实 Databricks/Gemini 中继；三条都在 issue 回复里写明
- WebKit 浏览器本机未安装，UI 验证只覆盖 Chromium
- internal/gui 与 internal/library 的整包测试在本机会超时，完整仓库套件未运行
- 按主仓“外部贡献先发 issue、由维护者审查后合并”的流程，本轮只推 fork 分支并发 issue 回复，未创建 PR
