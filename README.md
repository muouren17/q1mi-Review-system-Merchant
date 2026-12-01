# merchant-service 开发记录

商家通过 `POST /business/v1/review/reply` 或 gRPC 的 `Business.ReplyReview` 回复评价。`merchant-service` 将请求转发给 `review-service`，再把下游返回的 `replyID` 交给调用方。

本文以本机缓存的 Kratos v3 GORM Gen 模板 `47bfd19` 和当前源码为依据，按依赖顺序记录项目改动。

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

用 Git 子模块引入 `review-api`。以下提交对应当前项目使用的 `ReplyReview` 客户端。`go.mod` 的 `replace` 让 Go 从本地子模块目录读取共享接口。[子模块声明](.gitmodules) · [Go 模块配置](go.mod)

```bash
git submodule add https://github.com/muouren17/review-api.git third_party/review-api
git -C third_party/review-api checkout 401499deda3b4b3255b2dc6072ba41c65f855793
git add third_party/review-api
go mod edit -go=1.26.10
go mod edit -require=github.com/muouren17/review-api@v0.0.0
go mod edit -replace=github.com/muouren17/review-api=./third_party/review-api
go mod edit -require=buf.build/go/protovalidate@v1.4.1
```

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
