# Orange 定时降智检测

日期：2026-11-30

## 功能

- 管理端页面沿用原智商测试的三步流程，使用「1. 分组选择 → 2. 提示词与答案 → 3. 最终结果」，分组选择复用 `StepGroups`。原智商测试页面与入口已移除，其分组调度服务保留给降智检测使用。
- 可多选 1-50 个 OpenAI / Anthropic / 组合分组（保存上限 20 个），为每个分组各发送一次检测请求；实际账号由该分组的网关调度器选择，与智商测试同一套 `OrangeIQGroupTestService`。
- 每题可配置提示词、标准答案、整数或精确文本判定；支持模板题、模型、思考等级和「只输出最终答案」。
- 使用标准五段 cron 配置执行时间，默认 `0 * * * *`，即每小时整点；按服务配置时区执行。
- 定时检测开关与普通用户展示开关独立，默认关闭；展示关闭不影响已启用的定时任务。
- 提供「立即检测一次」，后台执行并轮询结果，便于保存配置后马上验证。
- 最新一轮结果保存在 Orange `orange_settings` 私有 JSON 键中；布尔开关查询只扫描白名单，不读取题目和回答文档。
- 普通用户登录后可从 Token 排行下方进入页面，查看最近检测时间、分组、使用模型、思考等级、题目、模型回答、标准答案和判定。服务端同时校验展示开关，并移除命中账号信息。

## API

- `GET/PUT /api/v1/admin/orange/downgrade-test/config`
- `GET /api/v1/admin/orange/downgrade-test/latest`
- `POST /api/v1/admin/orange/downgrade-test/run`
- `GET /api/v1/orange/downgrade-test/latest`（需登录且展示开关开启）

## 验证

- Go 分组配置校验、定时表达式、公开接口门控、账号信息裁剪及 server 构建通过。
- 前端 TypeScript、ESLint、生产构建及 locale 回归测试通过。
- WSLC 部署脚本 40 项安全自测通过；发布前 PostgreSQL、Redis 和 `http://127.0.0.1:8080/health` 健康。
