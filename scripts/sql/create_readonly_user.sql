-- =================================================================
--  脚本: 创建只读数据库用户 (PostgreSQL)
--  描述: 本脚本用于创建一个新的数据库角色，该角色仅拥有对
--        指定数据库中表的 SELECT (查询) 权限。
--
--  使用方法:
--  1. 以具有足够权限的用户 (例如 neondb_owner) 连接到数据库。
--  2. 将 '在这里设置一个安全的密码' 替换为真实、安全的密码。
--  3. 执行此脚本。
-- =================================================================

-- 步骤 1: 创建一个新的只读角色，并设置一个安全的密码。
-- 这个角色将用于所有只读访问。
-- WITH LOGIN 确保该角色具有登录权限，这是必须的。
CREATE ROLE readonly_user WITH LOGIN PASSWORD 'what_is_my_password_123456';

-- 步骤 2: 授予新角色连接到目标数据库的权限。
-- 如果没有此权限，用户将无法建立连接。
-- 请确保 'neondb' 是您的数据库名称。
GRANT CONNECT ON DATABASE neondb TO readonly_user;

-- 步骤 3: 授予新角色访问 'public' schema 的权限。
-- 'USAGE' 权限允许角色查看 schema 中的对象（如表、视图），这是执行查询的前提。
GRANT USAGE ON SCHEMA public TO readonly_user;

-- 步骤 4: 授予新角色对 'public' schema 中所有【现有】表的 SELECT 权限。
-- 这将覆盖所有当前存在的表。
GRANT SELECT ON ALL TABLES IN SCHEMA public TO readonly_user;

-- 步骤 5: 为主账户 (neondb_owner) 设置默认权限，以确保其未来创建的【新】表也能被只读用户查询。
-- 这是确保方案长期有效且免维护的关键步骤。
-- 当 neondb_owner 创建新表时，readonly_user 将自动获得对该表的 SELECT 权限。
-- 注意: 此命令应由 neondb_owner 执行。
ALTER DEFAULT PRIVILEGES FOR ROLE neondb_owner IN SCHEMA public GRANT SELECT ON TABLES TO readonly_user;

-- =================================================================
--  执行完毕
-- =================================================================
--  现在，您可以使用以下格式的连接字符串进行只读访问:
--  postgres://readonly_user:what_is_my_password_123456@ep-dawn-butterfly-a14ug3sk-pooler.ap-southeast-1.aws.neon.tech/neondb?sslmode=require
