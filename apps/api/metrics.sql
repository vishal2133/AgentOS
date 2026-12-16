WITH sample AS MATERIALIZED (
 SELECT id,created_at,started_at,completed_at,status,result->'usage' AS usage
 FROM agent_runs WHERE user_id=$1 ORDER BY created_at DESC,id DESC LIMIT 100
), actions AS (
 SELECT event_type,metadata FROM audit_events JOIN sample ON sample.id=audit_events.run_id
 WHERE user_id=$1
)
SELECT jsonb_build_object(
 'count',count(*),
 'completed',count(*) FILTER(WHERE status='completed'),
 'failed',count(*) FILTER(WHERE status='failed'),
 'wait_ms',avg(extract(epoch FROM started_at-created_at)*1000),
 'duration_ms',avg(extract(epoch FROM completed_at-started_at)*1000),
 'tokens',coalesce(sum((usage->>'input_tokens')::bigint+(usage->>'output_tokens')::bigint),0),
 'retries',(SELECT count(*) FROM actions WHERE event_type='run.retry_wait'),
 'denied',(SELECT count(*) FROM actions WHERE event_type='policy.denied'),
 'approvals',(SELECT count(*) FROM actions WHERE event_type='policy.require_approval'),
 'model_ms',(SELECT avg((metadata->>'latency_ms')::float) FROM actions WHERE event_type='provider.response'),
 'tool_ms',(SELECT avg((metadata->>'latency_ms')::float) FROM actions WHERE event_type='policy.allowed')
) FROM sample;
