# Magpie R3

本轮 4 项修复，均已在对应 issue 下回复分支、提交、compare 链接与测试方式

基线 `b9b74b255`；4 个修复已合并到本地汇总分支 `fix/verify-five-20261213`，各修复分支已发布到 `Flandern1211/magpie`

## 公开发布记录（4 项）

| Issue 或原帖回复 | 改动 | 发布提交 |
| --- | --- | --- |
| [#10031](https://github.com/yetone/magpie/issues/10031#issuecomment-7673991718) | `today`、`week`、`month` 和滚动用量窗口排除未来记录；`All` 与显式范围保持原语义，预设缓存 key 保持稳定 | [31136c485](https://github.com/Flandern1211/magpie/commit/31136c485e317bccce789d8eee34a1c2e8ce04cb) |
| [#10030](https://github.com/yetone/magpie/issues/10030#issuecomment-7673992091) | 用量 CLI 区分未传窗口 flag 与显式空值；`--last=` / `--days=` 返回明确的 missing-value 错误 | [eff351340](https://github.com/Flandern1211/magpie/commit/eff3513407667e3d966686fc74fa2c2db674e1cc) |
| [#9861](https://github.com/yetone/magpie/issues/9861#issuecomment-7673992455) | 同步保留 rotating sign-in 的 `Stay`/`Local` 元数据，并在 preview 与 sync result 中说明留在原计算机的订阅 | [1f425d813](https://github.com/Flandern1211/magpie/commit/1f425d8139e09eec685f01d0f827687ff05ab555) |
| [#9794](https://github.com/yetone/magpie/issues/9794#issuecomment-7673992777) | CLI 更新 GUI 测试 fixture 补上 `via: "npm"`，管理员拒绝提示断言与生产 API 一致 | [7a20283da](https://github.com/Flandern1211/magpie/commit/7a20283daa5b5f4d569a75ce73dd80741ce00550) |

对应分支：`fix/10031-usagefuture`、`fix/10030-usageempty`、`fix/9861-syncstay`、`fix/9794-clitest`，均在 `Flandern1211/magpie`。

## 验证

- #10031 旧代码红测确认未来记录被计入；修复后 usage/CLI 回归重复 3 次通过，真实 CLI 验证 `today` / `last 24h` / `days 1` 排除未来记录，`all` 保留全部；跳过两个基线同样失败的用例后完整 `internal/usage` 通过
- #10030 四种空值形式旧代码静默回退，修复后明确报错；真实 CLI 运行三次覆盖 absent、valid、empty、missing value，聚焦测试与 vet/gofmt/diff 检查通过
- #9861 旧代码第二次同步丢失 `Stay`、CLI 预览静默；修复后 provider/davsync/CLI 聚焦测试通过，双临时 home + loopback WebDAV 真实验收通过，服务端保留 `Stay`，第二台未复制 rotating 凭据
- #9794 旧 fixture 导致中文断言失败；修复后真实 Chromium 目标与相关测试 14/14 通过，GUI source guard 9/9、聚焦 Go guard、语法和 diff 检查通过

## 集成验证

- 汇总分支 `fix/verify-five-20261213` 已合并 4 条修复
- #10030 与 #10031 的同文件测试冲突已解决，两个回归同时保留并通过
- 合并树聚焦测试通过：usage/CLI、provider、davsync、WebDAV CLI
- 合并树 Chromium 测试 14/14 通过
- `go vet ./internal/usage ./internal/cli ./internal/provider ./internal/davsync` 通过
- Windows 构建通过：`magpie-r3.exe`
- 4 个修复分支已推到 `Flandern1211/magpie`，对应 issue 已用英文回复分支、提交、compare 链接、测试方式与未覆盖项
- 未运行完整仓库套件：部分完整包在本机超时或触发既有 Windows 环境失败；WebKit 未验证

## 未覆盖与待处理

- #10031 完整 `internal/cli` 包未跑完，race 不可用；完整 usage 包跳过两个基线同样失败的用例后通过
- #9861 完整 davsync 包超时，provider 全包有无关 Windows 环境失败
- #9794 WebKit 未验证，完整 GUI 包有既有 Windows 环境失败和超时
- 按主仓“外部贡献先发 issue、由维护者审查后合并”的流程，本轮只推 fork 分支并发 issue 回复，未创建 PR
