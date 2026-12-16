param([ValidateSet('Up','Down','Start','Test')][string]$Mode='Up')
$ErrorActionPreference='Stop'
$old=@{}
foreach ($name in 'GOOS','GOARCH','CGO_ENABLED','AGENTOS_DEMO_KEY','AGENTOS_TEST_INCIDENT') {
    $old[$name]=[Environment]::GetEnvironmentVariable($name)
}
Push-Location $PSScriptRoot
try {
    if ($Mode -eq 'Start') {
        $base='http://127.0.0.1:18080/v1'
        $cred=Get-Credential -UserName operator -Message 'AgentOS local operator'
        $login=@{password=$cred.GetNetworkCredential().Password} | ConvertTo-Json
        $session=Invoke-RestMethod "$base/auth/login" -Method Post -ContentType application/json -Body $login
        $headers=@{Authorization="Bearer $($session.token)"}
        $spec=@{name="Incident investigator $([guid]::NewGuid().ToString('N').Substring(0,8))"
            instructions='Investigate the isolated demo backend. Cite evidence and verify recovery.'
            limits=@{max_iterations=6;max_tool_calls=8;max_retries=1;timeout_seconds=90;token_budget=8192}}
        $agent=Invoke-RestMethod "$base/agents" -Method Post -Headers $headers -ContentType application/json -Body ($spec | ConvertTo-Json)
        $url="$base/agents/$($agent.id)"
        $policy=@{allow=@('get_container_status','get_application_logs','get_resource_metrics','check_service_health','check_dependency_health');require_approval=@('restart_test_container')}
        Invoke-RestMethod "$url/policies" -Method Put -Headers $headers -ContentType application/json -Body ($policy | ConvertTo-Json)
        $run=Invoke-RestMethod "$url/runs" -Method Post -Headers $headers -ContentType application/json -Body '{"task":"Investigate the demo backend HTTP 500 incident","workflow":"incident"}'
        Write-Host "Run $($run.run_id). Keep Watch running."
        $until=(Get-Date).AddMinutes(17)
        while ((Get-Date) -lt $until) {
            $result=Invoke-RestMethod "$base/runs/$($run.run_id)/result" -Headers $headers
            if ($result.status -in 'completed','failed') {
                if ($result.result.answer) { $result.result.answer } else { $result.result | ConvertTo-Json }
                return
            }
            if ($result.status -eq 'waiting_approval') {
                $page=Invoke-RestMethod "$base/approvals?status=pending" -Headers $headers
                $action=$page.approvals | Where-Object { $_.run_id -eq $run.run_id }
                if (!$action) { throw 'No matching request on the first approval page' }
                $action | ConvertTo-Json -Depth 6
                $choice=Read-Host 'Type approve or deny. Anything else leaves the run paused'
                if ($choice -cnotin 'approve','deny') { return }
                Invoke-RestMethod "$base/approvals/$($action.id)/$choice" -Method Post -Headers $headers
            }
            Start-Sleep -Seconds 2
        }
        throw 'Stopped waiting for the incident report'
    }
    if ($Mode -eq 'Up') {
        if (Test-Path .env.incident) { throw 'Lab already configured. Use Down before starting a new incident.' }
        $env:GOOS='linux'
        $env:GOARCH='amd64'
        $env:CGO_ENABLED='0'
        Set-Location apps/api
        go build -o ../../bin/incidentlab ./cmd/incidentlab
        if ($LASTEXITCODE) { throw 'Lab build failed' }
        Set-Location $PSScriptRoot
        $env:AGENTOS_DEMO_KEY=[guid]::NewGuid().ToString('N')+[guid]::NewGuid().ToString('N')
        $env:AGENTOS_DEMO_KEY | Out-File .env.incident -NoClobber -Encoding ascii
        docker compose -f compose.incident.yaml up -d --wait
        if ($LASTEXITCODE) { throw 'Lab startup failed' }
        return
    }
    $env:AGENTOS_DEMO_KEY=Get-Content -LiteralPath .env.incident
    if ($Mode -eq 'Down') {
        docker compose -f compose.incident.yaml down --volumes
        if ($LASTEXITCODE) { throw 'Lab shutdown failed' }
        Remove-Item -LiteralPath .env.incident
    } else {
        $env:AGENTOS_TEST_INCIDENT='1'
        .\tests\queue.ps1
    }
} finally {
    if ($Mode -eq 'Start' -and $headers) {
        try { Invoke-RestMethod "$base/auth/logout" -Method Post -Headers $headers | Out-Null }
        catch { Write-Warning 'The temporary operator session could not be closed.' }
    }
    Pop-Location
    foreach ($name in $old.Keys) { [Environment]::SetEnvironmentVariable($name,$old[$name],'Process') }
}
