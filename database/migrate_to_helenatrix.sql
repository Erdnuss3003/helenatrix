-- Einmalige Bestandsmigration von der früheren technischen Bezeichnung.
-- Vor der Ausführung muss helenatrix noch leer beziehungsweise neu sein.
CREATE DATABASE IF NOT EXISTS helenatrix
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

RENAME TABLE
  tftp_helenatrix.users TO helenatrix.users,
  tftp_helenatrix.audit_log TO helenatrix.audit_log;

DROP DATABASE tftp_helenatrix;
