CREATE TABLE IF NOT EXISTS categories (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  name        TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  deleted_at  TEXT
);
CREATE TABLE IF NOT EXISTS suppliers (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  name        TEXT NOT NULL,
  contact     TEXT NOT NULL DEFAULT '',
  phone       TEXT NOT NULL DEFAULT '',
  address     TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  deleted_at  TEXT
);
CREATE TABLE IF NOT EXISTS locations (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  code        TEXT NOT NULL,
  name        TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  deleted_at  TEXT
);
CREATE TABLE IF NOT EXISTS products (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  code        TEXT NOT NULL,
  name        TEXT NOT NULL,
  category_id INTEGER NOT NULL,
  supplier_id INTEGER,
  unit        TEXT NOT NULL,
  spec        TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  deleted_at  TEXT
);
CREATE TABLE IF NOT EXISTS batches (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id     INTEGER NOT NULL,
  batch_no       TEXT NOT NULL,
  location_id    INTEGER NOT NULL,
  supplier_id    INTEGER,
  quantity       INTEGER NOT NULL DEFAULT 0,
  production_date TEXT NOT NULL,
  expiry_date     TEXT NOT NULL,
  created_at     TEXT NOT NULL,
  updated_at     TEXT NOT NULL,
  deleted_at     TEXT
);
CREATE INDEX IF NOT EXISTS idx_batches_product ON batches(product_id);
CREATE INDEX IF NOT EXISTS idx_batches_expiry ON batches(expiry_date);
CREATE TABLE IF NOT EXISTS flows (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  batch_id     INTEGER NOT NULL,
  product_id   INTEGER NOT NULL,
  flow_type    TEXT NOT NULL,
  quantity     INTEGER NOT NULL,
  balance_after INTEGER NOT NULL,
  reason       TEXT NOT NULL DEFAULT '',
  operator     TEXT NOT NULL DEFAULT '',
  ref_no       TEXT NOT NULL DEFAULT '',
  created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_flows_batch ON flows(batch_id);
CREATE INDEX IF NOT EXISTS idx_flows_product ON flows(product_id);
CREATE INDEX IF NOT EXISTS idx_flows_ref ON flows(ref_no);
CREATE TABLE IF NOT EXISTS audit_logs (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  entity_type TEXT NOT NULL,
  entity_id   INTEGER NOT NULL,
  action      TEXT NOT NULL,
  field       TEXT NOT NULL DEFAULT '',
  old_value   TEXT NOT NULL DEFAULT '',
  new_value   TEXT NOT NULL DEFAULT '',
  operator    TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS inventory_count_tasks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_no TEXT NOT NULL UNIQUE,
  location_id INTEGER NOT NULL,
  snapshot_at TEXT NOT NULL,
  operator TEXT NOT NULL,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  submitted_at TEXT,
  voided_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_count_tasks_location ON inventory_count_tasks(location_id);
CREATE INDEX IF NOT EXISTS idx_count_tasks_status ON inventory_count_tasks(status);
CREATE INDEX IF NOT EXISTS idx_count_tasks_snapshot ON inventory_count_tasks(snapshot_at);
CREATE TABLE IF NOT EXISTS inventory_count_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id INTEGER NOT NULL,
  batch_id INTEGER NOT NULL,
  product_id INTEGER NOT NULL,
  batch_no TEXT NOT NULL,
  book_quantity INTEGER NOT NULL,
  actual_quantity INTEGER,
  difference INTEGER,
  remark TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(task_id, batch_id)
);
CREATE INDEX IF NOT EXISTS idx_count_items_task ON inventory_count_items(task_id);
