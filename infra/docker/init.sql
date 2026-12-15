\getenv api_password AGENTOS_PASSWORD
CREATE ROLE agentos_api LOGIN PASSWORD :'api_password';
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO agentos_api;
