CREATE TABLE IF NOT EXISTS categories (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  name        VARCHAR(100)  NOT NULL,
  description VARCHAR(500) NOT NULL DEFAULT '',
  created_at  DATETIME     NOT NULL,
  updated_at  DATETIME     NOT NULL,
  deleted_at  DATETIME     NULL
);
CREATE TABLE IF NOT EXISTS suppliers (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  name        VARCHAR(100) NOT NULL,
  contact     VARCHAR(100) NOT NULL DEFAULT '',
  phone       VARCHAR(50)  NOT NULL DEFAULT '',
  address     VARCHAR(300) NOT NULL DEFAULT '',
  created_at  DATETIME     NOT NULL,
  updated_at  DATETIME     NOT NULL,
  deleted_at  DATETIME     NULL
);
CREATE TABLE IF NOT EXISTS locations (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  code        VARCHAR(50)  NOT NULL,
  name        VARCHAR(100) NOT NULL,
  description VARCHAR(500) NOT NULL DEFAULT '',
  created_at  DATETIME     NOT NULL,
  updated_at  DATETIME     NOT NULL,
  deleted_at  DATETIME     NULL,
  INDEX idx_locations_code (code)
);
CREATE TABLE IF NOT EXISTS products (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  code        VARCHAR(50)  NOT NULL,
  name        VARCHAR(200) NOT NULL,
  category_id BIGINT       NOT NULL,
  supplier_id BIGINT       NULL,
  unit        VARCHAR(20)  NOT NULL,
  spec        VARCHAR(200) NOT NULL DEFAULT '',
  created_at  DATETIME     NOT NULL,
  updated_at  DATETIME     NOT NULL,
  deleted_at  DATETIME     NULL,
  INDEX idx_products_code (code)
);
CREATE TABLE IF NOT EXISTS batches (
  id             BIGINT AUTO_INCREMENT PRIMARY KEY,
  product_id     BIGINT      NOT NULL,
  batch_no       VARCHAR(50) NOT NULL,
  location_id    BIGINT      NOT NULL,
  supplier_id    BIGINT      NULL,
  quantity       INT         NOT NULL DEFAULT 0,
  production_date DATE       NOT NULL,
  expiry_date    DATE        NOT NULL,
  created_at     DATETIME    NOT NULL,
  updated_at     DATETIME    NOT NULL,
  deleted_at     DATETIME    NULL,
  INDEX idx_batches_product (product_id),
  INDEX idx_batches_expiry (expiry_date),
  INDEX idx_batches_quantity (quantity)
);
CREATE TABLE IF NOT EXISTS flows (
  id            BIGINT AUTO_INCREMENT PRIMARY KEY,
  batch_id     BIGINT      NOT NULL,
  product_id   BIGINT      NOT NULL,
  flow_type    VARCHAR(20) NOT NULL,
  quantity     INT         NOT NULL,
  balance_after INT        NOT NULL,
  reason       VARCHAR(500) NOT NULL DEFAULT '',
  operator     VARCHAR(100) NOT NULL DEFAULT '',
  ref_no       VARCHAR(50)  NOT NULL DEFAULT '',
  created_at   DATETIME     NOT NULL,
  INDEX idx_flows_batch (batch_id),
  INDEX idx_flows_product (product_id),
  INDEX idx_flows_type (flow_type),
  INDEX idx_flows_ref (ref_no)
);
CREATE TABLE IF NOT EXISTS audit_logs (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  entity_type VARCHAR(50)  NOT NULL,
  entity_id   BIGINT       NOT NULL,
  action      VARCHAR(20)  NOT NULL,
  field       VARCHAR(50)  NOT NULL DEFAULT '',
  old_value   VARCHAR(500) NOT NULL DEFAULT '',
  new_value   VARCHAR(500) NOT NULL DEFAULT '',
  operator    VARCHAR(100) NOT NULL DEFAULT '',
  created_at  DATETIME     NOT NULL,
  INDEX idx_audit_entity (entity_type, entity_id)
);
CREATE TABLE IF NOT EXISTS inventory_count_tasks (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  task_no VARCHAR(50) NOT NULL UNIQUE,
  location_id BIGINT NOT NULL,
  snapshot_at DATETIME NOT NULL,
  operator VARCHAR(100) NOT NULL,
  status VARCHAR(20) NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  submitted_at DATETIME NULL,
  voided_at DATETIME NULL,
  INDEX idx_count_tasks_location (location_id),
  INDEX idx_count_tasks_status (status),
  INDEX idx_count_tasks_snapshot (snapshot_at)
);
CREATE TABLE IF NOT EXISTS inventory_count_items (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  task_id BIGINT NOT NULL,
  batch_id BIGINT NOT NULL,
  product_id BIGINT NOT NULL,
  batch_no VARCHAR(100) NOT NULL,
  book_quantity INT NOT NULL,
  actual_quantity INT NULL,
  difference INT NULL,
  remark VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  UNIQUE KEY uk_count_item_task_batch (task_id, batch_id),
  INDEX idx_count_items_task (task_id)
);
