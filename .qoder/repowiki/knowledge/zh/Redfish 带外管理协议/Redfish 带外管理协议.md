---
kind: external_dependency
name: Redfish 带外管理协议
slug: redfish
category: external_dependency
category_hints:
    - sdk_real_api
    - auth_protocol
scope:
    - '**'
source_files:
    - pkg/client/redfish.go
---

### Redfish 协议集成
- 通过 HTTPS Basic Auth 认证访问 BMC 的 Redfish v1.15.1 API
- 客户端实现支持 TLS 跳过证书验证（BMC 使用自签名证书）
- 核心端点：/redfish/v1（服务根）、/Systems、/Chassis、/Managers、/Storage、/Sensors
- 超时控制：单次请求 30 秒，错误容忍机制确保单项失败不影响整体采集
- OEM 扩展字段支持（如 Pegatroncorp 特定字段）
- 集合成员发现：通过 @odata.id 获取资源 URI 列表
- 注意：不同厂商 BMC 可能使用非标准资源 ID（如 System_0 而非 1），需要路径自动发现