# Magpie R2

本轮 4 项修复，均已在对应 issue 下回复分支、提交、compare 链接与测试方式

基线 `e233918c9`；4 个修复已合并到本地汇总分支 `fix/verify-small-20261211`，各修复分支已发布到 `Flandern1211/magpie`

## 公开发布记录（4 项）

| Issue 或原帖回复 | 改动 | 发布提交 |
| --- | --- | --- |
| [#9722](https://github.com/yetone/magpie/issues/9722#issuecomment-7611700947) | CodeBuddy CN 5.0.0 的配置目录优先级与 Magpie 对齐：`WORKBUDDY_CONFIG_DIR` → `CODEBUDDY_CONFIG_DIR` → `~/.codebuddy`，模型与设置写入 IDE 实际读取的文件 | [ae6e0e0fe](https://github.com/Flandern1211/magpie/commit/ae6e0e0fe81f774c7df89804a79495354f7e2819) |
| [#9655](https://github.com/yetone/magpie/issues/9655#issuecomment-7614916887) | Windows GUI 测试 sandbox 补上 `APPDATA`/`LOCALAPPDATA`，Cindy 测试在目录缺失时明确失败而不是数组越界 panic | [f1e6d1821](https://github.com/Flandern1211/magpie/commit/f1e6d18215731fb3576577804d7b4999228edac4) |
| [#9671](https://github.com/yetone/magpie/issues/9671#issuecomment-7614917621) | trace 保留路由组成员的稳定账号 pin，`Weighed` 增加 `accountId`，实时路由图按账号身份保持 A → Relay → B | [a7197741c](https://github.com/Flandern1211/magpie/commit/a7197741c77f507a35ea57caba9374b8a83032f7) |
| [#9712](https://github.com/yetone/magpie/issues/9712#issuecomment-7614919043) | Windows 下 Orca 不再仅凭残留的 Electron 数据目录被识别；必须有实际 exe 或有效注册安装，Claude Code 自动接入语义不变 | [2ca27e421](https://github.com/Flandern1211/magpie/commit/2ca27e4213b26421795280a31efc2f9ed6caa33b) |

对应分支：`fix/9722-codebuddy`、`fix/9655-guitests`、`fix/9671-routeorder`、`fix/9712-orca`，均在 `Flandern1211/magpie`。

## 验证

- #9722 旧实现下 `TestCodeBuddyConfigDirPrecedence` 失败，确认 Magpie 写到错误的临时配置目录；修复后五个子用例通过，全部 `TestCodeBuddy` 重复三次通过，站点文档/搜索聚焦测试 29/29 通过，三平台 `go vet`、`gofmt`、`git diff --check` 干净；真实 Windows 环境变量、临时目录、`models.json`/`settings.json` 写入读回及用户模型/API key 保留已验收，本机未安装 CodeBuddy IDE，未做真实模型选择器验收
- #9655 旧实现下 4 个 import 测试以 `%AppData% is not defined` 失败，Cindy 测试数组越界 panic，均稳定复现；修复后聚焦测试三轮 21 通过、3 预期 Windows 跳过，Cindy 相关 9 项通过，vet/gofmt/diff 检查干净；完整 `internal/gui` 包仍失败并超时，但未修改基线同样失败相同 3 项并超时，无新增回归
- #9671 后端身份回归旧代码因 trace 丢失账号 pin 而失败，修复后通过并连续重复 10 次；真实 Chromium 旧代码渲染 A → B → Relay，修复后 A → Relay → B；32 个相关路由测试、9 个 GUI source guard、相关 gateway/provider/GUI Go 测试及 vet/gofmt/diff/JS 语法检查通过
- #9712 Windows 回归旧代码 4/4 失败（残留数据目录被误判为 Orca），修复后 10/10 通过；全部 Orca 与相关桌面检测测试通过；真实本机只读验收确认 Orca 1.4.290 正常识别、残留数据无 exe 时修复前误报而修复后不报、Claude-Code-only 自动接入行为不变，并截取隔离 Agents 页面

## 集成验证

- 合并树聚焦回归通过：#9722 的 `TestCodeBuddy` 全部通过；#9655 的 4 个 import 与 Cindy 测试通过；#9671 的 `TestGroupMemberAccountsTraceIdentity` 等 4 项通过；#9712 的 `TestOrcaFound` 与 Windows 回归通过
- 合并树真实 Chromium 验收通过：A → Relay → B
- `go vet -tags nogui ./internal/gateway ./internal/gui ./internal/agent ./internal/sessions` 通过
- Windows 发布形态构建通过：`magpie-r2.exe`
- 变更范围：21 个文件，+336/−36；未新增抽象层，未改动项目目标
- 4 个修复分支已推到 `Flandern1211/magpie`，对应 issue 已用英文回复分支、提交、compare 链接、测试方式与未覆盖项
- 未运行完整仓库套件：`internal/gui`、`internal/gateway`、`internal/agent` 的完整包在本机会超时或触发既有 Windows 环境失败；WebKit 未安装未验证

## 未覆盖与待处理

- #9655 完整 `internal/gui` 包基线同样失败并超时，已在 issue 回复中写明
- #9671 WebKit 未安装未跑，完整三包 Go 测试存在无关环境失败和超时
- #9712 完整 `internal/agent` 包未跑到结束；真实 HKCU `InstallLocation` 缺少冒号是独立既有问题，未纳入本次修复
- 按主仓“外部贡献先发 issue、由维护者审查后合并”的流程，本轮只推 fork 分支并发 issue 回复，未创建 PR
