-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu

\getenv runtime_password POSTGRES_RUNTIME_PASSWORD
SET log_statement = 'none';
SET log_min_error_statement = 'panic';CREATE ROLE veriflow_app NOLOGIN;
CREATE ROLE veriflow_runtime LOGIN PASSWORD :'runtime_password' IN ROLE veriflow_app;
