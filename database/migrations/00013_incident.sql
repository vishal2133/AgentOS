-- +goose Up
INSERT INTO tools(name,version,description,input_schema,enabled)
SELECT name,1,description,jsonb_build_object(
 'type','object','properties',jsonb_build_object('service',jsonb_build_object('type','string','enum',jsonb_build_array(target))),
 'required',jsonb_build_array('service'),'additionalProperties',false),true
FROM (VALUES
 ('get_container_status','Check whether the demo backend PID 1 is serving requests.','demo-api'),
 ('get_application_logs','Read the last three sanitized database observations from the demo backend.','demo-api'),
 ('get_resource_metrics','Read demo backend cgroup memory and cumulative CPU usage.','demo-api'),
 ('check_service_health','Probe the demo backend and record its HTTP status.','demo-api'),
 ('check_dependency_health','Probe the demo database simulator and record its HTTP status.','demo-db'),
 ('restart_test_container','Request one demo database simulator restart after human approval.','demo-db')
) AS lab(name,description,target);
ALTER TABLE run_steps DROP CONSTRAINT run_steps_kind_check;
ALTER TABLE run_steps ADD CONSTRAINT run_steps_kind_check CHECK (kind IN
 ('model_started','incident_started','retry','revision','tools','tool_result','final'));
ALTER TABLE run_events DROP CONSTRAINT run_events_kind_check;
ALTER TABLE run_events ADD CONSTRAINT run_events_kind_check CHECK (kind IN
 ('queued','running','retry_wait','completed','failed','waiting_approval',
 'model_started','incident_started','revision','retry','tools','tool_result','final'));

-- +goose Down
-- Foreign keys prevent discarding referenced tools or incident history.
DELETE FROM tools WHERE name IN ('get_container_status','get_application_logs','get_resource_metrics',
 'check_service_health','check_dependency_health','restart_test_container');
ALTER TABLE run_steps DROP CONSTRAINT run_steps_kind_check;
ALTER TABLE run_steps ADD CONSTRAINT run_steps_kind_check CHECK (kind IN
 ('model_started','retry','revision','tools','tool_result','final'));
ALTER TABLE run_events DROP CONSTRAINT run_events_kind_check;
ALTER TABLE run_events ADD CONSTRAINT run_events_kind_check CHECK (kind IN
 ('queued','running','retry_wait','completed','failed','waiting_approval',
 'model_started','revision','retry','tools','tool_result','final'));
