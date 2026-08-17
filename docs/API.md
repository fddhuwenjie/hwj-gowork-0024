# HTTP JSON API

服务默认监听 `:8080`，所有请求和响应均使用 JSON。成功响应中的字段统一采用 snake_case；请求体无法解析或字段值不合法时返回 `400`，记录不存在时返回 `404`，业务状态冲突时返回 `409`。

## 库房与容器

`POST /warehouses` 创建库房，请求字段为 `name` 和 `total_slots`。名称不能为空，库位总数必须大于零。

`POST /containers` 创建保湿容器，请求字段为 `material`、`capacity` 和 `warehouse_id`。容器材质可选 `plastic`、`glass`、`metal`、`ceramic`，容量必须大于零，目标库房必须存在且仍有空闲库位。

`POST /containers/{container_id}/handover` 将容器交接到其他库房，请求字段为 `to_warehouse_id` 和 `operator`。操作人不能为空，源库房与目标库房不能相同，目标库房必须有空闲库位；失败时容器位置和两边库位计数均保持不变。

## 批次与器物

`POST /batches` 创建出水批次，请求字段为 RFC 3339 格式的 `dived_at`、非空 `location` 和可选 `description`。

`POST /artifacts` 将器物登记到批次，请求字段为 `name`、`material`、`batch_id` 和 `risk_level`。器物材质可选 `ceramic`、`glass`、`metal`、`organic`，风险等级可选 `low`、`medium`、`high`。

`POST /artifacts/{artifact_id}/assign-container` 为待处理器物分配容器，请求字段为 `container_id`。容器必须同时满足剩余容量和材质兼容规则，失败时器物状态和容器计数均不改变。

## 稳定化观察与待处理清单

`POST /artifacts/{artifact_id}/observations` 追加观察，请求字段为 `recorded_at`、`moisture_content`、`is_abnormal` 和可选 `note`。观察时间必须严格晚于上一条，含水率必须为非负有限数值；含水率不高于 20.0 且未标记其他异常时才算一次达标，任何不达标观察都会把连续次数归零。连续三次达标后器物转入常规保管，此后不再接受新观察。

`GET /artifacts/pending` 返回尚未进入常规保管的器物，依次按风险等级降序、出水时间升序和器物编号升序稳定排序。
