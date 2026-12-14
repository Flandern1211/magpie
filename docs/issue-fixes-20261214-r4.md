# Magpie R4

本轮 8 项修复，均已在对应 issue 下回复分支、提交、compare 链接与测试方式

基线 `d4ac6cbfb`；8 个修复已合并到本地汇总分支 `fix/integrate-r4`，各修复分支已发布到 `Flandern1211/magpie`

## 公开发布记录（8 项）

| Issue 或原帖回复 | 改动 | 发布提交 |
| --- | --- | --- |
| [#10136](https://github.com/yetone/magpie/issues/10136#issuecomment-7691290215) | 中继上的 GPT-6.3 Astra 在 Codex 里选了 Persistent（∞）却没有 `model_messages.persistent_turn_budget`，补齐预算指令与截止时间模板 | [f5124b28e](https://github.com/Flandern1211/magpie/commit/f5124b28e267210d4474a96e0288d3dfbf154753) |
| [#10109](https://github.com/yetone/magpie/issues/10109#issuecomment-7691290801) | GUI 测试 `group-plan-preview` 用 `scrollIntoView` 抢在页面自己回滚之前点击，改用 reader 的 `reach` | [126767560](https://github.com/Flandern1211/magpie/commit/1267675608ed99ca068593a372b7d05ba241da1c) |
| [#10092](https://github.com/yetone/magpie/issues/10092#issuecomment-7691291378) | Codex `/model` 里同名的 `auto/` 与 `group/` 路由组显示成同一行，写出的 catalog 补上各自 ref | [5cb205b8d](https://github.com/Flandern1211/magpie/commit/5cb205b8d09843e59d9d7444c79c10e41aba7b56) |
| [#9776](https://github.com/yetone/magpie/issues/9776#issuecomment-7691291890) | Cursor Private Inference 3.33.38 在注册表改名为 `Grok Build Private Inference`，Windows 检测同时接受两个名字 | [62769c54e](https://github.com/Flandern1211/magpie/commit/62769c54e0b3fdb258b71438b389e708776b04dd) |
| [#9483](https://github.com/yetone/magpie/issues/9483#issuecomment-7691292771) | `toolLoopGuard` 漏掉重复的 `go test -bench`，因为每轮的 ns/op、B/op 抖动让哈希不同 | [2e554b755](https://github.com/Flandern1211/magpie/commit/2e554b755d115e909514fe0585bc2f05cfaad6c7) |
| [#9455](https://github.com/yetone/magpie/issues/9455#issuecomment-7691293379) | 切回 Routing 时连线先淡再变亮：重新可见的那一帧禁用过渡，直接画出当前状态 | [30a8c0fe5](https://github.com/Flandern1211/magpie/commit/30a8c0fe53e037b1e95fac04f6990d8aadb4beeb) |
| [#8886](https://github.com/yetone/magpie/issues/8886#issuecomment-7691294132) | 两个 GUI 分配测试读全进程 `TotalAlloc`，负载下被别的 goroutine 拖红，改为取五轮最小值 | [9f4a4cb97](https://github.com/Flandern1211/magpie/commit/9f4a4cb97ce66aa29ff66ba8bdc81d365f2d7460) |
| [#8797](https://github.com/yetone/magpie/issues/8797#issuecomment-7691294671) | `TestAllowancesCountFromTheReading` 负载下缓存分钟已过期而重读，改为注入时钟固定在读数时刻 | [b5abae204](https://github.com/Flandern1211/magpie/commit/b5abae204cb616001b5b587e9494f5820dfd189c) |

对应分支：`fix/10136-persistentbudget`、`fix/10109-webkitrotate`、`fix/10092-grouplabels`、`fix/9776-cursorgrok`、`fix/9483-benchloop`、`fix/9455-edgefade`、`fix/8886-alloc`、`fix/8797-clockassert`，均在 `Flandern1211/magpie`。

## 验证

- #10136 `codexcat` 红→绿；真实 Codex CLI 0.177.4 离线 `codex debug models` 显示 6.3 有预算、6.2 无预算；未花 token
- #10109 负载下 A/B 旧 4/88 失败、新 0/88；基线对比确认 1024px 失败为既有
- #10092 两个目录测试红→绿；真实 `magpie-models.json` 从两行同名变为带 `auto/nebula` 与 `group/manual`
- #9776 注册表 seam 红→绿，覆盖两个接受名与四类拒绝名
- #9483 网关 handler 真实验收，重复循环停止、vendor 0 次；对照组 1 次
- #9455 真实 Chromium 逐帧 opacity，旧资源树有完整淡入曲线；重复两次通过
- #8886 单轮注入 20 MB 突发时基线失败、修复后通过；`web_compress` 两项测试 `-count=3` 通过
- #8797 人为延迟 11 秒时基线失败、修复后通过；`TestAllowances` 组 `-count=3` 通过

## 集成验证

- 汇总分支 `fix/integrate-r4` 已合并 8 条修复，无冲突
- `go build ./...`、`GOOS=windows go build ./...`、`go vet ./internal/...` 通过
- 合并树聚焦测试通过：`internal/codexcat`、`internal/gateway`（tool loop）、`internal/agent`（Cursor/Codex group）、`internal/gui`（分配、静态文件、group preview）
- 合并树 Chromium 测试 14/14 通过（`routing-wires-first-show`、`group-plan-preview`）
- `internal/provider` 合并树失败集合与未修改基线 `d4ac6cbfb` 完全一致（16 项，均为本机环境相关）
- 8 个修复分支已推到 `Flandern1211/magpie`，对应 issue 已用英文回复

## 未覆盖与待处理

- #10136 未跑真实中继 provider 的在线请求
- #10109 未验证 WebKit，1024px 用例失败为既有问题
- #9776 未跑真实 3.33.38 安装包
- #9455 未验证 WebKit；`routing-pulse-composited` 失败为既有问题
- #8886、#8797 未跑完整包；`-race` 不可用
- 未运行完整 `internal/gui`、`internal/agent` 包（超时）
- 按主仓“外部贡献先发 issue、由维护者审查后合并”的流程，本轮只推 fork 分支并发 issue 回复，未创建 PR
