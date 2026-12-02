# Data

`NewReviewServiceClient` 根据配置创建 Review 的 gRPC 客户端，`NewData` 将它交给仓储复用。配置为 `discovery:///review.service` 时，客户端通过 Consul 查找健康实例。Wire 在服务退出时关闭 gRPC 连接。

把模型放在 `model/` 并登记到 `model.Models` 后，在项目根目录运行 `make gen-db`。生成器读取 Go 模型，数据库连接由接入仓储的应用在运行时初始化。
