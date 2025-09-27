# LBC - Load Balancing Controller
TCP负载均衡器 - 支持健康检查和Web监控界面

## 功能特性

- 🔄 **多协议支持** - 支持TCP、HTTP、HTTPS协议负载均衡
- 💓 **健康检查** - HTTP健康检查，自动剔除不健康节点
- 📊 **Web监控界面** - 实时查看服务状态和统计信息
- 🚀 **高性能** - Go协程处理并发连接
- 📈 **流量统计** - 连接数、流量统计

## 项目结构

```
LBC/
├── cmd/lbc/            # 应用入口（可选）
├── internal/
│   ├── balancer/       # 负载均衡核心逻辑
│   ├── config/         # 配置管理
│   └── web/            # Web监控界面
├── main.go             # 主程序入口
├── config.json         # 配置文件
└── Makefile           # 构建脚本
```

## 快速开始

### 编译

```bash
# 直接编译
go build -o lbc main.go

# 或使用Makefile
make build
```

### 运行

```bash
# 使用默认配置文件 config.json
./lbc

# 指定配置文件
./lbc -config custom-config.json
```

### Web监控

访问 `http://localhost:8080` 查看实时监控界面

## 配置文件

```json
{
    "web": {
        "enable": true,
        "address": ":8080"
    },
    "server": [
        {
            "entrance": "0.0.0.0:8981",
            "export": [
                {
                    "name": "tcp-backend",
                    "endpoint": "tcp://127.0.0.1:8989",
                    "health": "http://127.0.0.1:8989/health"
                },
                {
                    "name": "http-backend",
                    "endpoint": "http://example.com",
                    "health": "http://example.com/health"
                },
                {
                    "name": "https-backend",
                    "endpoint": "https://secure.example.com",
                    "health": "https://secure.example.com/health"
                }
            ]
        }
    ]
}
```

### 配置说明

- **web**: Web监控配置
  - `enable`: 是否启用Web界面
  - `address`: Web服务监听地址

- **server**: 负载均衡服务配置数组
  - `entrance`: 负载均衡入口地址
  - `export`: 后端服务器配置
    - `name`: 后端名称
    - `endpoint`: 后端地址，支持以下格式：
      - `tcp://host:port` - TCP协议（可省略tcp://）
      - `http://host[:port]` - HTTP协议
      - `https://host[:port]` - HTTPS协议
      - `host:port` - 默认使用TCP协议
    - `health`: HTTP健康检查URL（可选）

## API接口

- `GET /` - Web监控界面
- `GET /api/status` - JSON格式状态信息
- `GET /health` - 健康检查端点

## Makefile命令

```bash
make build      # 构建二进制文件
make run        # 构建并运行
make clean      # 清理构建文件
make test       # 运行测试
make fmt        # 格式化代码
make deps       # 整理依赖
make help       # 显示帮助信息
```