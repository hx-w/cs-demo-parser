### **CS2 深度分析数据仓库技术方案**

#### **1. 核心设计理念**

本方案旨在构建一个用于 CS2 (Counter-Strike 2) Demo 文件深度分析的数据仓库。其核心设计理念如下：

1.  **事件驱动与状态快照**：系统以事件驱动的方式解析 Demo 文件，并在关键事件（如击杀、投掷物、下包）发生时，捕获相关玩家的“状态快照”。这为 AI 提供了丰富的上下文，便于进行因果分析和战术复盘。
2.  **精细化的数据建模**：对游戏内的复杂交互进行精细化建模。例如，明确区分道具的“投掷事件”和其产生的“效果事件”（如闪光弹致盲、燃烧弹造成伤害等），为战术分析提供数据基础。
3.  **数据规范性与完整性**：利用 PostgreSQL 的 `ENUM` 类型来约束关键字段的取值，确保数据的一致性。数据库表结构遵循第三范式（3NF），以减少数据冗余。
4.  **查询友好性**：在严格遵循范式设计的同时，适度地在事件表中冗余部分信息（如队伍信息），以简化查询逻辑，减少 JOIN 操作，提升 AI 分析的响应速度。

#### **2. 数据库设计 (PostgreSQL)**

**数据库类型定义 (Enums for Data Integrity)**

```sql
-- ENUM Types
CREATE TYPE cs2_team AS ENUM ('Terrorists', 'CounterTerrorists', 'Spectator', 'Unassigned');
CREATE TYPE cs2_weapon_class AS ENUM ('Pistol', 'SMG', 'Rifle', 'SniperRifle', 'Heavy', 'Grenade', 'Knife', 'C4', 'Equipment', 'Unknown');
CREATE TYPE cs2_bomb_event_type AS ENUM ('PlantBegin', 'Planted', 'DefuseStart', 'Defused', 'Exploded');
CREATE TYPE cs2_round_end_reason AS ENUM (
    'TargetBombed', 'CTsWin', 'TerroristsWin', 'TargetSaved', 'AllTerroristsEliminated', 'AllCTsEliminated', 'BombDefused', 'RoundDraw'
);
CREATE TYPE cs2_hitgroup AS ENUM ('Generic', 'Head', 'Chest', 'Stomach', 'LeftArm', 'RightArm', 'LeftLeg', 'RightLeg', 'Gear', 'Neck');
```

**数据表结构 (Schema)**

*   **静态数据表**

    *   `static_weapons`: 预填充的武器信息。
        ```sql
        CREATE TABLE IF NOT EXISTS static_weapons (
            id INTEGER PRIMARY KEY, -- demoinfocs.common.EquipmentElement 的枚举值
            name VARCHAR(255) NOT NULL UNIQUE, -- e.g., "weapon_ak47"
            class cs2_weapon_class NOT NULL -- e.g., 'Rifle'
        );
        ```

*   **核心实体表**

    *   `matches`: 存储每场比赛的元数据。
    *   `players`: 存储全局玩家信息。
    *   `match_participants`: 关联比赛和玩家。
    *   `rounds`: 存储每回合的概要信息。

*   **核心事件与状态表**

    *   `player_snapshots`: **核心表**，记录关键时刻的玩家状态。
        ```sql
        CREATE TABLE IF NOT EXISTS player_snapshots (
            id BIGSERIAL PRIMARY KEY,
            match_id BIGINT NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
            round_id BIGINT REFERENCES rounds(id) ON DELETE CASCADE,
            tick INTEGER NOT NULL,
            player_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
            team cs2_team NOT NULL,
            pos_x REAL, pos_y REAL, pos_z REAL,
            view_angle_yaw REAL,
            view_angle_pitch REAL,
            health SMALLINT,
            armor SMALLINT,
            has_helmet BOOLEAN,
            money INTEGER,
            active_weapon_id INTEGER REFERENCES static_weapons(id), -- 可为 NULL
            is_crouching BOOLEAN,
            is_walking BOOLEAN,
            trigger_event_type VARCHAR(50), -- e.g., 'KillAttacker', 'UtilityThrow'
            trigger_event_id BIGINT -- 关联到具体事件表的ID
        );
        ```
    *   `kill_events`: 记录每次击杀。
    *   `damage_events`: 记录每次伤害。
    *   `utility_events`: 记录所有道具的投掷，并**关联到投掷者的快照**。
        ```sql
        CREATE TABLE IF NOT EXISTS utility_events (
            id BIGSERIAL PRIMARY KEY,
            round_id BIGINT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
            tick INTEGER NOT NULL,
            thrower_steam_id64 BIGINT NOT NULL REFERENCES players(steam_id64),
            thrower_snapshot_id BIGINT REFERENCES player_snapshots(id) ON DELETE SET NULL, -- 关联快照
            utility_id INTEGER NOT NULL REFERENCES static_weapons(id),
            throw_pos_x REAL, throw_pos_y REAL, throw_pos_z REAL,
            land_pos_x REAL, land_pos_y REAL, land_pos_z REAL
        );
        ```
    *   `flash_effects`, `fire_effects`, `smoke_effects`: 分别记录闪光弹、燃烧弹和烟雾弹的具体效果。
    *   `bomb_events`: 记录C4的相关事件。

