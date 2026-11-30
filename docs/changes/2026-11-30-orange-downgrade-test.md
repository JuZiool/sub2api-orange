# Orange 定时降智检测

日期：2026-11-30

## 功能

- 管理员选择一个活动 OpenAI 或 Anthropic 账号、支持的模型、思考等级和 1-20 道题目（题目、答案及整数/文本判定方式）。
- 使用标准五段 cron 配置执行时间，默认 `0 * * * *`，即每小时整点；按服务配置时区执行。
- 定时检测开关与普通用户展示开关独立。两者默认关闭；展示关闭不影响已启用的定时任务。
- 最新一轮结果保存在 Orange `orange_settings` 私有 JSON 键中；布尔开关查询只扫描白名单，不读取题目和回答文档。
- 普通用户登录后可从 Token 排行下方进入页面，查看最近检测时间、分组、题目、模型回答、标准答案和判定。服务端也检查展示开关，不返回被选中账号的标识。

## API

- `GET/PUT /api/v1/admin/orange/downgrade-test/config`
- `GET /api/v1/admin/orange/downgrade-test/accounts/:id/capabilities`
- `GET /api/v1/orange/downgrade-test/latest`（需登录且展示开关开启）

## 验证

- Go 定时表达式、配置存储、开关默认值、公开接口门控与 server 构建通过。
- 前端 TypeScript、ESLint、生产构建及 locale/IQ 回归测试通过。
- WSLC 部署脚本 40 项安全自测通过；发布前 PostgreSQL、Redis 和 `http://127.0.0.1:8080/health` 健康。
