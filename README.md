# PiLiPaLa

电蚊拍击杀蚊子数量记录与排行榜小程序原型。

## 技术方案

- 后端：Go 标准库 HTTP 服务，无外部依赖，JSON 文件持久化。
- 前端：微信小程序原生开发，便于后续接蓝牙、扫码绑定设备、云开发或正式网关。
- 数据入口：统一抽象为 `KillEvent`。当前由小程序“模拟击杀”按钮或模拟接口提交，未来硬件网关也提交同一类事件。
- 排行榜：后端聚合用户累计击杀数，按总数降序、最近上报时间升序排序。

## 硬件接入预留

真实电蚊拍建议不要直接让小程序接高压侧信号。推荐链路：

1. 电蚊拍低压控制板采集放电/电流脉冲。
2. MCU 做去抖和阈值判断，生成 `{deviceId, count, timestamp, nonce}`。
3. 通过 BLE 发给小程序，或通过 Wi-Fi/NB-IoT 上报到网关。
4. 网关调用后端 `POST /api/v1/events`。

当前模拟就是第 4 步的数据协议，方便先做产品和联调。

## 运行后端

```powershell
cd backend
go run ./cmd/server
```

默认监听 `http://127.0.0.1:8080`，数据保存到 `backend/data/store.json`。

常用接口：

```http
GET  /healthz
GET  /api/v1/users
POST /api/v1/users
GET  /api/v1/leaderboard?limit=20
POST /api/v1/events
POST /api/v1/simulate
```

创建用户：

```json
{ "nickname": "公园猎手" }
```

提交击杀事件：

```json
{
  "userId": "user_xxx",
  "deviceId": "zap_mock_001",
  "count": 3,
  "source": "mock"
}
```

## 运行小程序

1. 用微信开发者工具导入 `miniprogram/`。
2. 开启“不校验合法域名、web-view、TLS 版本以及 HTTPS 证书”。
3. 保持后端运行在 `http://127.0.0.1:8080`。
4. 在小程序首页输入昵称，点击加号模拟拍死蚊子，排行榜会自动刷新。