#### **3. 项目结构与脚本 (Go)**

```
cs2demoparser/
├── cmd/parser/main.go
├── internal/
│   ├── database/     // 数据库交互 (CRUD, transactions)
│   ├── models/       // Go structs 匹配数据库表
│   └── services/
│       └── parser/   // 核心解析逻辑
├── scripts/
│   ├── sql/
│   │   ├── init_schema.sql
│   │   └── reset_schema.sql
│   └── populator/
│       └── main.go   // 填充 static_weapons 表
├── go.mod
└── go.sum
```

**数据库脚本**

*   `scripts/sql/init_schema.sql`: 包含所有 `CREATE TYPE` 和 `CREATE TABLE` 语句，确保表定义的顺序正确，以满足外键依赖。
*   `scripts/sql/reset_schema.sql`: 提供一个干净的重置方法，用于开发和测试。

**静态数据填充 (`scripts/populator/main.go`)**

*   一个独立程序，用于连接数据库并填充 `static_weapons` 表。它遍历 `demoinfocs` 库中定义的所有武器类型，并将其分类后插入数据库。

#### **4. 解析与存储逻辑 (`internal/services/parser/`)**

**核心流程**

1.  **启动与配置**：`main.go` 作为程序入口，负责建立数据库连接，并**特别配置 `pgx` 驱动使用“简单查询协议”**，以兼容 NeonDB 的连接池。
2.  **事务处理**：对每个 Demo 文件的所有数据库操作都在一个事务中执行，确保数据的一致性。
3.  **事件处理器注册**：`Parser` 服务注册了一系列 `demoinfocs` 的事件处理器，用于捕获游戏内的各种事件。
4.  **关键事件处理逻辑**：
    *   **`MatchStart`**: 初始化比赛信息，并将所有参与者存入 `players` 和 `match_participants` 表。同时，预加载 `static_weapons` 表中的所有武器ID到内存缓存中，用于后续的快照创建。
    *   **`RoundStart` / `RoundEnd`**: 记录每回合的开始与结束，并更新比分。日志输出会清晰地展示每回合的比分变化。
    *   **`Kill`**: 创建 `kill_events` 记录，并为攻击者和受害者创建 `player_snapshots`。
    *   **`GrenadeProjectileThrow`**: 这是实现战术分析的关键。
        1.  为投掷者创建 `player_snapshots` 记录，并获取新生成的 `snapshot_id`。
        2.  创建 `utility_events` 记录，将 `snapshot_id` 存入 `thrower_snapshot_id` 字段。
        3.  更新快照记录，将其 `trigger_event_id` 指向刚刚创建的 `utility_event_id`，形成双向关联。
    *   **其他事件**: 如伤害、C4事件、道具效果事件等，都会被捕获并存入相应的数据库表中。
5.  **性能优化**：
    *   **周期性快照已禁用**：原设计中的周期性快照（每10秒一次）会产生大量数据库写入，导致性能问题，目前已被禁用。当前的快照完全由关键事件触发。
    *   **数据库连接**：通过使用简单查询协议，避免了与云数据库连接池的兼容性问题。

#### **5. 当前状态**

系统现在能够稳定、高效地解析 Demo 文件，并将结构化的数据存入 PostgreSQL 数据库。日志系统也经过优化，重点突出回合级别的变化，便于跟踪解析进度。通过将道具投掷与玩家快照关联，为深度的战术分析提供了强大的数据支持。
