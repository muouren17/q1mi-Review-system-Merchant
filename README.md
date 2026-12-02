# merchant-service 开发记录

商家通过 `POST /business/v1/review/reply` 或 gRPC 的 `Business.ReplyReview` 回复评价。`merchant-service` 将请求转发给 `review-service`，再把下游返回的 `replyID` 交给调用方。

本文以本机缓存的 Kratos v3 GORM Gen 模板 `47bfd19` 和当前源码为依据，按依赖顺序记录项目改动。

## 当前接口与构建

本服务从 [`api/business/v1`](api/business/v1) 导入自己的商家接口。`make api` 读取本地 Proto，生成 Go 绑定和 `openapi.yaml`。`make config` 生成内部配置绑定。

调用 Review 时，从 [evaluation-apis](https://github.com/muouren17/evaluation-apis) 子模块导入 `api/review/v1`。克隆后，用有读取权限的 GitHub 凭据初始化子模块。

```bash
git submodule update --init --recursive
go test ./...
```

对外发布接口变更时，把本地 Proto 的改动同步到共享仓库对应目录，保留共享仓库的 `go_package`。在共享仓库运行 `buf generate` 并推送，再由调用方更新子模块提交。

## 1. 创建项目和接口骨架

准备 Kratos CLI、`make` 和 Go 1.26.10 或更高版本。Go 版本以项目的 `go.mod` 为准。在新项目的父目录运行以下命令。

```bash
kratos new --repo https://github.com/muouren17/Kratos-Gen-Layout.git --branch main merchant-service
cd merchant-service
git init
kratos proto add api/business/v1/business.proto
```

`kratos new` 创建项目骨架。`kratos proto add` 创建 `Business` 服务和默认的 CRUD 声明，下一步将它们替换为回复评价接口。已有项目从 Git 检出后，先运行 `git submodule update --init --recursive` 拉取共享接口，再从第 8 节开始验证。[Go 模块配置](go.mod)

## 2. 手写商家回复接口

在 `api/business/v1/business.proto` 中保留骨架生成的 `package` 和 `option` 声明。在 `package` 之后添加两个 `import`，再将默认的 RPC 和空消息替换为以下定义。`body: "*"` 将整个 HTTP 请求体绑定到 `ReplyReviewRequest`。

```proto
import "google/api/annotations.proto";
import "buf/validate/validate.proto";

// 保留骨架生成的 option 声明。

service Business {
  rpc ReplyReview(ReplyReviewRequest) returns (ReplyReviewReply) {
    option (google.api.http) = {
      post: "/business/v1/review/reply"
      body: "*"
    };
  }
}

message ReplyReviewRequest {
  int64 reviewID = 1 [(buf.validate.field).int64 = {gt: 0}];
  int64 storeID = 2 [(buf.validate.field).int64 = {gt: 0}];
  string content = 3 [(buf.validate.field).string = {min_len: 2, max_len: 200}];
  string picInfo = 4;
  string videoInfo = 5;
}

message ReplyReviewReply {
  int64 replyID = 1;
}
```

在 `buf.yaml` 的 `deps` 中添加 `buf.build/bufbuild/protovalidate`。模板已声明 `googleapis`。执行以下命令更新依赖锁和接口绑定，已安装 Buf 时可跳过 `make init`。[商家接口定义](api/business/v1/business.proto) · [Buf 依赖](buf.yaml)

```bash
make init
buf dep update
make api
```

| 自动生成的文件 | 生成器与用途 |
| --- | --- |
| `buf.lock` | Buf 锁定 Proto 依赖。 |
| `api/business/v1/business.pb.go` | `protoc-gen-go` 生成 Go 消息类型。 |
| `api/business/v1/business_grpc.pb.go` | `protoc-gen-go-grpc` 生成 gRPC 客户端和服务端绑定。 |
| `api/business/v1/business_http.pb.go` | Kratos 的 `protoc-gen-go-http` 生成 HTTP 路由注册和客户端绑定。 |
| `openapi.yaml` | `protoc-gen-openapi` 生成 HTTP 接口描述。 |

## 3. 接入共享评价接口及下游配置

服务通过 `evaluation-apis` 子模块导入下游评价客户端，商家接口使用本地 `api/business/v1`。`go.mod` 的 `replace` 指向本地子模块。[子模块声明](.gitmodules) · [Go 模块配置](go.mod)

在 `internal/conf/conf.proto` 的 `message Data` 内添加以下配置定义。`review` 使用字段编号 `3`，`target` 指向下游 gRPC 地址，`plaintext` 控制客户端是否使用明文连接。[配置定义](internal/conf/conf.proto)

```proto
message Review {
  string target = 1;
  bool plaintext = 2;
}

Review review = 3;
```

在 `configs/config.yaml` 中修改商家服务的两个监听地址，并在 `data` 下添加 `review`。本地示例中，下游评价服务监听 `9000`，商家服务使用 `8001` 和 `9001`。[运行配置](configs/config.yaml)

```yaml
server:
  http:
    addr: 0.0.0.0:8001
  grpc:
    addr: 0.0.0.0:9001
data:
  review:
    target: 127.0.0.1:9000
    plaintext: true
```

执行 `make config`，由 Buf 调用 `protoc-gen-go` 更新 `internal/conf/conf.pb.go`，生成 `conf.Data_Review` 和 `GetReview()` 等配置类型及访问方法。

## 4. 手写业务参数、仓储接口和用例

在 `internal/biz/param.go` 定义纯 Go 的 `ReplyParam`。在 `internal/biz/business.go` 定义 `BusinessRepo`，让用例通过接口提交回复并取得 ID。[业务参数](internal/biz/param.go) · [仓储接口和用例](internal/biz/business.go)

```go
type ReplyParam struct {
    ReviewID  int64
    StoreID   int64
    Content   string
    PicInfo   string
    VideoInfo string
}

type BusinessRepo interface {
    Reply(context.Context, *ReplyParam) (int64, error)
}
```

`NewBusinessUsecase` 接收 `BusinessRepo` 和 `*slog.Logger`。`CreateReply` 记录调用日志，再直接返回 `uc.repo.Reply(ctx, param)` 的结果。将构造函数登记到 `biz.ProviderSet`。[用例实现](internal/biz/business.go) · [Biz ProviderSet](internal/biz/biz.go)

## 5. 手写 gRPC 客户端和仓储转发

修改模板的 `internal/data/data.go`，让 `Data` 持有从共享模块导入的 `reviewv1.ReviewClient`。在 `NewReviewServiceClient` 中读取 `c.GetReview()`，去掉 `target` 两端的空白并检查空值。默认用 `credentials.NewTLS(&tls.Config{})`，`plaintext` 为 `true` 时用 `insecure.NewCredentials()`。通过 `grpc.NewClient` 建立客户端连接对象，再用 `reviewv1.NewReviewClient(conn)` 创建客户端，返回关闭该连接的清理函数。`NewData` 接收并保存这个共享客户端。[客户端和 Data](internal/data/data.go)

在 `internal/data/business.go` 中实现 `NewBusinessRepo(data *Data) biz.BusinessRepo`。仓储将业务参数转换成下游的 Proto 请求，并透传调用错误。回复 ID 由 `review-service` 返回。[仓储实现](internal/data/business.go)

```go
func (r *BusinessRepo) Reply(ctx context.Context, param *biz.ReplyParam) (int64, error) {
    reply, err := r.data.reviewClient.ReplyReview(ctx, &reviewv1.ReplyReviewRequest{
        ReviewID:  param.ReviewID,
        StoreID:   param.StoreID,
        Content:   param.Content,
        PicInfo:   param.PicInfo,
        VideoInfo: param.VideoInfo,
    })
    if err != nil {
        return 0, err
    }
    return reply.GetReplyID(), nil
}
```

将 `NewReviewServiceClient`、`NewData`、`NewBusinessRepo` 登记到 `data.ProviderSet`。回复链路由下游完成保存，商家服务直接复用该 gRPC 客户端。[Data ProviderSet](internal/data/data.go)

## 6. 实现服务方法并注册 HTTP 和 gRPC

可以先用 Kratos CLI 生成 `internal/service/business.go` 的 handler 骨架，再改写其中的实现。保留嵌入的 `pb.UnimplementedBusinessServer`，让 `NewBusinessService` 接收并保存 `*biz.BusinessUsecase`，将构造函数登记到 `service.ProviderSet`。[服务方法](internal/service/business.go) · [Service ProviderSet](internal/service/service.go)

```bash
kratos proto server api/business/v1/business.proto --target-dir=internal/service
```

手写 `ReplyReview`，把商家接口的请求转换成 `biz.ReplyParam`。用例返回成功后，组装 Proto 响应。

```go
func (s *BusinessService) ReplyReview(ctx context.Context, req *pb.ReplyReviewRequest) (*pb.ReplyReviewReply, error) {
    param := &biz.ReplyParam{
        ReviewID:  req.ReviewID,
        StoreID:   req.StoreID,
        Content:   req.Content,
        PicInfo:   req.PicInfo,
        VideoInfo: req.VideoInfo,
    }
    replyID, err := s.uc.CreateReply(ctx, param)
    if err != nil {
        return nil, err
    }
    return &pb.ReplyReviewReply{ReplyID: replyID}, nil
}
```

- 修改 `NewHTTPServer`，增加 `*service.BusinessService` 参数，创建服务器后调用 `v1.RegisterBusinessHTTPServer(srv, business)`。[HTTP 注册](internal/server/http.go)
- 修改 `NewGRPCServer`，同样接收 `*service.BusinessService`，创建服务器后调用 `businessv1.RegisterBusinessServer(srv, business)`。完整方法名为 `/api.business.v1.Business/ReplyReview`。[gRPC 注册](internal/server/grpc.go)
- 手写 `internal/server/validate.go` 中的 `requestValidator()`，对 `proto.Message` 调用 `protovalidate.Validate`。当前两个构造函数只挂载了 `recovery.Recovery()`，所以商家入口目前不会执行 Proto 注解中的字段校验。[校验中间件](internal/server/validate.go)

## 7. 修改入口并生成 Wire 注入代码

修改 `cmd/merchant-service/wire.go` 的 `wireApp`，传入 `*conf.Server`、`*conf.Data` 和日志对象，在 `wire.Build` 中加入 `data.ProviderSet`、`biz.ProviderSet`、`service.ProviderSet`，保留 `server.ProviderSet` 和 `newApp`。[Wire 输入文件](cmd/merchant-service/wire.go)

修改模板入口 `cmd/merchant-service/main.go` 中调用 `wireApp` 的部分，让程序在初始化失败时退出，并在退出时释放下游连接。[启动入口](cmd/merchant-service/main.go)

```go
app, cleanup, err := wireApp(bc.GetServer(), bc.GetData(), logger)
if err != nil {
    panic(err)
}
defer cleanup()
```

执行 `make generate`。Wire 自动写入 `cmd/merchant-service/wire_gen.go`，依次装配下游客户端、`Data`、仓储、用例、服务和两个监听器。该命令还会运行 `go mod tidy`，整理 Go 模块的依赖和校验和。

## 8. 验证回复链路

`internal/data/business_test.go` 手写了 `TestBusinessRepoReplyForwardsToReview`。它在随机本地端口启动一个测试 gRPC 服务，核对转发的五个请求字段，再确认仓储返回下游给出的 `56`。运行全量测试即可覆盖这条链路，无需启动真实评价服务或 MySQL。[仓储转发测试](internal/data/business_test.go)

```bash
go test ./...
```

联调时，先启动配置中指定的 `review-service`，再从项目根目录启动商家服务。

```bash
go run ./cmd/merchant-service -conf ./configs
```

在另一个终端发送请求。将示例中的 `reviewID` 和 `storeID` 换成下游中属于该店铺且尚未回复的评价及其店铺 ID。示例使用 Kratos 生成的 HTTP 客户端采用的 `application/protojson`，请求中的两个 ID 和响应中的 `replyID` 都用字符串表示。

```bash
curl -X POST http://127.0.0.1:8001/business/v1/review/reply \
  -H 'Content-Type: application/protojson' \
  -H 'Accept: application/protojson' \
  -d '{"reviewID":"12","storeID":"34","content":"感谢您的评价","picInfo":"","videoInfo":""}'
```

## 9. 接入 Consul 服务发现

第 8 节验证了按固定 gRPC 地址转发的版本。本节把默认目标改为 `discovery:///review.service`，让商家服务通过 Consul 获取评价服务实例。填写 `host:port` 时仍可直连。

### 9.1 添加 Consul 依赖

引入 Kratos 的 Consul 适配器和 HashiCorp 的 Consul API 客户端。[依赖版本](go.mod)

```bash
go get github.com/go-kratos/kratos/contrib/registry/consul/v3@v3.0.0-20261123032133-56cfd65deee9 \
  github.com/hashicorp/consul/api@v1.34.2
```

### 9.2 添加注册中心配置

在 `internal/conf/conf.proto` 的 `Bootstrap` 内手写 `Registry registry = 3;`，并在文件末尾新增以下消息。[配置定义](internal/conf/conf.proto)

```proto
message Registry {
  message Consul {
    string address = 1;
    string scheme = 2;
  }
  Consul consul = 1;
}
```

在 `configs/config.yaml` 中修改 `data.review.target`，并新增与 `data` 同级的 `registry`。`scheme` 用于访问 Consul API，`plaintext` 控制与评价服务的 gRPC 连接。[运行配置](configs/config.yaml)

```yaml
data:
  review:
    target: discovery:///review.service
    plaintext: true
registry:
  consul:
    address: 127.0.0.1:8500
    scheme: http
```

运行 `make config`。Buf 调用 `protoc-gen-go` 更新 `internal/conf/conf.pb.go`，生成 `conf.Registry`、`conf.Registry_Consul` 和 `Bootstrap.GetRegistry()`。[生成的配置绑定](internal/conf/conf.pb.go)

### 9.3 让 gRPC 客户端按目标选择连接方式

在 `internal/data/data.go` 中将 `NewReviewServiceClient` 的参数改为 `c *conf.Data, registry *conf.Registry`，改用 Kratos 的 `transport/grpc` 创建连接。读取 `target` 并去掉两端的空白，空目标直接返回错误。通过 `WithEndpoint(target)` 设置目标，添加 `WithHealthCheck(false)`，并在 `plaintext` 为 `false` 时用 `WithTLSConfig(&tls.Config{})` 启用 TLS。[客户端实现](internal/data/data.go)

如果目标以 `discovery:` 开头，检查格式并把 Consul 适配器交给 Kratos。Consul 查询返回健康实例，供 gRPC 客户端选择。`host:port` 直连分支通过 `WithTimeout(0)` 让调用方的 `context` 控制超时。

```go
if strings.HasPrefix(target, "discovery:") {
    name, ok := strings.CutPrefix(target, "discovery:///")
    if !ok || strings.TrimSpace(name) == "" {
        return nil, nil, errors.New("review discovery target must be discovery:///service-name")
    }

    consulConfig := registry.GetConsul()
    cfg := consulapi.DefaultConfig()
    if address := strings.TrimSpace(consulConfig.GetAddress()); address != "" {
        cfg.Address = address
    }
    if scheme := strings.TrimSpace(consulConfig.GetScheme()); scheme != "" {
        cfg.Scheme = scheme
    }

    client, err := consulapi.NewClient(cfg)
    if err != nil {
        return nil, nil, fmt.Errorf("create Consul client: %w", err)
    }
    opts = append(opts, kratosgrpc.WithDiscovery(consul.New(client)))
} else {
    opts = append(opts, kratosgrpc.WithTimeout(0))
}
```

用 `kratosgrpc.NewClient(context.Background(), opts...)` 创建连接，再用 `reviewv1.NewReviewClient(conn)` 创建共享客户端，并返回调用 `conn.Close()` 的清理函数。[连接创建与释放](internal/data/data.go)

### 9.4 将注册中心配置传给 Wire

在手写的 `cmd/merchant-service/wire.go` 中，给 `wireApp` 增加 `*conf.Registry` 参数，放在 `*conf.Server` 与 `*conf.Data` 之间。修改 `cmd/merchant-service/main.go` 中调用 `wireApp` 的一行。[Wire 声明](cmd/merchant-service/wire.go) · [启动入口](cmd/merchant-service/main.go)

```go
app, cleanup, err := wireApp(bc.GetServer(), bc.GetRegistry(), bc.GetData(), logger)
```

整理依赖后重新生成注入代码。Wire 自动更新 `cmd/merchant-service/wire_gen.go`，生成的 `wireApp` 会调用 `data.NewReviewServiceClient(confData, registry)`。[生成的注入代码](cmd/merchant-service/wire_gen.go)

```bash
go mod tidy
make generate
```

### 9.5 验证直连和服务发现

在 `internal/data/business_test.go` 中把 `TestBusinessRepoReplyForwardsToReview` 扩展为 `direct` 和 `consul` 两个子测试。直连用例使用临时 gRPC 服务的地址。发现用例用 `httptest` 模拟 Consul，在 `/v1/health/service/review.service` 的响应中通过 `Service.TaggedAddresses.grpc.Address` 返回 `grpc://` 地址。两个用例都核对转发字段和回复 ID。[仓储转发测试](internal/data/business_test.go)

```bash
go test -v ./internal/data -run '^TestBusinessRepoReplyForwardsToReview$'
```

使用默认配置联调时，先启动 Consul 和 `review-service`，确认 `review.service` 的健康实例带有可访问的 gRPC 地址，再按第 8 节启动商家服务并发送回复请求。[运行配置](configs/config.yaml)

```bash
curl -fsS 'http://127.0.0.1:8500/v1/health/service/review.service?passing=true'
```

## 10. 切换到 evaluation-apis 共享接口

### 10.1 更换 Git 子模块和 Go 依赖

从已有 `third_party/review-api` 的版本继续，在仓库根目录执行以下命令。新子模块锁定到 `1e1cea0`，其中提供了下游 `Review` 的 Go 绑定。添加子模块时需要有权读取共享仓库。[子模块声明](.gitmodules) · [共享 Review 定义](third_party/evaluation-apis/api/review/v1/review.proto)

```bash
git rm third_party/review-api
git submodule add https://github.com/muouren17/evaluation-apis.git third_party/evaluation-apis
git -C third_party/evaluation-apis checkout --detach 1e1cea01f34df61d2bdf285bdecdeb26d2847afd
git add third_party/evaluation-apis

go mod edit -droprequire=github.com/muouren17/review-api \
  -dropreplace=github.com/muouren17/review-api \
  -require=github.com/muouren17/evaluation-apis@v0.0.0 \
  -replace=github.com/muouren17/evaluation-apis=./third_party/evaluation-apis
```

### 10.2 更新下游客户端的导入

将 `internal/data/data.go`、`internal/data/business.go` 和 `internal/data/business_test.go` 中的 `reviewv1` 导入换成共享模块路径。共享模块的生成文件随子模块提交获取。商家服务自己的 Proto 仍在本地 `api/business/v1`，由 `make api` 生成本服务的绑定。[客户端](internal/data/data.go) · [仓储](internal/data/business.go) · [测试](internal/data/business_test.go) · [本地商家 Proto](api/business/v1/business.proto)

```go
import reviewv1 "github.com/muouren17/evaluation-apis/api/review/v1"
```

```bash
go mod tidy
go test ./...
```

## 11. 新增评价申诉并调整回复路由

### 11.1 修改 Proto 并重新生成绑定

在本地 `api/business/v1/business.proto` 中，将 `ReplyReview` 的 HTTP 注解改为 `POST /b/v1/review/reply`。第 8 节记录的是旧地址，使用当前版本联调回复时，把示例地址换成 `/b/v1/review/reply`。回复的 gRPC 方法名仍为 `/api.business.v1.Business/ReplyReview`。[商家接口定义](api/business/v1/business.proto)

在 `service Business` 中加入以下 RPC，将整个 HTTP 请求体绑定到 `AppealReviewRequest`。在服务定义外新增请求和响应消息。[申诉接口定义](api/business/v1/business.proto)

```proto
// 放在 service Business 内。
rpc AppealReview(AppealReviewRequest) returns (AppealReviewReply) {
  option (google.api.http) = {
    post: "/b/v1/review/appeal"
    body: "*"
  };
}
```

```proto
message AppealReviewRequest {
  int64 reviewID = 1 [(buf.validate.field).int64 = {gt: 0}];
  int64 storeID = 2 [(buf.validate.field).int64 = {gt: 0}];
  string reason = 3 [(buf.validate.field).string = {min_len: 2, max_len: 200}];
  string content = 4 [(buf.validate.field).string = {min_len: 2, max_len: 200}];
  string picInfo = 5;
  string videoInfo = 6;
}

message AppealReviewReply {
  int64 appealID = 1;
}
```

运行 `make api`。Buf 调用生成器，更新 `business.pb.go`、`business_grpc.pb.go`、`business_http.pb.go` 和 `openapi.yaml`。申诉的 gRPC 方法名为 `/api.business.v1.Business/AppealReview`，现有的 `Business` 服务注册会加载新方法和新的 HTTP 路由。[Go 消息](api/business/v1/business.pb.go) · [gRPC 绑定](api/business/v1/business_grpc.pb.go) · [Kratos HTTP 绑定](api/business/v1/business_http.pb.go) · [OpenAPI](openapi.yaml)

### 11.2 增加申诉参数和用例

在 `internal/biz/param.go` 手写 `AppealParam`。在 `internal/biz/business.go` 的 `BusinessRepo` 中增加 `AppealReview(context.Context, *AppealParam) (int64, error)`，再让 `BusinessUsecase.AppealReview` 记录调试日志并调用该方法。[业务参数](internal/biz/param.go) · [用例与仓储接口](internal/biz/business.go)

```go
type AppealParam struct {
    ReviewID  int64
    StoreID   int64
    Reason    string
    Content   string
    PicInfo   string
    VideoInfo string
}

func (uc *BusinessUsecase) AppealReview(ctx context.Context, param *AppealParam) (int64, error) {
    uc.logger.DebugContext(ctx, "[biz] AppealReview")
    return uc.repo.AppealReview(ctx, param)
}
```

### 11.3 转发申诉并返回下游 ID

在 `internal/data/business.go` 实现 `BusinessRepo.AppealReview`，将六个字段映射到共享接口的 `reviewv1.AppealReviewRequest`。调用已有 `ReviewClient` 的 `AppealReview`，成功时读取 `GetAppealID()`，失败时透传错误。申诉记录由下游评价服务处理。[仓储实现](internal/data/business.go)

```go
func (r *BusinessRepo) AppealReview(ctx context.Context, param *biz.AppealParam) (int64, error) {
    reply, err := r.data.reviewClient.AppealReview(ctx, &reviewv1.AppealReviewRequest{
        ReviewID:  param.ReviewID,
        StoreID:   param.StoreID,
        Reason:    param.Reason,
        Content:   param.Content,
        PicInfo:   param.PicInfo,
        VideoInfo: param.VideoInfo,
    })
    if err != nil {
        return 0, err
    }
    return reply.GetAppealID(), nil
}
```

在 `internal/service/business.go` 实现 `BusinessService.AppealReview`，将本地 Proto 请求的六个字段转换成 `biz.AppealParam`，调用 `s.uc.AppealReview(ctx, param)`，最后把返回的 ID 写入 `pb.AppealReviewReply.AppealID`。[申诉 handler](internal/service/business.go)

### 11.4 联调申诉入口

运行 `go test ./...` 检查构建和已有测试。再按第 9 节启动可处理 `Review.AppealReview` 的下游服务和商家服务，用下列请求验证申诉。将示例中的评价 ID 和店铺 ID 换成本地测试数据。成功时，响应包含下游返回的 `appealID`，以 ProtoJSON 字符串表示。

```bash
curl -fsS -X POST http://127.0.0.1:8001/b/v1/review/appeal \
  -H 'Content-Type: application/protojson' \
  -H 'Accept: application/protojson' \
  -d '{"reviewID":"12","storeID":"34","reason":"评价有误","content":"请核实订单记录","picInfo":"photo","videoInfo":"video"}'
```
