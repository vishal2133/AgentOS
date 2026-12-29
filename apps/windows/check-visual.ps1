# Interactive smoke test. Only the temporary child form may receive actions.
param([switch]$Fixture)
$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Windows.Forms
if($Fixture){
    $form=New-Object Windows.Forms.Form
    $form.Text='Jarvis isolated visual check'
    $form.TopMost=$true
    $form.StartPosition='CenterScreen'
    $box=New-Object Windows.Forms.TextBox
    $box.AccessibleName='Test field'
    $box.Width=220
    $button=New-Object Windows.Forms.Button
    $button.Text='Check'
    $button.Top=70
    $button.Add_Click({if($box.Text -eq 'Jarvis sample'){$button.Text='Verified'}})
    $form.Controls.AddRange(@($box,$button))
    $form.Add_Shown({$form.Activate()})
    $timer=New-Object Windows.Forms.Timer
    $timer.Interval=15000
    $timer.Add_Tick({$form.Close()})
    $timer.Start()
    [void]$form.ShowDialog()
    exit
}
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes,WindowsBase
$src=Get-Content -Raw (Join-Path $PSScriptRoot ScreenControl.cs)
$src=$src.TrimEnd().TrimEnd('}') + @"
    public static void TestFixture(int pid){
        Require(SearchMatches("https://www.youtube.com/results?search_query=C%2B%2B+guide",false,"C++ guide"),"Encoded query failed");
        Require(SearchMatches("https://www.google.co.in/search?q=red%20car",true,"red car"),"Google query failed");
        Require(!SearchMatches("https://www.google.com/search?q=red&q=blue",true,"red"),"Duplicate query accepted");
        Require(!SearchMatches("https://www.google.com/search?x=1#&q=red",true,"red"),"Fragment accepted");
        Require(!SearchMatches("https://www.google.com/search?q=red",false,"red"),"Wrong site accepted");
        string stamp=Fingerprint("tab1","A,B",true);
        Require(stamp.Length==65 && stamp!=Fingerprint("tab2","A,B",true) &&
            stamp!=Fingerprint("tab1","B,A",true),"Page context mismatch");
        Require(Parameter("https://www.youtube.com/results?search_query=C%2B%2B+guide&sp=123","search_query")=="C++ guide","Query changed");
        SetProcessDPIAware();
        var screen=new JarvisScreen();
        Require(screen.root.Current.ProcessId==pid,"Foreground process differs");
        Require(screen.root.Current.ProcessId==pid && screen.root.Current.Name=="Jarvis isolated visual check","Test window not active");
        var field=Find(screen.root,ControlType.Edit,"^Test field$");
        screen.Fill(field,"Jarvis sample",true);
        bool blocked=false;
        try{screen.Fill(field,"Replacement",true);}
        catch(InvalidOperationException ex){blocked=ex.Message=="Nonempty field";}
        Require(blocked && Value(field)=="Jarvis sample","Overwrite check failed");
        var button=Button(screen.root,"^Check$");
        screen.Glide(button,true);
        screen.Click(button,true);
        Thread.Sleep(400);
        Require(button.Current.Name=="Verified","Click failed");
    }
}
"@
Add-Type -TypeDefinition $src -ReferencedAssemblies UIAutomationClient,UIAutomationTypes,WindowsBase,System,System.Core,System.Drawing
$p=Start-Process powershell.exe -WindowStyle Normal -ArgumentList '-NoProfile','-STA','-File',('"{0}"' -f $PSCommandPath),'-Fixture' -PassThru
try{
    Start-Sleep -Milliseconds 3000
    $p.Refresh()
    if($p.HasExited){throw "Fixture exited $($p.ExitCode)"}
    if($p.MainWindowHandle -eq 0){throw 'No fixture window'}
    [void](New-Object -ComObject WScript.Shell).AppActivate($p.Id)
    Start-Sleep -Milliseconds 500
    [JarvisScreen]::TestFixture($p.Id)
    'Verified cursor targeting, typing, overwrite prevention and button state change.'
}finally{if(!$p.HasExited){[void]$p.CloseMainWindow()}}
