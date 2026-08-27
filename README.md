# 铁路运行图冲突检测服务

对应附件提示词第6项。服务提供线路、站点、区段、运行图版本、车次计划、时刻片段、资源窗口和冲突规则管理，并由异步worker完成全量或指定资源局部仿真。内置引擎检测同轨区段占用、追踪间隔、站台容量、相向行车和封锁窗口冲突，保存按严重级别排序的冲突与可复现结果摘要。

## 架构

项目按`domain/application/adapter/infrastructure`分层。领域层定义不变量和仓储接口；应用层编排版本冻结、计划录入和仿真状态机；HTTP适配器提供REST接口；内存仓储、冲突引擎和有界队列位于基础设施层。所有调用传递`context.Context`，错误使用`%w`保留根因，依赖经构造函数注入。默认无需外部服务即可启动，`migrations/`提供PostgreSQL生产迁移。

## 启动与停止

要求Go 1.22或更高版本：

```sh
chmod +x scripts/run.sh
./scripts/run.sh
# 或 RAIL_SCHEDULE_SERVER_ADDRESS=:8216 go run ./cmd/server
```

默认地址为`http://localhost:8216`。YAML配置在`configs/config.yaml`，环境变量使用`RAIL_SCHEDULE_`前缀覆盖，例如`RAIL_SCHEDULE_WORKER_COUNT=4`。使用`Ctrl-C`或向已记录PID发送`SIGTERM`可优雅停止HTTP服务和worker。Docker场景使用`docker compose -f deploy/docker-compose.yml up --build`，验证后运行`docker compose -f deploy/docker-compose.yml down`。

## 主要工作流

1. 创建线路、两个站点和连接区段。
2. 创建草稿运行图版本，在版本下创建至少两个车次计划。
3. 为计划添加区段/车站时刻片段；同一计划的片段不能自重叠。
4. 创建区段占用、追踪间隔、站台容量、方向或资源窗口规则。
5. 发布版本；发布后版本冻结，不能继续添加计划、片段、窗口或规则。
6. 提交全量或局部仿真。worker异步运行，轮询任务直至`completed`。
7. 分页查询冲突并按`severity`、`type`或`resource_id`过滤，读取结果快照和SHA-256摘要。

提交仿真可使用`Idempotency-Key`请求头。相同键再次提交返回原任务且`duplicate=true`。排队或运行中的任务可取消；失败/取消且未超过`max_attempts`的任务可重试。

## API和运维

完整契约见`api/openapi.yaml`。主要资源前缀为`/api/v1`。`/healthz`检查进程存活，`/readyz`报告仓储和worker就绪，`/metrics`返回Prometheus文本指标。中间件包括请求ID、结构化访问日志、panic恢复、请求超时、请求体上限和按客户端的基础限流。

检查命令：

```sh
gofmt -w $(find . -name '*.go')
go test ./...
go vet ./...
find . -name '*.go' ! -name '*_test.go' -print0 | xargs -0 wc -l
```

非测试Go源码不少于2000行；统计排除测试、生成代码、依赖、锁文件和构建产物。实现按职责拆分，不使用空函数或重复代码填充行数。
