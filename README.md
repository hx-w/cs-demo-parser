# CS2 Demo 深度分析数据仓库

本项目是一个用于 CS2 (Counter-Strike 2) Demo 文件深度分析的数据处理与存储系统。它能够解析 `.dem` 文件，提取详细的游戏事件（如击杀、投掷物、C4 事件等），并将结构化的数据存入 PostgreSQL 数据库，为后续的战术分析、AI 训练和数据挖掘提供强大的数据支持。

## 核心特性

- **事件驱动与状态快照**: 系统以事件驱动的方式解析 Demo，并在关键事件发生时捕获玩家的“状态快照”，为 AI 提供丰富的上下文进行因果分析。
- **精细化数据建模**: 对游戏内的复杂交互进行精细化建模，例如明确区分道具的“投掷事件”和其产生的“效果事件”。
- **数据完整性**: 利用 PostgreSQL 的 `ENUM` 类型和外键约束（`ON DELETE CASCADE`）确保数据的一致性和引用完整性。
- **事务性保证**: 对每个 Demo 文件的所有数据库操作都在一个独立的事务中执行，确保数据写入的原子性。
- **灵活的配置**: 数据库连接通过环境变量进行配置，与代码解耦。

## 技术栈

- **语言**: Go
- **数据库**: PostgreSQL
- **核心依赖**:
    - `demoinfocs-golang/v4`: 用于解析 CS2 Demo 文件。
    - `pgx/v5`: 高性能的 PostgreSQL 驱动。

## 前置条件

在开始之前，请确保您的系统已安装以下软件：

- Go (版本 1.21 或更高)
- PostgreSQL 数据库服务
- Git

## 安装与设置

### 1. 克隆仓库

```bash
git clone <your-repository-url>
cd cs2demoparser
```

### 2. 数据库设置

本项目需要一个 PostgreSQL 数据库来存储解析后的数据。

**a. 创建数据库**

使用您喜欢的任意 PostgreSQL 客户端创建一个新的数据库。

**b. 设置环境变量**

程序通过 `DATABASE_URL` 环境变量来连接数据库。请根据您的数据库配置，在您的系统中设置此环境变量。

示例 (Linux/macOS):
```bash
export DATABASE_URL="postgres://user:password@host:port/dbname?sslmode=require"
```

示例 (Windows PowerShell):
```powershell
$env:DATABASE_URL="postgres://user:password@host:port/dbname?sslmode=require"
```
> **注意**: 如果您的数据库不需要 SSL，可以将 `sslmode` 设置为 `disable`。

**c. 初始化数据库 Schema**

运行以下命令，使用提供的 SQL 脚本创建所有必要的表和数据类型：

```bash
psql $DATABASE_URL -f scripts/sql/init_schema.sql
```

### 3. 填充静态数据

数据库中包含一个 `static_weapons` 表，需要预先填充游戏中的所有武器信息。我们提供了一个脚本来自动完成此操作。

运行以下命令来填充该表：
```bash
go run ./scripts/populator/main.go
```

### 4. 安装 Go 依赖

```bash
go mod tidy
```

## 使用方法

### 解析 Demo 文件

要解析一个 Demo 文件并将其数据存入数据库，请使用以下命令，将 `<path_to_demo_file>` 替换为您的 `.dem` 文件路径。

```bash
go run ./cmd/parser/main.go <path_to_demo_file>
```
例如:
```bash
go run ./cmd/parser/main.go ./static/mouz-vs-vitality-m1-dust2.dem
```

### 删除一场比赛的数据

如果您需要从数据库中删除某场比赛的所有相关记录，可以使用 `-delete` 标志。

```bash
go run ./cmd/parser/main.go -delete <path_to_demo_file>
```
例如:
```bash
go run ./cmd/parser/main.go -delete ./static/mouz-vs-vitality-m1-dust2.dem
```
> 此操作会删除与该 Demo 文件关联的 `matches` 记录，并通过级联删除（`ON DELETE CASCADE`）清理所有相关事件。此外，它还会检查并删除那些不再参与任何其他比赛的玩家记录。

## 数据库设计

本项目的数据库设计旨在为复杂的战术分析提供坚实的基础。核心理念包括：

- **实体关系**: `matches`, `players`, `rounds` 作为核心实体。
- **事件表**: `kill_events`, `damage_events`, `utility_events`, `bomb_events` 等记录了游戏中的关键动态。
- **状态快照**: `player_snapshots` 是设计的关键，它在特定事件触发时捕获玩家的完整状态，为分析提供了丰富的上下文。

更详细的数据库 Schema 定义，请参阅 `scripts/sql/init_schema.sql` 文件。

## 测试

本项目包含一套针对数据库操作的测试用例，以确保数据处理逻辑的正确性。

要运行测试，您需要一个**独立的测试数据库**。

1.  **设置测试数据库环境变量**:
    ```bash
    export DATABASE_URL="your_TEST_database_url"
    ```
2.  **运行测试**:
    ```bash
    go test ./...
    ```
> **重要**: 测试套件会在开始时自动执行 `reset_schema.sql`，这会**清空**目标数据库中的所有相关表。因此，**切勿**将 `DATABASE_URL` 指向您的生产或开发数据库来运行测试。
