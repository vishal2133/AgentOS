-- One statement snapshots the operator's totals and a bounded page of metadata.
WITH owned AS NOT MATERIALIZED (
    SELECT * FROM agent_runs WHERE user_id=$1
), recent AS (
    SELECT id, agent_id, agent_snapshot->>'name' AS agent, status, created_at,
           started_at, completed_at, result->'usage' AS usage
    FROM owned ORDER BY created_at DESC,id DESC LIMIT 50 OFFSET $2::int
), daily AS (
    SELECT (created_at AT TIME ZONE 'UTC')::date AS day, count(*) AS total,
           count(*) FILTER (WHERE status='completed') AS completed
    FROM owned WHERE created_at >= date_trunc('day', now(), 'UTC') - interval '6 days'
    GROUP BY 1
), permissions AS (
    SELECT p.agent_id, jsonb_object_agg(p.tool_name,CASE WHEN p.require_approval THEN 'review' ELSE 'allow' END) AS grants
    FROM agent_tool_policies p JOIN agents a ON a.id=p.agent_id
    WHERE a.user_id=$1 AND a.archived_at IS NULL GROUP BY p.agent_id
)
SELECT jsonb_build_object(
    'lab',$3::boolean,
    'desktop',$4::boolean,
    'agents',(SELECT count(*) FROM agents WHERE user_id=$1 AND archived_at IS NULL),
    'policies',coalesce((SELECT jsonb_object_agg(agent_id,grants) FROM permissions),'{}'),
    'runs',coalesce((SELECT jsonb_agg(recent ORDER BY created_at DESC,id DESC) FROM recent),'[]'),
    'days',coalesce((SELECT jsonb_agg(daily) FROM daily),'[]'),
    'total',count(*),
    'completed',count(*) FILTER (WHERE status='completed'),
    'active',count(*) FILTER (WHERE status='running'),
    'queued',count(*) FILTER (WHERE status IN ('queued','retry_wait')),
    'pending',count(*) FILTER (WHERE status='waiting_approval'),
    'failed',count(*) FILTER (WHERE status='failed')
) FROM owned;
