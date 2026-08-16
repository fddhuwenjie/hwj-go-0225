# 接口说明

服务接收和返回 JSON，未知字段、超过 1 MiB 的请求体以及尾随第二个 JSON 值都会被拒绝。时间均为 UTC RFC 3339 格式。

## 登记工程师

`POST /engineers`

```json
{"id":"eng-1","name":"李工","skills":["network"],"regions":["east"],"shift":{"start_minute":480,"end_minute":1080}}
```

班次分钟范围为 0 到 1439，起止相同表示全天，开始值大于结束值表示跨午夜。

## 创建工单

`POST /tickets`

```json
{"id":"ticket-1","title":"园区链路中断","region":"east","required_skill":"network","priority":5}
```

## 派发与处理

- `POST /dispatch` 自动选择当前可处理的最高优先级工单。
- `POST /tickets/{id}/claim` 使用 `{"engineer_id":"eng-1"}` 指定工程师领取排队工单。
- `POST /tickets/{id}/accept` 使用相同请求体接单。
- `POST /tickets/{id}/transfer` 使用 `{"from_engineer_id":"eng-1","to_engineer_id":"eng-2"}` 原子转派。
- `POST /tickets/{id}/pause`、`resume` 和 `complete` 都使用 `engineer_id`。

## 查询

- `GET /tickets/{id}` 查询单个工单。
- `GET /tickets?status=queued&limit=20&offset=0` 按全局顺序筛选和分页。
- `GET /engineers/{id}` 查询工程师及当前活动工单。

错误响应包含稳定的 `code` 和中文 `message`，非法参数返回 400，不存在返回 404，状态冲突返回 409。
