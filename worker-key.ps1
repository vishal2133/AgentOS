param([ValidateSet('Save','Forget','Check','Dialog')][string]$Action = 'Save')

$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSEdition -eq 'Desktop') {
    Import-Module "$PSHOME\Modules\Microsoft.PowerShell.Security\Microsoft.PowerShell.Security.psd1"
}
$directory = Join-Path $env:LOCALAPPDATA 'AgentOS'
$file = Join-Path $directory 'worker-groq.dpapi'
if ($Action -eq 'Forget') {
    if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file }
    Write-Host 'Saved key removed. Restart the worker to stop using its in-memory copy.'
    return
}
if ($Action -eq 'Check') {
    $secret = Get-Content -LiteralPath $file | ConvertTo-SecureString
    try {
        if (!$secret.Length) { throw 'Empty saved key.' }
        Write-Host 'Saved worker key is readable by this Windows account.'
    } finally { $secret.Dispose() }
    return
}
function Save-WorkerSecret([SecureString]$secret) {
    if ([System.Net.NetworkCredential]::new('', $secret).Password -cnotmatch '^[A-Za-z0-9_.-]{16,256}\z') {
        throw 'Invalid Groq key format. Nothing saved.'
    }
    [void][System.IO.Directory]::CreateDirectory($directory)
    # Windows PowerShell uses current-user DPAPI when no explicit key is supplied.
    $encrypted = ConvertFrom-SecureString -SecureString $secret
    [System.IO.File]::WriteAllText($file, $encrypted, [System.Text.Encoding]::ASCII)
    $check = Get-Content -LiteralPath $file | ConvertTo-SecureString
    try {
        if ([System.Net.NetworkCredential]::new('', $check).Password -cne [System.Net.NetworkCredential]::new('', $secret).Password) {
            throw 'Saved key verification failed.'
        }
    } finally { $check.Dispose() }
}
if ($Action -eq 'Dialog') {
    Add-Type -AssemblyName System.Windows.Forms
    $form = New-Object Windows.Forms.Form
    $form.Text = 'AgentOS - Save Groq worker key'
    $form.StartPosition = 'CenterScreen'
    $form.TopMost = $true
    $form.ClientSize = New-Object Drawing.Size(460,130)
    $label = New-Object Windows.Forms.Label
    $label.SetBounds(15,12,430,25)
    $label.Text = 'Paste the Groq API key to encrypt it for this Windows account.'
    $box = New-Object Windows.Forms.TextBox
    $box.UseSystemPasswordChar = $true
    $box.SetBounds(15,43,430,26)
    $save = New-Object Windows.Forms.Button
    $save.Text = 'Save and verify'
    $save.SetBounds(295,85,150,32)
    $save.Add_Click({
        try {
            $secret = ConvertTo-SecureString -String $box.Text.Trim() -AsPlainText -Force
            try { Save-WorkerSecret $secret } finally { $secret.Dispose() }
            $box.Clear()
            [void][Windows.Forms.MessageBox]::Show($form,'Encrypted key saved and verified.')
            $form.Close()
        } catch { $label.Text = 'Could not save. Paste just the API key and try again.' }
    })
    $form.Controls.AddRange(@($label,$box,$save))
    $form.AcceptButton = $save
    try { [void]$form.ShowDialog() } finally { $form.Dispose() }
    return
}
$secret = Read-Host 'Enter Groq key to save for AgentOS workers on this Windows account' -AsSecureString
try {
    Save-WorkerSecret $secret
    Write-Host 'Saved encrypted worker key. You can close this window.'
} finally { $secret.Dispose() }
