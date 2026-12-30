using System;
using System.IO;
using System.Drawing;
using System.Text;
using System.Net.Http;
using System.Threading.Tasks;
using System.Windows.Forms;
using System.Diagnostics;
using System.Collections.Generic;
using System.Text.RegularExpressions;
using System.Speech.Synthesis;
using System.Speech.Recognition;
using System.Web.Script.Serialization;
using Microsoft.Win32;
using System.Runtime.InteropServices;

// Interactive Windows companion. Only Go can turn an authorized ticket into actions.
public sealed partial class JarvisWindow : Form {
    const int WakeKeyId=0x4A56;
    const int HotkeyMessage=0x0312;
    const uint NoRepeat=0x4000;
    [DllImport("user32.dll",SetLastError=true)]
    static extern bool RegisterHotKey(IntPtr window,int id,uint modifiers,uint key);
    [DllImport("user32.dll")]
    static extern bool UnregisterHotKey(IntPtr window,int id);
    bool wakeKeyRegistered, captureOpen, keyRequested;
    const int BackupKeyId=0x4A57;
    bool backupKeyRegistered;
    protected override void OnHandleCreated(EventArgs e){
        base.OnHandleCreated(e);
        wakeKeyRegistered=RegisterHotKey(Handle,WakeKeyId,NoRepeat,(uint)Keys.F8);
        backupKeyRegistered=RegisterHotKey(Handle,BackupKeyId,NoRepeat|3u,(uint)Keys.J);
        if(!wakeKeyRegistered && tray.Visible)
            tray.ShowBalloonTip(5000,"Jarvis","F8 unavailable. Another app may already use it. Say Hey Jarvis instead.",ToolTipIcon.Warning);
    }
    protected override void OnHandleDestroyed(EventArgs e){
        if(backupKeyRegistered)UnregisterHotKey(Handle,BackupKeyId);
        backupKeyRegistered=false;
        if(wakeKeyRegistered)UnregisterHotKey(Handle,WakeKeyId);
        wakeKeyRegistered=false;
        base.OnHandleDestroyed(e);
    }
    protected override void WndProc(ref Message message){
        if(message.Msg==HotkeyMessage && (message.WParam.ToInt32()==WakeKeyId || message.WParam.ToInt32()==BackupKeyId)){
            WakeByKey();
            return;
        }
        base.WndProc(ref message);
    }
    void WakeByKey(){
        if(locked || closing || busy || restoring || awaitingEvent || scheduleTicket!=null || ticket!=null || speaker!=null)return;
        if(token==null){if(!startingSaved)ShowDraft("Sign in once to wake Jarvis with F8.");return;}
        if(engine==null){
            session.Restart();
            Listen(true);
        }else if(waitingForWake || captureOpen){
            try{keyRequested=true;SendWakeKey(engine);}
            catch(IOException){ShowDraft("Speech listener unavailable. Please rearm.");}
            catch(InvalidOperationException){ShowDraft("Speech listener unavailable. Please rearm.");}
        }
    }
    static void SendWakeKey(Process child){
        child.StandardInput.NewLine="\n";
        child.StandardInput.WriteLine("hotkey");
        child.StandardInput.Flush();
    }
    static string speechFolder;
    static int device;
    public static void Configure(string folder, int microphone) {
        speechFolder=folder; device=microphone;
    }
    readonly NotifyIcon tray = new NotifyIcon();
    readonly System.Media.SoundPlayer wakePlayer=new System.Media.SoundPlayer();
    readonly WakeDetector detector=new WakeDetector();
    sealed class WakeDetector : IDisposable {
        SpeechRecognitionEngine recognizer;
        bool disabled;
        public bool Match(string data){
            if(disabled || String.IsNullOrEmpty(data) || data.Length>86000)return false;
            try{
                if(recognizer==null){
                    recognizer=new SpeechRecognitionEngine(new System.Globalization.CultureInfo("en-US"));
                    var grammar=new GrammarBuilder();
                    grammar.Culture=recognizer.RecognizerInfo.Culture;
                    grammar.Append(new Choices("Hey Jarvis","Hey Travis","Hey service","Hey Jarvis open Calculator"));
                    recognizer.LoadGrammar(new Grammar(grammar));
                }
                using(var clip=new MemoryStream(Convert.FromBase64String(data),false)){
                    var format=new System.Speech.AudioFormat.SpeechAudioFormatInfo(16000,
                        System.Speech.AudioFormat.AudioBitsPerSample.Sixteen,
                        System.Speech.AudioFormat.AudioChannel.Mono);
                    recognizer.SetInputToAudioStream(clip,format);
                    var result=recognizer.Recognize(TimeSpan.FromSeconds(2));
                    recognizer.SetInputToNull();
                    return result!=null && result.Text=="Hey Jarvis" && result.Confidence>=0.85f &&
                        result.Audio.AudioPosition+result.Audio.Duration>=TimeSpan.FromSeconds(clip.Length/32000.0-0.8);
                }
            }catch(Exception){disabled=true;return false;}
        }
        public void Dispose(){
            disabled=true;
            if(recognizer!=null)recognizer.Dispose();
        }
    }
    Task<byte[]> wakeAudio;
    static void ConfigureVoice(SpeechSynthesizer voice){
        foreach(var installed in voice.GetInstalledVoices()){
            if(installed.Enabled && installed.VoiceInfo.Name=="Microsoft Hazel Desktop"){
                voice.SelectVoice(installed.VoiceInfo.Name);
                break;
            }
        }
        voice.Rate=-1;
        voice.Volume=85;
    }
    static readonly object voiceGate=new object();
    static Process neural;
    static byte[] NaturalSpeech(string text){
        if(text.Length>1600 || !File.Exists(Path.Combine(speechFolder,@"data\voice\en_GB-jenny_dioco-medium.onnx")))return null;
        lock(voiceGate){
            try{
                if(neural==null || neural.HasExited){
                    if(neural!=null)neural.Dispose();
                    neural=Process.Start(new ProcessStartInfo{
                        FileName=Path.Combine(speechFolder,@".venv\Scripts\python.exe"),
                        Arguments="-I -u voice.py",WorkingDirectory=speechFolder,
                        UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,RedirectStandardOutput=true
                    });
                }
                neural.StandardInput.WriteLine(Convert.ToBase64String(Encoding.UTF8.GetBytes(text)));
                neural.StandardInput.Flush();
                var line=neural.StandardOutput.ReadLineAsync();
                if(!line.Wait(15000) || line.Result==null)throw new IOException("Voice unavailable");
                var data=Convert.FromBase64String(line.Result);
                if(data.Length<100 || data.Length>4000000)throw new IOException("Invalid audio length");
                return data;
            }catch(Exception e){
                Console.Error.WriteLine("Jenny unavailable, using Windows speech. "+e.GetType().Name);
                if(neural!=null){
                    try{if(!neural.HasExited)neural.Kill();}catch(Exception){}
                    neural.Dispose();neural=null;
                }
                return null;
            }
        }
    }
    static byte[] RenderWakeReply(){
        var greeting=NaturalSpeech("Yes, Vishal?");
        if(greeting!=null)return greeting;
        using(var voice=new SpeechSynthesizer())
        using(var clip=new MemoryStream()){
            ConfigureVoice(voice);
            voice.SetOutputToWaveStream(clip);
            voice.Speak("Yes, Vishal?");
            voice.SetOutputToNull();
            return clip.ToArray();
        }
    }
    async Task PlayWakeReply(Process child){
        tray.Text="Jarvis - replying to wake word";
        try{
            var audio=await wakeAudio;
            if(child!=engine || locked || closing)return;
            using(var clip=new MemoryStream(audio,false)){
                wakePlayer.Stream=clip;
                await Task.Run(()=>wakePlayer.PlaySync());
            }
        }catch(Exception){
            if(child==engine && !locked && !closing)System.Media.SystemSounds.Asterisk.Play();
        }
        if(child!=engine || locked || closing)return;
        child.StandardInput.NewLine="\n";
        child.StandardInput.WriteLine("ack");
        child.StandardInput.Flush();
    }
    readonly TextBox input = new TextBox(), output = new TextBox(), password = new TextBox();
    readonly Button preview = new Button(), confirm = new Button(), arm = new Button();
    readonly CheckBox ai = new CheckBox();
    readonly CheckBox chat = new CheckBox();
    readonly CheckBox autoRoute = new CheckBox();
    readonly CheckBox quick = new CheckBox();
    readonly CheckBox memory=new CheckBox(),interrupt=new CheckBox();
    readonly Button reviewMemory=new Button(),clearMemory=new Button(),skip=new Button();
    readonly Button stop = new Button();
    readonly Label hint = new Label();
    SpeechSynthesizer speaker;
    readonly Label status = new Label();
    readonly Timer deadline = new Timer();
    readonly Timer approvalLimit = new Timer{Interval=60000};
    readonly HttpClient http = new HttpClient(new HttpClientHandler { UseProxy=false, AllowAutoRedirect=false });
    readonly JavaScriptSerializer json = new JavaScriptSerializer();
    Process engine;
    string ticket, token;
    bool busy, closing, locked;
    int generation;
    bool resumeAfterApproval;
    bool pendingCalculation,pendingScreen,pendingVision;
    bool pendingTask,pendingEvent,awaitingEvent;
    WorkProfile pendingRoutine;
    string batchReminder;
    int batchCount,batchFocus;
    bool batchTasks;
    static int SplitFocus(ref string command){
        var match=Regex.Match(command,@"^(?<list>(?:open|launch|bring up) .+?)(?:,? (?:and then|then|and) |, )start (?:a )?(?<minutes>[1-9][0-9]{0,2})[ -]minutes? focus (?:timer|session)[.!?]*$",RegexOptions.IgnoreCase);
        if(!match.Success)return 0;
        int minutes=int.Parse(match.Groups["minutes"].Value);
        if(minutes>180)throw new InvalidOperationException("Choose 1 to 180 focus minutes.");
        command=match.Groups["list"].Value;
        return minutes;
    }
    static bool SafeBatch(Reply r){
        if(!r.batch || r.steps==null || r.steps.Length<2 || r.steps.Length>5)return false;
        var seen=new HashSet<string>();
        for(int i=0;i<r.steps.Length;i++){
            var s=r.steps[i];
            if(!QuickLaunch(new[]{s}))return false;
            if(s.operation=="task" && i==r.steps.Length-1 && s.control=="today")continue;
            if(!String.IsNullOrEmpty(s.operation) || s.pick!=0 || !seen.Add(s.app+" "+s.url))return false;
        }
        return true;
    }
    public class Preferences {
        public bool Unified=true,Quick,LocalMemory,Interrupt,AutoRoute,ManualPlanner;
    }
    static string SettingsPath(){
        return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"AgentOS","Jarvis","preferences.json");
    }
    static Preferences ReadPreferences(string path){
        if(!File.Exists(path))return new Preferences();
        return new JavaScriptSerializer().Deserialize<Preferences>(File.ReadAllText(path))??new Preferences();
    }
    static void WritePreferences(string path,Preferences value){WriteLocalSettings(path,value);}
    static void WriteLocalSettings(string path,object value){
        Directory.CreateDirectory(Path.GetDirectoryName(path));
        string temp=path+"."+Guid.NewGuid().ToString("N")+".tmp";
        try{
            File.WriteAllText(temp,new JavaScriptSerializer().Serialize(value));
            if(File.Exists(path))File.Replace(temp,path,null);
            else File.Move(temp,path);
        }finally{if(File.Exists(temp))File.Delete(temp);}
    }
    void ConfigurePreferences(){
        Preferences settings;
        try{settings=ReadPreferences(SettingsPath());}
        catch(Exception){settings=new Preferences();status.Text="Settings unavailable. Using defaults.";}
        chat.Checked=settings.Unified;
        ai.Checked=!chat.Checked && settings.ManualPlanner;
        memory.Checked=settings.LocalMemory;
        interrupt.Checked=settings.Interrupt;
        autoRoute.Checked=!memory.Checked && settings.AutoRoute;
        quick.Checked=settings.Quick;
        foreach(var box in new[]{chat,quick,memory,interrupt,autoRoute,ai}){
            box.CheckedChanged+=delegate{
                try{
                    WritePreferences(SettingsPath(),new Preferences{Unified=chat.Checked,Quick=quick.Checked,
                        LocalMemory=memory.Checked,Interrupt=interrupt.Checked,AutoRoute=autoRoute.Checked,ManualPlanner=ai.Checked});
                }catch(Exception){status.Text="Could not save preferences. Changes apply only to this window.";}
            };
        }
    }
    readonly Stopwatch session = new Stopwatch();
    readonly Timer sessionLimit = new Timer();
    readonly Timer countdown=new Timer{Interval=1000};
    readonly DailyTools daily=new DailyTools();
    sealed class DailyTools {
        static readonly Dictionary<string,int> durations=new Dictionary<string,int>(StringComparer.OrdinalIgnoreCase){
            {"a",1},{"an",1},{"one",1},{"two",2},{"three",3},{"four",4},{"five",5},{"six",6},{"seven",7},{"eight",8},{"nine",9},{"ten",10},
            {"eleven",11},{"twelve",12},{"fifteen",15},{"twenty",20},{"twenty five",25},{"thirty",30},{"forty",40},{"forty five",45},{"fifty",50},{"sixty",60}
        };
        public static string NormalizeDuration(string text){
            text=Regex.Replace(text,@"\bhalf an hour$","30 minutes",RegexOptions.IgnoreCase);
            return Regex.Replace(text,@"\b((?:twenty|forty)[ -]five|[a-z]+)(?=[ -](?:second|minute|hour)s?(?: (?:focus |study )?timer)?$)",delegate(Match match){
                int value;
                return durations.TryGetValue(match.Value.Replace('-',' '),out value)?value.ToString():match.Value;
            },RegexOptions.IgnoreCase);
        }
        DateTime due;
        string label, lastShort;
        DateTime shortUntil;
        public void Reset(){label=lastShort=null;}
        public void ScheduledAlert(){lastShort=null;}
        static readonly Regex timerRequest=new Regex(@"^(?:(?:set|start) (?:a |an )?(?:(?:focus |study )?timer for )?(\d{1,4})[ -](seconds?|minutes?|hours?)(?: (?:focus |study )?timer)?|remind me (?:to )?(.{1,100}) in (\d{1,4}) (seconds?|minutes?|hours?))$",RegexOptions.IgnoreCase);
        public string TakeDue(DateTime now){
            if(label==null || now<due)return null;
            string result=label;
            if(result!="Time is up." && result!="Focus session complete. Time for a break."){
                lastShort=result;
                shortUntil=now.AddHours(24);
            }
            label=null;
            return result;
        }
        public string Reply(string input,DateTime now){
            string request=RequestText(input).TrimEnd('.','!','?');
            string lower=request.ToLowerInvariant();
            switch(lower){
                case "what time is it":case "what's the time":case "tell me the time":case "what is the time":
                    return now.ToLocalTime().ToString("h:mm tt");
                case "what day is it":case "what's today's date":case "what is today's date":case "today's date":case "what is the date":
                    return now.ToLocalTime().ToString("dddd, d MMMM yyyy");
                case "check my battery":case "battery status":case "battery percentage":case "what's my battery percentage":case "how much battery is left":case "how much battery do i have left":
                    var power=SystemInformation.PowerStatus;
                    if(power.BatteryChargeStatus==BatteryChargeStatus.Unknown || (power.BatteryChargeStatus & BatteryChargeStatus.NoSystemBattery)!=0)return "Battery level unavailable.";
                    return Math.Round(power.BatteryLifePercent*100)+" percent battery"+(power.PowerLineStatus==PowerLineStatus.Online?", plugged in.":".");
                case "check disk space":case "how much storage is left":case "how much free space do i have":case "check my storage":
                    var drive=new DriveInfo(Path.GetPathRoot(Environment.SystemDirectory));
                    return Math.Round(drive.AvailableFreeSpace/1073741824.0,1)+" GB free on your Windows drive.";
                case "stop timer":case "stop the timer":case "cancel timer":case "cancel the timer":case "cancel my timer":case "cancel reminder":case "cancel my reminder":
                    if(label==null)return "No timer is running.";
                    label=null;return "Timer cancelled.";
                case "time remaining":case "how much time is left":case "how much time is left on my timer":case "check my timer":
                    if(label==null)return "No timer is running.";
                    var seconds=(int)Math.Max(0,Math.Ceiling((due-now).TotalSeconds));
                    return (seconds/60)+" minutes and "+(seconds%60)+" seconds left.";
                case "start a focus session":case "start focus mode":case "start a pomodoro":case "start a study session":
                    request="start a 25 minute focus timer";break;
                case "start a break":case "start a short break":
                    request="start a 5 minute timer";break;
            }
            var snooze=Regex.Match(NormalizeDuration(lower),@"^(?:snooze(?: (?:it|that|(?:the |my |this )?reminder))?(?: for)?|remind me again in) ([1-9][0-9]{0,3}) (minutes?|hours?)$");
            if(snooze.Success && lastShort!=null && now<shortUntil){
                if(label!=null)return "Another timer is already running.";
                int minutes=int.Parse(snooze.Groups[1].Value)*(snooze.Groups[2].Value.StartsWith("hour")?60:1);
                if(minutes>1440)return "Choose one minute to 24 hours.";
                label=lastShort;
                due=now.AddMinutes(minutes);
                return "Snoozed for "+minutes+" minutes.";
            }
            if(lower.StartsWith("remind me again in "))return null;
            var m=timerRequest.Match(NormalizeDuration(request));
            if(!m.Success){
                if(Regex.IsMatch(lower,@"^remind me .*\bat [0-9]"))return null;
                if(Regex.IsMatch(lower,@"^(remind me|(?:set|start) (?:a )?.*timer)\b"))return "Try saying set a timer for 10 minutes, or remind me to stretch in 20 minutes.";
                return null;
            }
            if(label!=null)return "A timer is already running. Say cancel timer before starting another.";
            bool reminder=m.Groups[3].Success;
            int n=int.Parse(m.Groups[reminder?4:1].Value);
            string unit=m.Groups[reminder?5:2].Value.ToLowerInvariant();
            int duration=n*(unit.StartsWith("hour")?3600:unit.StartsWith("minute")?60:1);
            if(duration<1 || duration>86400)return "Choose a duration from one second to 24 hours.";
            due=now.AddSeconds(duration);
            if(!reminder && request.IndexOf("focus timer",StringComparison.OrdinalIgnoreCase)>=0){
                label="Focus session complete. Time for a break.";
                return "Focus session started for "+n+" "+unit+".";
            }
            label=reminder?m.Groups[3].Value:"Time is up.";
            return (reminder?"Reminder":"Timer")+" set for "+n+" "+unit+".";
        }
    }
    async Task DailyReply(string reply){
        output.Text=reply;
        status.Text="Speaking.";
        await Speak(reply);
        await Task.Delay(EchoGuardMs);
    }
    static string YouTubeHome(string text){
        var match=Regex.Match(text,@"^(?:(?:open(?: up)?|launch|start|go to|bring up|pull up|take me to|show me|access|switch to)\s+)?(?:(?:my|the)\s+)?you[\s-]*tube(?:\.com)?(?:\s+(?:website|home\s?page|app))?(?:,?\s+for me)?(?:\s+(?:in|on|using|from|via)\s+(?:my\s+)?(brave|chrome)(?:\s+browser)?)?(?:,?\s+(?:please|for me|now))?[.!?,]*$",RegexOptions.IgnoreCase);
        if(!match.Success)return null;
        return "Open YouTube"+(match.Groups[1].Success?" in "+match.Groups[1].Value:"");
    }
    // Only successful, single-page scrolls can be repeated by a short follow-up.
    string lastScroll;
    static bool EchoedRequest(string request,string speech){
        if(String.IsNullOrWhiteSpace(request) || String.IsNullOrWhiteSpace(speech))return false;
        if(Regex.IsMatch(request.Trim(),@"^(?:repeat|say|read aloud|pronounce|spell|translate)\b",RegexOptions.IgnoreCase))return false;
        var a=Regex.Replace(request.ToLowerInvariant(),@"[^\p{L}\p{N}]+"," ").Trim();
        var b=Regex.Replace(speech.ToLowerInvariant(),@"[^\p{L}\p{N}]+"," ").Trim();
        return a.Length>=4 && a.Contains(" ") && a==b;
    }
    static string ScrollCommand(string text,string previous){
        string s=Regex.Replace(text.ToLowerInvariant(),@"[\s,.!?-]+"," ").Trim();
        s=Regex.Replace(s,@"(?: (?:please|for me|again|once more|one more time|one more page|a little more|a bit more|some more|more|further|a little|a bit|once))+$","");
        s=Regex.Replace(s,@"^(?:okay |ok |hey |just |please |now |and |then |again |could you |can you |would you )+","");
        s=Regex.Replace(s,@"\b(?:the screen|this screen|on the page|on this page|on the screen)\b","the page");
        s=Regex.Replace(s,@"\b(?:a little bit|a bit|a little) (up|down)\b","$1");
        s=Regex.Replace(s,@"^scroll(?:ing)? (up|down)(?: \1)+$","scroll $1");
        var m=Regex.Match(s,@"^(?:and |now |again )?(?:keep |continue )?scroll(?:ing|ed)?(?: (?:the page|this page|it|a little|a bit|further|more))? ?(up|down)(?: the page)?(?: scroll \1)*$");
        if(m.Success)return "Scroll "+m.Groups[1].Value;
        if(previous!="Scroll down" && previous!="Scroll up")return null;
        if(Regex.IsMatch(s,@"^(?:go |move |further |more )?(?:up|down)$"))return s.EndsWith("down")?"Scroll down":"Scroll up";
        if(Regex.IsMatch(s,@"^(?:again|do (?:it|that)|once more|one more time|one more|more|some more|a little more|a bit more|keep going|continue|(?:keep |continue )?scroll(?:ing)?|scroll further)$"))return previous;
        return null;
    }
    static string RequestText(string text){
        var s=Regex.Replace(text.Trim(),@"^(?:(?:(?:hey )?jarvis|please|(?:can|could|would|will) you(?: mind)?|would you mind|go ahead and|i(?:'d|’d| would) like you to|i want you to|i need you to)[, ]+)+","",RegexOptions.IgnoreCase).TrimEnd('?');
        if(Regex.IsMatch(s,@"^(?:snooze|remind me again in) ",RegexOptions.IgnoreCase))return DailyTools.NormalizeDuration(s.TrimEnd('.','!'));
        s=Regex.Replace(s,@"^what['’]?s (?=(?:on )?my (?:google )?(?:calendar|schedule|agenda)\b)","what is ",RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"^(?:(?:hey\s+)?jarvis|please|(?:can|could|would|will)\s+you|i\s+want\s+you\s+to)[,.:!?\s-]+(?=.+)", "", RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"^(?:open(?: up)?|launch|start|take me to|go to|pull up|bring up|show me)\s+(?:the\s+)?you[\s-]*tube(?:\.com)?[,.!]?\s+(?:(?:and(?: then)?|then|&)\s+)?(?:play|watch)\s+(?=\S)","Open YouTube and play ",RegexOptions.IgnoreCase);
        if(VisionControl(s)!=null)return s;
        var scroll=ScrollCommand(s,null);
        if(scroll!=null)return scroll;
        var home=YouTubeHome(s);
        if(home!=null)return home;
        if(WorkRoutine(s))return s;
        if(Regex.IsMatch(s,@"^(?:add|create|copy|read|list|remind me)\b",RegexOptions.IgnoreCase))return s;
        s=Regex.Replace(s,@"^(?:bring up|pull up|start|launch|take me to|show me) (?:the )?(vs code|visual studio code|agent ?os|my downloads|downloads|chess|net ?mirror|anime|(?:my )?(?:git ?hub|leeet ?code|leet ?code|gmail|mails?)|google calendar|my calendar|google drive|leet ?code|chat ?gpt)\b","Open $1",RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"(?:,? (?:for me|please|right now))+(?=[.!]?$)","",RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"^(?:bring up|pull up|fire up|start up|start|launch|opening|take me to|go to|show me) (?:the )?(calculator|notepad|brave|chrome|you ?tube|google)(?=$|[ .!])","Open $1",RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"^(?:let['\u2019]?s |i want to )?watch (?:some )?anime( in (?:chrome|brave))?[.!?]?$","Open anime$1",RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"^(?:i(?:'d|’d| would) like to watch|i want to watch|let['’]s watch|put on|play me|watch) (.+)$","Play $1",RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"^(?:look up|look for|find|find me|search for) (.+?) on (google|you ?tube)[.!]?$","Search $2 for $1",RegexOptions.IgnoreCase);
        s=Regex.Replace(s,@"^(?:work out|figure out|tell me what) ([-0-9].*?)(?: is)?[.!]?$","Calculate $1",RegexOptions.IgnoreCase);
        switch(s.TrimEnd('.','!').ToLowerInvariant()){
            case "make it louder":case "turn it up":case "turn up the sound":return "Volume up";
            case "make it quieter":case "turn it down":case "turn down the sound":return "Volume down";
            case "pause it":case "pause that":case "hold the video":return "Pause";
            case "resume it":case "continue playing":case "continue the video":case "play it again":return "Resume";
            case "skip it":case "skip this one":case "next one":return "Next video";
            case "mute it":return "Mute";
            case "unmute it":return "Unmute";
        }
        return s;
    }
    static bool NeedsPlan(string text){
        return Regex.IsMatch(RequestText(text),@"^(?:(?:i need|i want|i(?:'d|’d| would) like|give me|set up|make|prepare|save|write|show me|bring up|pull up|get me|take me to|put|create|start|find|look up|look for|go to)\b.*\b(?:notes?|files?|folders?|director(?:y|ies)|text editor|calculator|notepad|browser|brave|chrome|youtube|google|videos?|playlist|music|reminder)\b|(?:look up|look for|find me|search the web for|browse to|put on|jot down|write down)\s+.+)",RegexOptions.IgnoreCase);
    }
    public class WorkProfile {
        public int Minutes=25;
        public string[] Tabs=new[]{"GitHub","Google Calendar","LeetCode"};
        public string Browser="Brave";
        static readonly Dictionary<string,string> destinations=new Dictionary<string,string>(StringComparer.OrdinalIgnoreCase){
            {"GitHub","https://github.com/vishal2133"},{"Google Calendar","https://calendar.google.com/"},
            {"LeetCode","https://leetcode.com/"},{"ChatGPT","https://chatgpt.com/"},
            {"Gmail","https://mail.google.com/mail/u/0/#inbox"},{"Google Drive","https://drive.google.com/"},
            {"Stack Overflow","https://stackoverflow.com/"},{"Go docs","https://pkg.go.dev/"},
            {"Python docs","https://docs.python.org/3/"},{"Docker docs","https://docs.docker.com/"}
        };
        public static WorkProfile Load(string text){
            string path=Path.Combine(Path.GetDirectoryName(SettingsPath()),"work-routine.json");
            var profile=new WorkProfile();
            if(File.Exists(path)){
                try{
                    if(new FileInfo(path).Length>4096)throw new InvalidDataException();
                    profile=new JavaScriptSerializer().Deserialize<WorkProfile>(File.ReadAllText(path));
                }catch(Exception){throw new InvalidOperationException("Check work-routine.json before starting work.");}
            }
            if(profile==null || !profile.Valid())throw new InvalidOperationException("Check work-routine.json. Choose 1 to 3 supported tabs and 1 to 180 minutes.");
            profile.Browser=Regex.IsMatch(text,@" in (?:Google )?Chrome[.!?]*$",RegexOptions.IgnoreCase)?"Chrome":"Brave";
            return profile;
        }
        public bool Valid(){
            if(Minutes<1 || Minutes>180 || Tabs==null || Tabs.Length<1 || Tabs.Length>3)return false;
            var seen=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            foreach(string tab in Tabs)
                if(tab==null || !destinations.ContainsKey(tab) || !seen.Add(tab))return false;
            return true;
        }
        public string Command(){
            var actions=new List<string>{"Open AgentOS in VS Code"};
            foreach(string tab in Tabs)actions.Add("Open "+tab+" in "+Browser);
            actions.Add("List my tasks for today");
            return String.Join(" then ",actions);
        }
        public bool Matches(Step[] steps){
            if(steps==null || steps.Length!=Tabs.Length+2)return false;
            for(int i=0;i<steps.Length;i++){
                var step=steps[i];
                if(step==null || step.pick!=0 || step.path!=null || step.to!=null || step.text!=null ||
                   step.topic!=null || step.channel!=null || step.minutes!=0 || step.due!=null || step.recurrence!=null)return false;
                if(i==steps.Length-1)return step.operation=="task" && step.control=="today" && step.url==null && String.IsNullOrEmpty(step.app);
                if(!String.IsNullOrEmpty(step.operation) || step.control!=null)return false;
                if(i==0){
                    if(step.app!="AgentOS in VS Code" || !String.IsNullOrEmpty(step.url))return false;
                }else if(step.app!=Browser || step.url!=destinations[Tabs[i-1]])return false;
            }
            return false;
        }
    }
    static bool WorkRoutine(string text){
        return Regex.IsMatch(text.Trim(),@"^(?:hey jarvis[, ]+)?(?:let['’]?s start working|start my workday|start my morning routine|start my work routine|start work)(?: in (?:Google )?Chrome| in Brave)?[.!?]*$",RegexOptions.IgnoreCase);
    }
    static bool CalendarCommand(string text){
        return Regex.IsMatch(text,@"^(?:(?:book|schedule|reschedule) |(?:add|create|cancel|delete|remove|move) (?:(?:(?:my|the|a|an) )?(?:(?:google )?calendar )?(?:meeting|event|appointment) |.+ (?:on|to|from|in) (?:my )?(?:google )?calendar\b)|move .+ to (?:[0-9]|at |today|tomorrow|(?:mon|tues|wednes|thurs|fri|satur|sun)day))",RegexOptions.IgnoreCase);
    }
    static bool CalendarApproval(string text){
        return Regex.IsMatch((text??"").Trim(),@"^(?:hey jarvis[, ]+)?confirm calendar[.!]?\z",RegexOptions.IgnoreCase);
    }
    string[] visibleVideos=new string[0];
    DateTime videosUntil;
    static string ScreenFollowup(string text,string[] titles){
        var command=RequestText(text).TrimEnd('.','?','!');
        if(ScreenRequest(command) || titles.Length==0)return text;
        var match=Regex.Match(command,@"^(?:play|open|click) (?:the )?(?:(?:video|one) (?:called|titled|named|that says) )?(.+)$",RegexOptions.IgnoreCase);
        var words=Regex.Replace((match.Success?match.Groups[1].Value:command).ToLowerInvariant().Replace("'","").Replace("\u2019",""),@"[^\p{L}\p{M}\p{N}]+"," ").Trim();
        if(words.Length<2 || words.Length>150 || (!match.Success && (!words.Contains(" ") || words.Length<8)))return text;
        // A local miss must not become a global YouTube search.
        if(match.Success){
            var original=Regex.Replace(command,@"^(?:play|open|click) ","",RegexOptions.IgnoreCase);
            original=Regex.Replace(original.ToLowerInvariant().Replace("'","").Replace("\u2019",""),@"[^\p{L}\p{M}\p{N}]+"," ").Trim();
            foreach(var title in titles)if(title.Trim()==original)return "Play visible video "+original;
        }
        if(Regex.IsMatch(command,@"^(?:play (?:it|music|next|previous|the next|the previous|my playlist|my .+ playlist)|open (?:youtube|chrome|brave|calculator|github|gmail|agentos))$",RegexOptions.IgnoreCase))return text;
        if(match.Success && Regex.IsMatch(command,@"^(?:play |click |open (?:the )?(?:video|one) )",RegexOptions.IgnoreCase)
            && !Regex.IsMatch(command,@"\b(?:on spotify|on youtube|via spotify|in chrome|in brave)$",RegexOptions.IgnoreCase))
            return "Play visible video "+words;
        foreach(var title in titles)if((" "+title.Trim()+" ").Contains(" "+words+" "))return "Play visible video "+words;
        return text;
    }
    static string VisionControl(string command){
        if(String.IsNullOrWhiteSpace(command) || command.Length>240 || Regex.IsMatch(command,@"\p{Cc}"))return null;
        command=command.TrimEnd('.','!','?');
        if(Regex.IsMatch(command,@"(?i)^(?:read|read out|read aloud|scan) (?:all (?:the )?(?:text|words) (?:on|from) |(?:the )?text (?:on|from) |everything on )?(?:my |the |this )?(?:entire |full |whole )?screen(?: aloud| to me)?$"))return "read";
        return Regex.IsMatch(command,@"(?i)^(?:(?:look at|analy[sz]e|describe|explain|summari[sz]e|check|inspect|understand) (?:my |the |this )?(?:entire |full |whole )?screen\b.*|(?:what|where|which|why|how|can|is|do|tell me|help me|find|explain|summari[sz]e|analy[sz]e|describe|debug|review|check)\b.*\b(?:on|in|at|from) (?:my |the |this )?(?:entire |whole |full )?screen\b.*)$")?"analyze":null;
    }
    static bool ScreenRequest(string command){
        if(VisionControl(command)!=null)return true;
        if(Regex.IsMatch(command,@"^(?:find something (?:more recent|newer)|show newer videos|show more recent videos|show me something more recent|show videos from this week|filter by this week)[.!?]*$",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(command,@"^(?:search here for |use (?:the )?search (?:box|bar|field) to search for |(?:type|enter) .+? (?:in|into) (?:the )?search (?:box|bar|field) and (?:click search|submit|search)\b)",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(command,@"^(?:(?:click|press|select) (?:on )?(?:the )?(?:new tab|search box|search field|search bar|google search|search|pause|play)(?: button)?(?: on (?:my |the )?screen)?|(?:type|enter|write) .+? (?:in|into) (?:the )?(?:notepad|(?:google )?search (?:box|bar|field)))[.!?]*$",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(command,@"^(?:go back(?: one page| to (?:the )?(?:(?:search |youtube )?results|previous page))?|back|(?:go to the )?previous page)[.!?]*$",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(command,@"^(?:play|open|click) (?:the )?(?:visible |on screen |one (?:called|named|titled|that says) |video on screen )",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(command,@"^(?:scroll (?:the page )?(up|down|to the top|to the bottom)(?: please)?|(?:play|open|click|select) (?:on )?(?:the )?(?:(?:video|result) (?:number )?)?(first|second|third|fourth|fifth|one|two|three|four|five|1st|2nd|3rd|4th|5th|[1-5])(?: (?:one|video|result|search result))?(?: from (?:the )?(?:search )?results)?)[.!?]*$",RegexOptions.IgnoreCase))return true;
        return Regex.IsMatch(command,@"^(?:what(?:['\u2019]?s| is) on my screen|what (?:do you see on my screen|am i watching)|(?:read|describe) (?:my|the) screen|close(?: it| (?:the |this )?(?:youtube )?(?:video|tab)| youtube)?|click (?:the )?(?:youtube )?(?:search|pause|play)(?: button)?|type .+ (?:in|into) (?:the )?youtube search(?: box| bar)?|(?:enter |exit )?full ?screen|(?:turn|switch|enable|disable|show|hide) (?:on |off )?(?:the )?(?:closed )?(?:captions?|subtitles?|cc)(?: on| off)?|(?:closed )?(?:captions?|subtitles?|cc) (?:on|off)|(?:(?:open|show|set|change|switch|increase|decrease|lower|best) (?:the )?)?(?:youtube |video )?quality(?: .+)?|(?:change|switch) to (?:auto|[0-9]+[pk]))[.!?]*$",RegexOptions.IgnoreCase);
    }
    static bool FinanceRequest(string text){
        if(Regex.IsMatch(RequestText(text),@"^(?:(?:let me know|tell me|notify me) (?:when|if) .+ (?:drops in price|gets cheaper|goes on sale|drops)|how much do i have left|how much is left in my budget|what(?:'s| is) my budget|budget status|where did my money go(?: this month)?|break down my spending)[.!?]*$",RegexOptions.IgnoreCase))return true;
        return Regex.IsMatch(RequestText(text),@"^(?:(?:i )?(?:spent|paid)|(?:add|log|record) (?:an )?expense|(?:compare (?:the )?|check )prices?|find the best price|how much (?:did i spend|have i spent)|what did i spend|(?:show|list) my (?:monthly )?expenses|(?:today|yesterday)['\u2019]?s expenses|monthly expenses|(?:set|update|change|show|check|remove) (?:my |a )?(?:monthly )?budget|how much budget|what is my monthly budget|show (?:my )?spending|(?:track|watch) (?:the )?price of|stop (?:tracking|watching)|notify me when the price drops for|list price watches|(?:list|show) my price alerts)\b",RegexOptions.IgnoreCase);
    }
    static bool DesktopRequest(string text){
        if(FinanceRequest(text))return true;
        if(ScreenRequest(RequestText(text)))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:brightness|make it (?:brighter|dimmer)|(?:increase|decrease|turn|raise|lower|set) (?:up |down )?(?:the )?(?:screen )?brightness)\b",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(RequestText(text),@"^next question[.!?]*$",RegexOptions.IgnoreCase))return false;
        if(CalendarCommand(RequestText(text)))return true;
        if(WorkRoutine(RequestText(text)))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:what(?:['’]s| is) (?:on )?my|read my|check my|list my) (?:google )?(?:calendar|schedule|agenda)(?: (?:for )?(today|tomorrow))?[.!?]*$",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:snooze|(?:cancel|stop) (?:recurring )?(?:reminder|task)|remind me|set (?:a )?reminder|sync task|(?:(?:show|list) )?(?:today|tomorrow)['’]s tasks)\b",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:listen to |spotify,? play )",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(RequestText(text),@"^good (morning|afternoon|evening)[.!]?$",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:add (?:a )?task|add to my to[ -]?do list|create (?:a )?task|(?:mark|complete|reopen) task|list (?:my )?tasks|show my tasks|what are my tasks|pending tasks|read my to do list|what's on my to do list|(?:give me (?:my |a )?)?daily briefing|morning briefing|good morning|take a screenshot|minimize all windows|restore windows|set (?:the )?brightness)\b",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:find|look up) .+ on (?:git ?hub|stack ?overflow|leet ?code|python docs|go docs)[.!]?$",RegexOptions.IgnoreCase))return true;
        if(NeedsPlan(text))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:calculate\b|compute\b|(?:what is|what's) [-0-9]+(?:\.[0-9]+)?\s*(?:[+*/×÷-]|x|into|times|plus|minus|multiplied by|divided by)\s*[-0-9])",RegexOptions.IgnoreCase))return true;
        if(Regex.IsMatch(RequestText(text),@"^(?:pause|resume|skip|next|previous|mute|unmute|volume|rewind|fast forward|go back 10 seconds|go to the (?:next|previous)|(?:set|change|turn|increase|decrease|raise|lower) (?:up |down )?(?:the |system )?volume)\b",RegexOptions.IgnoreCase))return true;
        return Regex.IsMatch(RequestText(text),@"^(?:open|launch|play|search|google|youtube|use (?:brave|chrome)|list files|(?:create|copy|read) (?:a )?(?:folder|file|note)|https?://)\b",RegexOptions.IgnoreCase);
    }
    public class Reply { public bool batch; public int number; public bool interrupted;
        public string prefix,run_id,route;
        public Turn[] history;
        public string[] profile;
        public string token, refresh, ticket, status, answer, provider, reason;
        public Step[] steps;
        public Result[] results;
        public bool desktop;
    }
    public class Turn { public string question,answer; }
    public class Step { public string app, url, operation, path, to, text, channel, topic, control, due, recurrence; public int pick, minutes; }
    public class Result { public string status, output; }

    // This object contains no execution ticket. Only identical finalized text
    // can reuse the local route. Authorization and arguments stay on the final path.
    sealed class PreparedRoute {
        public readonly string Text,Command;
        public readonly bool Agent,Desktop;
        public PreparedRoute(string text){
            Text=text;
            Command=RequestText(text);
            Agent=VisionControl(Command)==null && AgentRequest(text);
            Desktop=DesktopRequest(text);
        }
        public static PreparedRoute Final(PreparedRoute prior,string text){
            return prior!=null && prior.Text==text?prior:new PreparedRoute(text);
        }
    }
    sealed class CaptionTurn {
        readonly EchoInput pcm=EchoInput.ForCaptions();
        readonly Action<string> update;
        public readonly Task Done;
        public CaptionTurn(Action<string> update){
            this.update=update;
            Done=Task.Run((Action)Run);
        }
        public void Push(byte[] block){
            if(!pcm.Push(block))pcm.Dispose();
        }
        public void Finish(){pcm.Finish();}
        void Run(){
            try{
                using(var recognizer=new SpeechRecognitionEngine(new System.Globalization.CultureInfo("en-US")))
                using(var complete=new System.Threading.ManualResetEventSlim()){
                    recognizer.LoadGrammar(new DictationGrammar());
                    recognizer.SpeechHypothesized+=delegate(object sender,SpeechHypothesizedEventArgs e){update(e.Result.Text);};
                    recognizer.SpeechRecognized+=delegate(object sender,SpeechRecognizedEventArgs e){update(e.Result.Text);};
                    recognizer.RecognizeCompleted+=delegate{complete.Set();};
                    AttachEcho(recognizer,pcm);
                    recognizer.RecognizeAsync(RecognizeMode.Multiple);
                    if(!complete.Wait(30000))recognizer.RecognizeAsyncCancel();
                }
            }catch(Exception error){
                System.Diagnostics.Trace.WriteLine("Caption stream unavailable: "+error.GetType().Name);
            }finally{pcm.Dispose();}
        }
    }
    public class Event { public string state, text; }
    static Process StartSpeech(bool check, bool talking=false) {
        var psi = new ProcessStartInfo {
            WorkingDirectory=speechFolder,
            FileName=Path.Combine(speechFolder,@".venv\Scripts\python.exe"),
            Arguments="-I -u speech.py "+(check?"--check":(talking?"--conversation ":"--listen ")+device),
            UseShellExecute=false, CreateNoWindow=true,
            RedirectStandardInput=true,RedirectStandardOutput=true
        };
        psi.EnvironmentVariables.Clear();
        foreach(string name in new[]{"SystemRoot","TEMP","TMP","USERPROFILE","LOCALAPPDATA","APPDATA","PATH","JARVIS_SPEECH_DEVICE"}){
            string value=Environment.GetEnvironmentVariable(name);
            if(!String.IsNullOrEmpty(value))psi.EnvironmentVariables[name]=value;
        }
        psi.EnvironmentVariables["HF_HUB_OFFLINE"]="1";
        if(!check)psi.EnvironmentVariables["JARVIS_STREAM_PCM"]="1";
        return Process.Start(psi);
    }
    static bool QuickLaunch(Step[] steps) {
        if(steps==null || steps.Length!=1)return false;
        var s=steps[0];
        if(s!=null && s.operation=="music" && (s.app=="Brave" || s.app=="Chrome") && s.url==null)
            return (s.control=="spotify track" && !String.IsNullOrWhiteSpace(s.text)) || s.control=="spotify playlist" || s.control=="youtube playlist";
        if(s!=null && s.operation=="task" && s.url==null && s.path==null && (s.control=="expenses_tools" || s.control=="prices" || s.control=="expense" || s.control=="expenses_today" || s.control=="expenses_yesterday" || s.control=="expenses_month"))
            return !String.IsNullOrWhiteSpace(s.text) && s.text.Length<=240 && FinanceRequest(s.text);
        if(s!=null && s.operation=="task" && s.url==null && s.path==null)
            return s.control=="agenda" || (s.control=="snooze" && s.minutes>=1 && s.minutes<=1440) || s.control=="schedule" || s.control=="today" || s.control=="tomorrow" || s.control=="invalid" || s.control=="sync" || s.control=="add" || s.control=="list" || s.control=="complete" || s.control=="reopen" || s.control=="briefing";
        if(s!=null && s.operation=="vision")return s.app=="Windows" && s.url==null && s.path==null && s.pick==0 &&
            !String.IsNullOrEmpty(s.control) && s.control==VisionControl(s.text);
        if(s!=null && s.operation=="screen" && s.app=="Windows" && s.url==null && s.path==null && s.pick==0){
            if(s.control=="visibletitle")return Regex.IsMatch(s.text??"", @"\A[\p{L}\p{M}\p{N}][\p{L}\p{M}\p{N} ,.'?!:+&_-]{1,149}\z");
            if(s.control=="typesubmit" || s.control=="typesearch" || s.control=="typenote" || s.control=="typefield" || s.control=="typegoogle")return Regex.IsMatch(s.text??"", @"\A[A-Za-z0-9][A-Za-z0-9 ,.'?+&_-]{0,99}\z");
            return String.IsNullOrEmpty(s.text) && Regex.IsMatch(s.control??"", @"\A(recentweek|browserback|result[1-5]|scroll(?:up|down|top|bottom)|describe|closevideo|captionson|captionsoff|quality(menu|auto|highest|lowest|144|240|360|480|720|1080|1440|2160|4320)|focussearch|newtab|googlesearch|clicksearch|clickpause|clickplay|fullscreen|exitfullscreen)\z");
        }
        if(s!=null && s.operation=="system")return Regex.IsMatch(s.control??"", @"^(minimize|restore|(?:brighter|dimmer)(?: (?:100|[1-9][0-9]?))?|brightness (?:100|[1-9][0-9]?))\z");
        if(s!=null && s.operation=="calculate" && (String.IsNullOrEmpty(s.app)||s.app=="Calculator") && s.path==null && s.url==null && s.pick==0)
            return Regex.IsMatch(s.text??"", @"^The answer is (?:approximately )?-?[0-9]+(?:\.[0-9]+)?\.\z");
        if(s!=null && s.operation=="media" && s.app=="Windows" && s.path==null && s.url==null && s.pick==0)
            return Regex.IsMatch(s.control??"", @"^(pause|resume|previous|next|forward|back|mute|unmute|(?:quieter|louder)(?: (?:100|[1-9][0-9]?))?|volume (?:100|[1-9]?[0-9]))\z");
        if(s==null || !String.IsNullOrEmpty(s.operation) || s.path!=null || s.to!=null || s.text!=null || s.pick<0 || s.pick>5)return false;
        if(s.app=="Calculator" || s.app=="Notepad" || s.app=="VS Code" || s.app=="AgentOS in VS Code" || s.app=="Downloads")return s.pick==0 && String.IsNullOrEmpty(s.url);
        if(s.app!="Brave" && s.app!="Chrome")return false;
        if(s.url=="http://127.0.0.1:5173/")return s.pick==0;
        if(Regex.IsMatch(s.url??"", @"^http://127\.0\.0\.1:5173/#agent=[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\z"))return s.pick==0;
        if(Array.IndexOf(new[]{"https://www.amazon.in/","https://www.flipkart.com/","https://docs.google.com/spreadsheets/","https://www.google.com/maps/","https://www.google.com/travel/","https://music.youtube.com/","https://www.youtube.com/results?search_query=home+workout"},s.url)>=0)return s.pick==0;
        if(s.url=="https://www.chess.com/play" || s.url=="https://net11.cc/home" || s.url=="https://hianime.lu/homepage")return s.pick==0;
        if(s.url==s.app.ToLowerInvariant()+"://newtab/")return s.pick==0;
        Uri dest;
        if(s.pick==0 && Uri.TryCreate(s.url,UriKind.Absolute,out dest) && dest.Scheme=="https" && dest.IsDefaultPort && dest.UserInfo=="" &&
            Array.IndexOf(new[]{"open.spotify.com","news.google.com","github.com","stackoverflow.com","leetcode.com","mail.google.com","calendar.google.com","drive.google.com","chatgpt.com","docs.python.org","pkg.go.dev","docs.docker.com","www.postgresql.org"},dest.Host)>=0)return true;
        return Uri.TryCreate(s.url,UriKind.Absolute,out dest) && dest.Scheme=="https" && dest.IsDefaultPort &&
            dest.UserInfo=="" && (dest.Host=="www.youtube.com" || (dest.Host=="www.google.com" && s.pick==0));
    }
    public static void Check() {
        CheckRoutines();
        if(!FinanceRequest("Set my monthly budget to 10000") || !DesktopRequest("Track the price of Logitech B170") || !DesktopRequest("I spent 150 rupees on lunch.") || !FinanceRequest("How much did I spend today?") ||
            !QuickLaunch(new[]{new Step{operation="task",control="prices",text="Compare prices for Logitech M170"}}))
            throw new Exception("Shopping and expenses routing failed");
        string combo="Open VS Code, GitHub and start a 25-minute focus timer.";
        if(SplitFocus(ref combo)!=25 || combo!="Open VS Code, GitHub" ||
            !SafeBatch(new Reply{batch=true,steps=new[]{new Step{app="Calculator"},new Step{app="Notepad"}}}) ||
            SafeBatch(new Reply{batch=true,steps=new[]{new Step{app="Calculator"},new Step{app="Calculator"}}}))
            throw new Exception("Multi-app routing failed");
        if(!ScreenRequest(RequestText("Find something more recent.")) || !DesktopRequest("Open the third one") ||
            !QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="recentweek"}}) ||
            !ScreenRequest(RequestText("Can you search here for graph algorithms?")) ||
            !DesktopRequest("Type binary search in the search box and click search") ||
            !QuickLaunch(new[]{new Step{operation="screen",control="typesubmit",app="Windows",text="graph algorithms"}}) ||
            !DesktopRequest("Click the new tab button") || !DesktopRequest("Type hello in Notepad") ||
            !QuickLaunch(new[]{new Step{operation="screen",control="typefield",app="Windows",text="test"}}))
            throw new Exception("Visual action routing failed");
        if(!DesktopRequest("Can you explain the error on my screen?") ||
            !QuickLaunch(new[]{new Step{operation="vision",app="Windows",control="read",text="Read my entire screen"}}) ||
            QuickLaunch(new[]{new Step{operation="vision",app="Windows",control="analyze",text="open youtube"}}))
            throw new Exception("Screen privacy checks failed");
        const string agentUrl="http://127.0.0.1:5173/#agent=12345678-1111-4444-8888-123456789abc";
        if(!DesktopRequest("Hey Jarvis, open DSA Mentor.") ||
            !QuickLaunch(new[]{new Step{app="Brave",url=agentUrl}}) ||
            QuickLaunch(new[]{new Step{app="Brave",url=agentUrl+"&next=evil"}}) ||
            !QuickLaunch(new[]{new Step{app="Brave",url="http://127.0.0.1:5173/"}}) ||
            QuickLaunch(new[]{new Step{app="Brave",url="http://127.0.0.1:5173/other"}}))
            throw new Exception("Dashboard shortcut validation failed");
        string sample="Your next meeting starts at three. You still have time to review the project notes before the meeting begins.";
        if(NewSpeech("Your next meeting starts at three.",sample)!="You still have time to review the project notes before the meeting begins." ||
            NewSpeech(sample,sample)!="" || NewSpeech("","First.")!="First.")
            throw new Exception("Reply segmentation failed");
        if(DesktopRequest("Next question.") || AgentRequest("Give me interview questions") || AgentRequest("Ask me a mock interview question.") || !AgentRequest("Hey Jarvis, ask my DSA mentor to explain graphs.") ||
            !AgentRequest("Run my placement preparation workflow.") ||
            !AgentRequest("Schedule interview practice every evening.") ||
            !AgentRequest("Read today's technology briefing.") ||
            !AgentRequest("Follow up, show an example.") || AgentRequest("Open YouTube") ||
            AgentRequest("What's on my calendar?") || SpokenAgentText("**Hello** [W1]")!="Hello")
            throw new Exception("Agent voice routing failed");
        CheckSpeechQueue().GetAwaiter().GetResult();
        if(RenderWakeReply().Length<100)throw new Exception("Empty wake reply");
        using(var probe=new WakeDetector())
        using(var voice=new SpeechSynthesizer()){
            foreach(var words in new[]{"Hey Jarvis","Hey Travis","Hey Jarvis open Calculator","Today is Monday"}){
                using(var pcm=new MemoryStream()){
                    voice.SetOutputToAudioStream(pcm,new System.Speech.AudioFormat.SpeechAudioFormatInfo(
                        16000,System.Speech.AudioFormat.AudioBitsPerSample.Sixteen,System.Speech.AudioFormat.AudioChannel.Mono));
                    voice.Speak(words);
                    voice.SetOutputToNull();
                    var watch=Stopwatch.StartNew();
                    bool match=probe.Match(Convert.ToBase64String(pcm.ToArray()));
                    Console.WriteLine("Wake probe: "+words+" -> "+match+" ("+watch.ElapsedMilliseconds+" ms)");
                    if(match && words!="Hey Jarvis")throw new Exception("Unexpected wake greeting");
                }
            }
        }
        CheckDeviceStorage();
        if(!DesktopRequest("Play my Study playlist on YouTube") || !DesktopRequest("Spotify play Yellow") ||
            !QuickLaunch(new[]{new Step{operation="music",control="spotify track",app="Brave",text="Yellow"}}))
            throw new Exception("Music routing failed");
        if(!DesktopRequest("Good afternoon!")||!DesktopRequest("Good evening.")||DesktopRequest("Good night"))throw new Exception("Greeting routing failed");
        if(!DesktopRequest("Create an event called Study tomorrow at 5 PM") ||
           !DesktopRequest("Reschedule Study to tomorrow at 6 PM") || !DesktopRequest("Cancel my meeting called Study tomorrow") ||
           !CalendarApproval("Confirm calendar.") || CalendarApproval("Do not confirm calendar") ||
           CalendarApproval("confirm calendar then open gmail") || QuickLaunch(new[]{new Step{operation="calendar",control="cancel"}}))
            throw new Exception("Calendar command check failed");
        if(!DesktopRequest("Whats on my calendar tomorrow?") || RequestText("Whats on my calendar tomorrow?")!="what is on my calendar tomorrow" ||
            !DesktopRequest("What's on my calendar tomorrow?") || !DesktopRequest("Read my schedule for today") ||
            !DesktopRequest("Snooze for 10 minutes") || !DesktopRequest("Stop reminder 1") ||
            new DailyTools().Reply("Remind me again in 10 minutes",DateTime.UtcNow)!=null ||
            !DesktopRequest("Remind me to study at 5 PM") || new DailyTools().Reply("Remind me to study at 5 PM",DateTime.UtcNow)!=null ||
            !DesktopRequest("Give me my daily briefing") || !DesktopRequest("Add task study Python") ||
            !DesktopRequest("Let's start working.") ||
            !QuickLaunch(new[]{new Step{operation="task",control="list"}}) ||
            QuickLaunch(new[]{new Step{operation="system",control="screenshot"}}))throw new Exception("Daily routing failed");
        var profile=new WorkProfile{Tabs=new[]{"GitHub","Google Calendar"},Minutes=50};
        var expected=new[]{new Step{app="AgentOS in VS Code"},new Step{app="Brave",url="https://github.com/vishal2133"},
            new Step{app="Brave",url="https://calendar.google.com/"},new Step{operation="task",control="today"}};
        if(!profile.Valid() || !profile.Matches(expected) || !DesktopRequest("Hey Jarvis, lets start working!") ||
           profile.Command()!="Open AgentOS in VS Code then Open GitHub in Brave then Open Google Calendar in Brave then List my tasks for today" ||
           new WorkProfile{Tabs=new[]{"GitHub then Open Calculator"}}.Valid() ||
           new WorkProfile{Minutes=181}.Valid() || WorkRoutine("Let's start working then open Calculator"))
            throw new Exception("Work routine routing failed");
        expected[1].url="https://github.com.example.org/";
        if(profile.Matches(expected))throw new Exception("Unexpected work tab accepted");
        var focus=new DailyTools();
        var tools=new DailyTools();
        var start=DateTime.UtcNow;
        if(!focus.Reply("Start a 50 minute focus timer",start).Contains("50") ||
           !focus.Reply("Start a 25 minute focus timer",start).Contains("already") ||
           focus.TakeDue(start.AddMinutes(49))!=null || !focus.TakeDue(start.AddMinutes(50)).Contains("Focus session complete"))
            throw new Exception("Work timer failed");
        if(!tools.Reply("Remind me to stretch in ten minutes",start).StartsWith("Reminder set") ||
            !tools.Reply("Start a focus session",start).Contains("already") ||
            tools.TakeDue(start.AddMinutes(9))!=null || tools.TakeDue(start.AddMinutes(10))!="stretch" ||
            tools.TakeDue(start.AddMinutes(11))!=null || !tools.Reply("Start a focus session",start).Contains("25") ||
            !tools.Reply("Cancel timer",start).Contains("cancelled") || tools.TakeDue(start.AddHours(1))!=null ||
            tools.Reply("Explain timers",start)!=null || !tools.Reply("Start a 25 hour timer",start).Contains("24 hours") ||
            !tools.Reply("Set a timer for half an hour",start).Contains("30 minutes") ||
            !tools.Reply("Check my timer",start.AddMinutes(5)).Contains("25 minutes"))
            throw new Exception("Timer verification failed");
        var shortTest=new DailyTools();
        shortTest.Reply("Remind me to stretch in 5 seconds",start);
        if(shortTest.TakeDue(start.AddSeconds(6))!="stretch" ||
           shortTest.Reply("Snooze for ten minutes",start.AddSeconds(7))!="Snoozed for 10 minutes." ||
           shortTest.TakeDue(start.AddMinutes(10))!=null ||
           shortTest.TakeDue(start.AddMinutes(11))!="stretch")throw new Exception("Short snooze failed");
        string path=Path.Combine(Path.GetTempPath(),"jarvis-check-"+Guid.NewGuid().ToString("N")+".json");
        try{
            if(ReadPreferences(path).Quick)throw new Exception("Quick launch must be opt-in");
            WritePreferences(path,new Preferences{Quick=true,AutoRoute=true});
            WritePreferences(path,new Preferences{Quick=true,LocalMemory=true,Interrupt=true});
            var saved=ReadPreferences(path);
            if(!saved.Quick || !saved.Unified || !saved.LocalMemory || !saved.Interrupt || saved.AutoRoute)
                throw new Exception("Settings round trip failed");
        }finally{if(File.Exists(path))File.Delete(path);}
        if(RequestText("Could you please pull up YouTube for me?")!="Open YouTube" ||
            RequestText("Turn it down please")!="Volume down" ||
            RequestText("Can you open You Tube, please?")!="Open YouTube" ||
            RequestText("launch my YouTube on Chrome!")!="Open YouTube in Chrome" ||
            RequestText("Hey Jarvis. Open up YouTube for me in Brave browser.")!="Open YouTube in Brave" ||
            RequestText("Can you access YouTube?")!="Open YouTube" ||
            DesktopRequest("How can I access YouTube?") ||
            !DesktopRequest("open youtube and play ludwig video") || AgentRequest("open youtube and play ludwig video") ||
            RequestText("Hey Jarvis. Open up You Tube, and then play Ludwig video")!="Open YouTube and play Ludwig video" ||
            YouTubeHome("Open YouTube and play piano")!=null ||
            !QuickLaunch(new[]{new Step{app="Brave",url="https://www.youtube.com/"}}) ||
            RequestText("Let's watch some anime.")!="Open anime" ||
            RequestText("Lets watch some anime in Chrome")!="Open anime in Chrome" ||
            !QuickLaunch(new[]{new Step{app="Brave",url="https://net11.cc/home"}}) ||
            QuickLaunch(new[]{new Step{app="Brave",url="https://net11.cc/home/other"}}) ||
            RequestText("I want to watch Sidemen Hide and Seek")!="Play Sidemen Hide and Seek" ||
            !NeedsPlan("I need a folder called Study with a reminder called Plan to revise arrays") ||
            DesktopRequest("Can you tell me the capital of India?") || DesktopRequest("How do I pause the video?"))
            throw new Exception("Natural request routing failed");
        if(!DesktopRequest("Calculate 6 into 8") || !DesktopRequest("What is 12 plus 3?") ||
            !QuickLaunch(new[]{new Step{operation="calculate",app="Calculator",text="The answer is 2980954."}}))
            throw new Exception("Calculator routing failed");
        if(!EchoedRequest("Scroll down", "Scroll down!") || EchoedRequest("Repeat this","Repeat this") ||
            EchoedRequest("Scroll down","Scrolled down."))throw new Exception("Echo detection failed.");
        foreach(string phrase in new[]{"Scroll down the screen","Okay, scroll down again!","Scroll down down","Scroll down","Scroll down again!","Can you please scroll down a bit more?","Scroll down, scroll down.","Keep scrolling down","Scroll down further","Scroll down once more"}){
            var scrollRoute=new PreparedRoute(phrase);
            if(!scrollRoute.Desktop || scrollRoute.Agent || scrollRoute.Command!="Scroll down")
                throw new Exception("Scroll routing failed for "+phrase);
        }
        foreach(string phrase in new[]{"Again","Do it again","Keep scrolling","One more time","More","Scroll again"})
            if(ScrollCommand(RequestText(phrase),"Scroll down")!="Scroll down" ||
               ScrollCommand(RequestText(phrase),"Scroll up")!="Scroll up" || ScrollCommand(phrase,null)!=null)
                throw new Exception("Scroll context failed for "+phrase);
        if(ScrollCommand("Don't scroll down","Scroll down")!=null || ScrollCommand("How do I scroll down?",null)!=null ||
            ScrollCommand("Scroll up again","Scroll down")!="Scroll up")throw new Exception("Scroll boundary failed");
        var shown=new[]{"i found the weirdest place in la"};
        if(ScreenFollowup("Weirdest place",shown)!="Play visible video weirdest place" ||
            ScreenFollowup("Play the weirdest place",shown)!="Play visible video weirdest place" ||
            ScreenFollowup("Play Weirdest place in New York",shown)!="Play visible video weirdest place in new york" ||
            !ScreenRequest("Go back") || ScreenRequest("Go back 10 seconds") ||
            ScreenFollowup("Play second",shown)!="Play second" || ScreenFollowup("Pause",shown)!="Pause")
            throw new Exception("Visible title follow-up failed");
        foreach(string command in new[]{"Play second","Play the third one","Scroll down","Scroll up","What's on my screen?","Turn on caption","Set quality to 1080p","Close it","Type Ludwig in YouTube search","Click search","Increase the brightness by 10 percent","Decrease volume"})
            if(!DesktopRequest(command))throw new Exception("Missing voice control: "+command);
        if(!QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="result3"}})
            || !QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="scrolldown"}})
            || QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="result6"}})
            || !QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="quality1080"}})
            || !QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="typesearch",text="Ludwig"}})
            || QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="click anything"}})
            || QuickLaunch(new[]{new Step{operation="screen",app="Windows",control="typesearch",text="A\nB"}}))
            throw new Exception("Screen control validation failed.");
        if(!DesktopRequest("Can you pause the video?") || !DesktopRequest("Set the volume to 40 percent")
            || !QuickLaunch(new[]{new Step{operation="media",app="Windows",control="next"}})
            || QuickLaunch(new[]{new Step{operation="media",app="Windows",control="volume 101"}}))
            throw new Exception("Media routing check failed");
        using(var recognizer=InterruptEngine())
        using(var synth=new SpeechSynthesizer()){
            foreach(string phrase in new[]{"Jarvis stop","Jarvis stop listening","Stop listening","Stop"}){
                using(var clip=new MemoryStream()){
                    synth.SetOutputToWaveStream(clip);
                    synth.Speak(phrase);
                    synth.SetOutputToNull();
                    clip.Position=0;
                    recognizer.SetInputToWaveStream(clip);
                    var match=recognizer.Recognize(TimeSpan.FromSeconds(4));
                    if(match==null || match.Text!=phrase || match.Confidence<0.72f)
                        throw new Exception("Interrupt test failed for "+phrase+" "+(match==null?"no match":match.Text+" "+match.Confidence));
                    recognizer.SetInputToNull();
                }
            }
            using(var pcm=new MemoryStream()){
                synth.SetOutputToAudioStream(pcm,new System.Speech.AudioFormat.SpeechAudioFormatInfo(16000,
                    System.Speech.AudioFormat.AudioBitsPerSample.Sixteen,System.Speech.AudioFormat.AudioChannel.Mono));
                synth.Speak("Jarvis stop");
                synth.SetOutputToNull();
                using(var source=new EchoInput(pcm.ToArray())){
                    AttachEcho(recognizer,source);
                    var match=recognizer.Recognize(TimeSpan.FromSeconds(4));
                    if(match==null || match.Text!="Jarvis stop" || source.BytesRead<=0)
                        throw new Exception("PCM interruption stream failed.");
                    recognizer.SetInputToNull();
                }
            }
            var prior=new PreparedRoute("Open YouTube");
            if(!prior.Desktop || PreparedRoute.Final(prior,prior.Text)!=prior ||
                PreparedRoute.Final(prior,"Open Calculator").Command!="Open Calculator" ||
                PreparedRoute.Final(prior,"Why is the sky blue?").Desktop)
                throw new Exception("Stale command preparation.");
            using(var pcm=new MemoryStream()){
                synth.SetOutputToAudioStream(pcm,new System.Speech.AudioFormat.SpeechAudioFormatInfo(16000,
                    System.Speech.AudioFormat.AudioBitsPerSample.Sixteen,System.Speech.AudioFormat.AudioChannel.Mono));
                synth.Speak("Open YouTube and play a video about how computers communicate over the internet.");
                synth.SetOutputToNull();
                var bytes=pcm.ToArray();
                int updates=0;
                var turn=new CaptionTurn(delegate(string text){
                    if(!String.IsNullOrWhiteSpace(text))System.Threading.Interlocked.Increment(ref updates);
                });
                for(int offset=0;offset<bytes.Length;offset+=3840){
                    var block=new byte[Math.Min(bytes.Length-offset,3840)];
                    Array.Copy(bytes,offset,block,0,block.Length);
                    turn.Push(block);
                    System.Threading.Thread.Sleep(120);
                }
                int early=updates;
                turn.Finish();
                if(!turn.Done.Wait(5000) || early==0)throw new Exception("No in-progress Windows captions.");
                Console.WriteLine("Caption updates before end of simulated speech: "+early);
            }
            Console.WriteLine("All interruption phrases and PCM streaming passed using synthetic audio.");
        }
        if(!DesktopRequest("Could you please open YouTube?") || !DesktopRequest("Create a note called Ideas")
            || DesktopRequest("How do I open YouTube?") || DesktopRequest("Compare databases"))
            throw new Exception("Unified routing check failed");
        var app=new Step{app="Calculator"};
        if(!QuickLaunch(new[]{app}) || !QuickLaunch(new[]{new Step{app="Brave",url="https://www.youtube.com/results?search_query=piano",pick=2}})
            || QuickLaunch(new[]{app,app}) || QuickLaunch(new[]{new Step{operation="create",app="Calculator"}})
            || QuickLaunch(new[]{new Step{app="Chrome",url="https://www.google.com.example.org/"}}))
            throw new Exception("Quick launch policy failed");
        if(!StopPhrase("Jarvis, stop listening.") || StopPhrase("Explain stop signs"))
            throw new Exception("Voice stop check failed");
        using(var audio=new MemoryStream())
        using(var voice=new SpeechSynthesizer()){
            ConfigureVoice(voice);
            Console.WriteLine("Fallback voice: "+voice.Voice.Name);
            if(File.Exists(Path.Combine(speechFolder,@"data\voice\en_GB-jenny_dioco-medium.onnx"))){
                var clip=NaturalSpeech("Take your time. I'm listening.");
                if(clip==null || Encoding.ASCII.GetString(clip,0,4)!="RIFF")throw new Exception("Jenny synthesis failed");
                Console.WriteLine("Jenny offline speech passed.");
            }
            voice.SetOutputToWaveStream(audio);
            var announcement=ReminderSpeech("Drink water");
            if(announcement!="Reminder. Drink water")throw new Exception("Reminder text failed");
            Playback(voice,announcement).GetAwaiter().GetResult();
            voice.SetOutputToNull();
            if(audio.Length<100)throw new Exception("No speech generated");
            voice.SetOutputToNull();
            bool cancelled=false;
            voice.SpeakStarted+=delegate {cancelled=true;voice.SpeakAsyncCancelAll();};
            Playback(voice,"Skip this sentence before I finish speaking.",()=>cancelled).GetAwaiter().GetResult();
            if(!cancelled)throw new Exception("Skip check failed");
            Console.WriteLine("Automatic speech playback to memory and voice stop passed.");
        }
        using(var child=StartSpeech(true))
        using(var speaker=new SpeechSynthesizer()){
            try{
                foreach(var phrase in new[]{"Hey Jarvis","Open Calculator","Hey Jarvis, open Notepad","Today is Monday","Hey Jarvis, open Calculator","Hey Jarvis, open YouTube","Hey Jarvis, open D S A Mentor","Please explain how a computer network works and how packets travel over the internet to another computer"}){
                    using(var stream=new MemoryStream()){
                        speaker.SetOutputToWaveStream(stream);
                        speaker.Speak(phrase);
                        speaker.SetOutputToNull();
                        child.StandardInput.WriteLine(Convert.ToBase64String(stream.ToArray()));
                    }
                }
                child.StandardInput.Close();
                if(!child.WaitForExit(90000))throw new TimeoutException("Speech check timed out.");
                var report=child.StandardOutput.ReadToEnd();
                Console.WriteLine(report);
                if(child.ExitCode!=0 || !report.Contains("checks passed"))
                    throw new Exception("Speech check failed. Run jarvis.ps1 -Setup and retry.");
            }finally{if(!child.HasExited)child.Kill();}
        }
    }
    static T Place<T>(Form form,T control,string label,int x,int y,int width,int height) where T:Control {
        control.Text=label;
        control.SetBounds(x,y,width,height);
        form.Controls.Add(control);
        return control;
    }
    JarvisWindow() {
        Text="Jarvis | Faster-Whisper Small";
        Font=new Font("Segoe UI",10);
        ClientSize=new Size(570,688);
        FormBorderStyle=FormBorderStyle.FixedSingle;
        MaximizeBox=false;
        StartPosition=FormStartPosition.CenterScreen;
        Place(this,status,"Enter your local operator password to enable the listener.",18,15,534,48);
        password.UseSystemPasswordChar=true;
        Place(this,password,"",18,67,312,30);
        Place(this,arm,"Sign in and listen",342,64,210,34);
        Place(this,ai,"Plan with local Qwen",18,110,205,27);
        Place(this,chat,"Unified voice + automatic re-listening",230,110,322,27);
        input.Multiline=true; input.MaxLength=1000; input.ScrollBars=ScrollBars.Vertical;
        Place(this,input,"",18,146,534,75);
        Place(this,preview,"Preview command",18,232,250,36);
        Place(this,confirm,"Confirm plan",302,232,250,36);
        output.Multiline=true; output.ReadOnly=true; output.ScrollBars=ScrollBars.Vertical;
        Place(this,output,"",18,280,534,112);
        Place(this,memory,"Local memory (100 chats + preferences)",18,398,329,38);
        Place(this,reviewMemory,"Review",350,400,96,32);
        Place(this,clearMemory,"Clear",456,400,96,32);
        Place(this,interrupt,"Listen during speech for Stop to skip or Stop listening for standby",18,438,416,50);
        Place(this,skip,"Skip",450,446,102,32);
        memory.CheckedChanged+=delegate { if(memory.Checked)autoRoute.Checked=false; RefreshButtons(); };
        reviewMemory.Click+=async delegate { await Work("reviewMemory"); };
        clearMemory.Click+=async delegate {
            if(MessageBox.Show(this,"Delete all saved Jarvis exchanges and preferences?","Clear memory",MessageBoxButtons.YesNo,MessageBoxIcon.Question,MessageBoxDefaultButton.Button2)==DialogResult.Yes)
                await Work("clearMemory");
        };
        skip.Click+=delegate { SkipSpeech(); };
        Place(this,hint,"Brave is the default. Say in Chrome to override.",18,492,420,42);
        Place(this,autoRoute,"Auto routing: allow Groq to receive this conversation’s questions and up to three earlier exchanges for complex requests or local failures.",18,534,534,49);
        autoRoute.Visible=false;
        Place(this,quick,"Quick launch lets nearby voices run tasks, read all screens aloud, control YouTube, log expenses, set budgets, track prices or submit searches and close video tabs.",18,589,534,49);
        quick.CheckedChanged+=delegate { InvalidatePreview(); };
        Place(this,stop,"Stop",450,494,102,32);
        stop.Click+=delegate { InvalidatePreview(); ShowDraft("Stopped. Microphone off."); };
        chat.CheckedChanged+=delegate {
            InvalidatePreview();input.Clear();
            autoRoute.Visible=chat.Checked;
            if(chat.Checked)ai.Checked=false;
            hint.Text=chat.Checked?"Ask a question or give a command. Say stop listening to return to standby.":"Brave is the default. Say in Chrome to override.";
        };
        http.BaseAddress=new Uri("http://127.0.0.1:18080/v1/");
        http.Timeout=TimeSpan.FromSeconds(65);
        tray.Icon=SystemIcons.Information;
        tray.Text="Jarvis - microphone off";
        tray.ContextMenuStrip=new ContextMenuStrip();
        tray.ContextMenuStrip.Items.Add("Wake silently",null,delegate { WakeByKey(); });
        tray.ContextMenuStrip.Items.Add("Live captions",null,delegate {
            if(engine!=null && !locked && token!=null){Show();WindowState=FormWindowState.Normal;Activate();}
        });
        tray.ContextMenuStrip.Items.Add("Pause and show",null,delegate { ShowDraft("Listening paused."); });
        tray.ContextMenuStrip.Items.Add("Resume listening",null,async delegate {
            if(engine!=null || locked || busy || restoring)return;
            if(token==null || ticket!=null){ShowDraft("Sign in or review your request first.");return;}
            await Work("listen");
        });
        tray.ContextMenuStrip.Items.Add("Exit Jarvis",null,delegate { Close(); });
        tray.DoubleClick+=delegate { ShowDraft("Listening paused."); };
        tray.Visible=true;
        countdown.Tick+=async delegate {
            if(locked || closing)return;
            var alert=daily.TakeDue(DateTime.UtcNow);
            if(alert!=null){
                System.Media.SystemSounds.Exclamation.Play();
                tray.ShowBalloonTip(10000,"Jarvis timer",alert,ToolTipIcon.Info);
                hint.Text="Timer: "+alert;
                if(alert!="Time is up.")announcements.Enqueue(alert);
            }
            if(!wakeKeyRegistered && IsHandleCreated)
                wakeKeyRegistered=RegisterHotKey(Handle,WakeKeyId,NoRepeat,(uint)Keys.F8);
            if(announcements.Count>0 && CanAnnounce())
                await AnnounceReminder(announcements.Dequeue());
        };
        countdown.Start();
        reminderPoll.Tick+=async delegate {
            if(refreshingCalendar || restoring)return;
            if(remembered && DateTime.UtcNow>=renewAt && !busy && ticket==null)return;
            if(DateTime.UtcNow>=nextProactive){
                refreshingCalendar=true;
                try{await Proactive();}finally{refreshingCalendar=false;}
            }
            await PollReminders();
        };
        reminderPoll.Start();
        arm.Click+=async delegate { await Work("listen"); };
        preview.Click+=async delegate { await Work("preview"); };
        confirm.Click+=async delegate { await Work(ticket!=null?"confirm":"check"); };
        autoRoute.CheckedChanged+=delegate { RefreshButtons(); };
        input.TextChanged+=delegate { InvalidatePreview(); };
        input.KeyDown+=async delegate(object sender,KeyEventArgs e){
            if(e.KeyCode==Keys.Enter && !e.Shift && preview.Enabled){
                e.SuppressKeyPress=true;
                if(ticket==null)await Work("preview");
            }
        };
        ai.CheckedChanged+=delegate { InvalidatePreview(); };
        deadline.Tick+=delegate { ShowDraft("Listening timed out. Click Listen to rearm."); };
        sessionLimit.Tick+=delegate { ShowDraft("One hour completed. Listening paused."); };
        approvalLimit.Tick+=delegate {
            approvalLimit.Stop();
            if(!resumeAfterApproval || ticket==null || busy || closing || locked)return;
            InvalidatePreview();
            RecoverVoice("Plan expired. Nothing was run.",true);
        };
        ConfigurePreferences();
        InstallDeviceLogin();
        SystemEvents.SessionSwitch+=SessionChanged;
        RefreshButtons();
    }
    void SessionChanged(object sender,SessionSwitchEventArgs args) {
        if(closing || !IsHandleCreated)return;
        BeginInvoke((Action)delegate {
            if(args.Reason==SessionSwitchReason.SessionLock || args.Reason==SessionSwitchReason.ConsoleDisconnect || args.Reason==SessionSwitchReason.RemoteDisconnect){
                if(!locked)resumeOnUnlock=startingSaved || (remembered && engine!=null);
                locked=true; ticket=null; password.Clear(); input.Clear(); output.Clear();
                StopAudio();Hide();status.Text="Windows locked. Listening paused.";
            } else if(args.Reason==SessionSwitchReason.SessionUnlock){
                locked=false;RefreshButtons();
                if(resumeOnUnlock || startingSaved)BeginInvoke((Action)(async delegate {await MaintainLogin();}));
                else if(token==null)ShowDraft("Sign in to start listening.");
            }
        });
    }
    void InvalidatePreview(){ awaitingEvent=false; pendingEvent=false; approvalLimit.Stop(); ticket=null; resumeAfterApproval=false; output.Clear(); RefreshButtons(); }
    void RefreshButtons(){
        rememberDevice.Enabled=!busy && !locked && !restoring && token==null && !startingSaved;
        forgetDevice.Enabled=!busy && !locked && !restoring && (token!=null || File.Exists(DevicePath()));
        arm.Enabled=!busy && !locked && !restoring && !startingSaved && engine==null;
        password.Enabled=!busy && !locked && !restoring && !startingSaved && token==null;
        arm.Text=token==null?"Sign in and listen":"Listen in background";
        preview.Enabled=!busy && !locked && engine==null && token!=null && !String.IsNullOrWhiteSpace(input.Text);
        preview.Text=chat.Checked?"Ask or run":quick.Checked && !ai.Checked?"Run or preview":"Preview command";
        quick.Enabled=!ai.Checked && !busy && !locked && engine==null;
        confirm.Visible=ticket!=null || !chat.Checked || autoRoute.Checked;
        confirm.Text=ticket!=null || !chat.Checked?"Confirm plan":"Test Groq";
        confirm.Enabled=!busy && !locked && engine==null && token!=null && (ticket!=null || (chat.Checked && autoRoute.Checked));
        chat.Enabled=!busy && !locked && engine==null;
        memory.Enabled=interrupt.Enabled=chat.Enabled && chat.Checked;
        reviewMemory.Enabled=clearMemory.Enabled=chat.Enabled && token!=null && ticket==null;
        skip.Enabled=speaker!=null;
        autoRoute.Enabled=chat.Enabled && chat.Checked && !memory.Checked;
        stop.Enabled=resumeAfterApproval || engine!=null || speaker!=null || (busy && chat.Checked && token!=null);
        input.ReadOnly=busy || engine!=null;
        ai.Enabled=!chat.Checked && !busy && engine==null;
    }
    void StopAudio(){
        lastScroll=null;
        scheduleTicket=null;previousAgentRun=null;
        wakePlayer.Stop();
        if(awaitingEvent){awaitingEvent=false;ticket=null;}
        waitingForWake=false;captureOpen=false;keyRequested=false;
        approvalLimit.Stop();
        sessionLimit.Stop();
        routines.Cancel();
        generation++;
        deadline.Stop();
        if(streamStop!=null)streamStop.TrySetResult(true);
        if(speaker!=null){replyPlayer.Stop();speaker.SpeakAsyncCancelAll();speaker=null;}
        if(chat.Checked && (engine!=null || busy)) http.CancelPendingRequests();
        var prior=engine; engine=null;
        if(prior!=null){
            try {
                // Close the pipe as well as the venv launcher. Its Python child
                // watches stdin and must release the microphone on parent exit.
                try { prior.StandardInput.Close(); } catch(IOException) {}
                if(!prior.WaitForExit(250)) prior.Kill();
            }
            catch(InvalidOperationException) {}
            finally { prior.Dispose(); }
        }
        tray.Text="Jarvis - microphone off";
    }
    void ShowDraft(string msg){
        StopAudio();
        status.Text=msg;
        Show(); WindowState=FormWindowState.Normal; Activate(); RefreshButtons();
    }
    static bool EndFollowup(string text){
        return Regex.IsMatch(text.Trim(),@"^(?:that['’]?s all|that is all|back to sleep|go to sleep|end chat)[.!?]*\z",RegexOptions.IgnoreCase);
    }
    static bool StopPhrase(string text){
        return Regex.IsMatch(text.Trim(),@"^(?:(?:hey )?jarvis[, ]+)?(?:stop listening|end conversation|goodbye|stop)[.!?]*$",RegexOptions.IgnoreCase);
    }
    static SpeechRecognitionEngine InterruptEngine(){
        var recognizer=new SpeechRecognitionEngine(new System.Globalization.CultureInfo("en-US"));
        try{
            var grammar=new GrammarBuilder();
            grammar.Culture=recognizer.RecognizerInfo.Culture;
            grammar.Append(new Choices("Jarvis stop","Jarvis stop listening","Stop listening","Stop"));
            recognizer.EndSilenceTimeout=TimeSpan.FromMilliseconds(180);
            recognizer.EndSilenceTimeoutAmbiguous=TimeSpan.FromMilliseconds(360);
            recognizer.LoadGrammar(new Grammar(grammar));
            return recognizer;
        }catch{recognizer.Dispose();throw;}
    }
    static void AttachEcho(SpeechRecognitionEngine recognizer,EchoInput input){
        recognizer.SetInputToAudioStream(input,new System.Speech.AudioFormat.SpeechAudioFormatInfo(16000,
            System.Speech.AudioFormat.AudioBitsPerSample.Sixteen,System.Speech.AudioFormat.AudioChannel.Mono));
    }
    public static void CheckEcho(){
        using(var source=new EchoInput())
        using(var recognizer=InterruptEngine()){
            AttachEcho(recognizer,source);
            recognizer.RecognizeAsync(RecognizeMode.Multiple);
            System.Threading.Thread.Sleep(1200);
            source.Dispose();
            recognizer.RecognizeAsyncCancel();
            if(source.BytesRead<8000)throw new IOException("Insufficient echo-cancelled input.");
            Console.WriteLine("Echo-cancelled microphone stream reached the interruption recognizer.");
        }
    }
    bool skipped;
    TaskCompletionSource<bool> streamStop;
    readonly System.Media.SoundPlayer replyPlayer=new System.Media.SoundPlayer();
    void SkipSpeech(){
        if(speaker==null || skipped)return;
        skipped=true;
        if(streamStop!=null)streamStop.TrySetResult(true);
        replyPlayer.Stop();
        speaker.SpeakAsyncCancelAll();
    }
    static async Task Playback(SpeechSynthesizer voice,string text,Func<bool> wasSkipped=null){
        var done=new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        voice.SpeakCompleted+=delegate(object sender,SpeakCompletedEventArgs e){
            done.TrySetResult(!e.Cancelled && e.Error==null);
        };
        voice.SpeakAsync(text);
        if(await Task.WhenAny(done.Task,Task.Delay(90000)).ConfigureAwait(false)!=done.Task ||
           (!done.Task.Result && (wasSkipped==null || !wasSkipped())))
            throw new InvalidOperationException("Playback stopped. Check the Windows audio output.");
    }
    const int EchoGuardMs=180;
    sealed class SpeechClip {
        public string Text;
        public byte[] Audio;
    }
    static async Task PlayQueue(SpeechClip current,Func<Task<SpeechClip>> next,Func<SpeechClip,Task> play,Func<bool> active){
        while(current!=null && active()){
            var pending=next==null?null:next();
            await play(current);
            if(pending==null)return;
            current=await pending;
        }
    }
    static async Task CheckSpeechQueue(){
        foreach(int limit in new[]{1,5}){
            int prepared=1,played=0;
            await PlayQueue(new SpeechClip{Text="1"},
                ()=>Task.FromResult(prepared==5?null:new SpeechClip{Text=(++prepared).ToString()}),
                clip=>{
                    played++;
                    if(clip.Text!=played.ToString() || prepared!=Math.Min(played+1,5))
                        throw new Exception("Speech order or prefetch failed");
                    return Task.FromResult(true);
                },()=>played<limit);
            if(played!=limit)throw new Exception("Speech cancellation failed");
        }
        Console.WriteLine("Five-sentence playback queue and interruption checks passed.");
    }
    async Task<SpeechClip> PrepareClip(string text,SpeechSynthesizer owner){
        if(String.IsNullOrEmpty(text) || skipped || speaker!=owner)return null;
        return new SpeechClip{Text=text,Audio=await Task.Run(()=>NaturalSpeech(text))};
    }
    async Task<SpeechClip> PrepareNext(Func<Task<string>> next,SpeechSynthesizer owner){
        var text=await next();
        return await PrepareClip(text,owner);
    }
    async Task Speak(string text,Func<Task<string>> next=null){
        using(var voice=new SpeechSynthesizer()){
            ConfigureVoice(voice);
            speaker=voice;skipped=false;RefreshButtons();
            SpeechRecognitionEngine listener=null;
            EchoInput echo=null;
            try{
                voice.SetOutputToDefaultAudioDevice();
                var preparing=PrepareClip(text,voice);
                if(interrupt.Checked){
                    try{
                        listener=InterruptEngine();
                        listener.SpeechRecognized+=delegate(object sender,SpeechRecognizedEventArgs e){
                            if(e.Result.Confidence<0.72f || closing || !IsHandleCreated)return;
                            string words=e.Result.Text;
                            BeginInvoke((Action)delegate{
                                if(closing || locked || speaker!=voice || skipped)return;
                                if(words=="Jarvis stop listening" || words=="Stop listening"){InvalidatePreview();Listen();}
                                else if(words=="Jarvis stop" || words=="Stop")SkipSpeech();
                            });
                        };
                        try{
                            echo=await Task.Run(()=>new EchoInput());
                            if(speaker!=voice || skipped || closing || locked)return;
                            AttachEcho(listener,echo);
                        }catch(Exception){
                            if(echo!=null)echo.Dispose();
                            echo=null;
                            if(speaker!=voice || skipped || closing || locked)return;
                            listener.SetInputToDefaultAudioDevice();
                        }
                        listener.RecognizeAsync(RecognizeMode.Multiple);
                        status.Text="Speaking. Say stop to skip or stop listening for standby.";
                        tray.Text=echo==null?"Jarvis - standard interruption mic":"Jarvis - echo cancellation active";
                    }catch(Exception){
                        if(echo!=null)echo.Dispose();
                        if(listener!=null)listener.Dispose();
                        listener=null;
                        status.Text="Voice interruption unavailable. Use Skip or Stop.";
                    }
                }
                var opening=await preparing;
                Func<Task<SpeechClip>> prepare=null;
                if(next!=null)prepare=()=>PrepareNext(next,voice);
                await PlayQueue(opening,prepare,async current=>{
                    if(current.Audio==null){
                        await Playback(voice,current.Text,()=>skipped);
                    }else using(var clip=new MemoryStream(current.Audio,false)){
                        replyPlayer.Stream=clip;
                        await Task.Run(()=>{if(!skipped && speaker==voice)replyPlayer.PlaySync();});
                    }
                },()=>!closing && !locked && !skipped && speaker==voice);
            }finally{
                if(speaker==voice)speaker=null;
                if(echo!=null)echo.Dispose();
                if(listener!=null)listener.Dispose();
                if(!closing){tray.Text="Jarvis - microphone off";RefreshButtons();}
            }
        }
    }
    async Task<bool> Answer(Process child,List<object> history){
        deadline.Stop();
        var question=input.Text;
        if(StopPhrase(question)){Resume(child,true);return true;}
        tray.Text="Jarvis - microphone off";
        status.Text=autoRoute.Checked?"Choosing a provider. Microphone off.":"Thinking locally with Qwen. Microphone off.";
        RefreshButtons();
        var reply=await Call("desktop/chat?stream=2",new{question=question,history=memory.Checked?null:history,auto=autoRoute.Checked,memory=memory.Checked});
        if(closing || locked || child!=engine)return false;
        output.Text=reply.answer;
        if(!reply.interrupted)history.Add(new{question=question,answer=reply.answer});
        if(history.Count>3)history.RemoveAt(0);
        await Task.Delay(EchoGuardMs);
        if(closing || locked || child!=engine)return false;
        Resume(child,false);
        return true;
    }
    void Resume(Process child,bool wake){
        deadline.Stop();
        child.StandardInput.NewLine="\n";
        if(wake){lastScroll=null;scheduleTicket=null;previousAgentRun=null;}
        child.StandardInput.WriteLine(wake?"wake":(awaitingEvent||scheduleTicket!=null)?"approval":"next");
        child.StandardInput.Flush();
        deadline.Interval=30000;deadline.Start();
    }
    void RecoverVoice(string message,bool restart=false){
        if(awaitingEvent){awaitingEvent=false;ticket=null;}
        if(closing || locked)return;
        if(!chat.Checked || token==null || (!remembered && session.Elapsed.TotalHours>=1) || (engine==null && !restart)){
            ShowDraft(message);return;
        }
        ticket=null;resumeAfterApproval=false;
        status.Text=message;
        tray.ShowBalloonTip(3500,"Jarvis",message+" Listening for a new request.",ToolTipIcon.Info);
        if(engine!=null){
            scheduleTicket=null;previousAgentRun=null;
            try{Resume(engine,false);return;}
            catch(IOException){}
            catch(InvalidOperationException){}
        }
        Listen(true);
    }
    async void Listen(bool wakeOnReady=false){
        StopAudio();
        if(locked || closing)return;
        if(!remembered && session.Elapsed.TotalHours>=1){ShowDraft("One hour completed. Listening paused.");return;}
        sessionLimit.Interval=Math.Max(1,3600000-(int)session.ElapsedMilliseconds);
        if(!remembered)sessionLimit.Start();
        Process child=null;
        CaptionTurn captions=null;
        PreparedRoute prepared=null;
        try {
            var history=new List<object>();
            int turns=0;
            if(wakeAudio==null)wakeAudio=Task.Run((Func<byte[]>)RenderWakeReply);
            Hide();
            child=engine=StartSpeech(false,chat.Checked);
            deadline.Interval=60000; deadline.Start();
            status.Text="Loading Faster-Whisper Small locally. Wait for the tray notification.";
            RefreshButtons();
            while(child==engine){
                var line=await child.StandardOutput.ReadLineAsync();
                if(closing || engine!=child || locked)return;
                if(line==null){ShowDraft("Speech process stopped. Check the speech setup.");return;}
                var evt=json.Deserialize<Event>(line);
                if(evt.state=="pcm"){
                    if(captureOpen && !awaitingEvent && scheduleTicket==null){
                        if(captions==null){
                            CaptionTurn turn=null;
                            turn=new CaptionTurn(delegate(string words){
                                if(closing || !IsHandleCreated || String.IsNullOrWhiteSpace(words))return;
                                BeginInvoke((Action)delegate{
                                    if(closing || locked || child!=engine || captions!=turn || !captureOpen)return;
                                    prepared=new PreparedRoute(words);
                                    status.Text="Live: "+(words.Length>110?"..."+words.Substring(words.Length-107):words);
                                });
                            });
                            captions=turn;
                        }
                        captions.Push(Convert.FromBase64String(evt.text));
                    }
                    continue;
                }
                if(captions!=null){captions.Finish();captions=null;}
                if(evt.state!="processing" && evt.state!="draft")prepared=null;
                captureOpen=evt.state=="listening";
                waitingForWake=evt.state=="ready" || evt.state=="wake_probe";
                if(!captureOpen && tray.Icon!=SystemIcons.Information)tray.Icon=SystemIcons.Information;
                switch(evt.state){
                    case "ready":
                        visibleVideos=new string[0];
                        lastScroll=null;
                        turns=0;history.Clear();
                        deadline.Stop(); deadline.Interval=remembered?3630000:3600000; deadline.Start();
                        tray.Text=wakeKeyRegistered?"Jarvis - say Hey Jarvis or press F8":"Jarvis - listening for Hey Jarvis";
                        Hide();
                        if(wakeOnReady){wakeOnReady=false;keyRequested=true;SendWakeKey(child);}
                        break;
                    case "wake_probe":
                        child.StandardInput.NewLine="\n";
                        child.StandardInput.WriteLine(detector.Match(evt.text)?"match":"miss");
                        child.StandardInput.Flush();
                        break;
                    case "wake_ack":
                        deadline.Stop();deadline.Interval=8000;deadline.Start();
                        await PlayWakeReply(child);
                        if(engine!=child || locked || closing)return;
                        break;
                    case "listening":
                        deadline.Stop(); deadline.Interval=(awaitingEvent||scheduleTicket!=null)?20000:turns>0?140000:38000; deadline.Start();
                        tray.Text="Jarvis - speak a command";
                        if(keyRequested){
                            keyRequested=false;
                            tray.Icon=SystemIcons.Application;
                        }
                        status.Text=scheduleTicket!=null?"Say confirm schedule within 15 seconds, or cancel.":awaitingEvent?"Say confirm calendar within 15 seconds, or cancel.":turns>0?"Listening for two minutes. Say that's all to end the conversation.":"Listening. Speak now.";
                        break;
                    case "processing":
                        deadline.Stop(); deadline.Interval=30000; deadline.Start();
                        tray.Text="Jarvis - microphone off";
                        status.Text="Transcribing locally with Faster-Whisper Small...";
                        break;
                    case "review":
                    case "draft":
                        if(awaitingEvent){
                            awaitingEvent=false;
                            deadline.Stop();
                            if(evt.state=="draft" && ticket!=null && CalendarApproval(evt.text)){
                                await Work("calendar-confirm");
                                if(engine!=child)return;
                            }else{
                                InvalidatePreview();
                                if(StopPhrase(evt.text??"")){Resume(child,true);break;}
                                RecoverVoice("Calendar unchanged.");
                            }
                            break;
                        }
                        if(chat.Checked && evt.state=="review"){
                            turns++;
                            RecoverVoice("Uncertain speech. No action taken.");break;
                        }
                        input.Text=evt.text;
                        if(chat.Checked && evt.state=="draft"){
                            if(StopPhrase(input.Text)){Resume(child,true);break;}
                            if(EndFollowup(input.Text)){Resume(child,true);break;}
                            turns++;
                            if(scheduleTicket==null && (routines.Handles(input.Text) || FinanceRequest(input.Text))){
                                deadline.Stop();prepared=null;previousAgentRun=null;lastScroll=null;visibleVideos=new string[0];
                                await Work("handsfree");
                                if(engine!=child)return;
                                break;
                            }
                            if(scheduleTicket==null){
                                string scroll=ScrollCommand(RequestText(input.Text),lastScroll);
                                if(scroll!=null)input.Text=scroll;
                            }
                            lastScroll=null;
                            if(scheduleTicket==null && DateTime.UtcNow<videosUntil)input.Text=ScreenFollowup(input.Text,visibleVideos);
                            if(!ScreenRequest(RequestText(input.Text)))visibleVideos=new string[0];
                            var route=PreparedRoute.Final(prepared,input.Text);
                            prepared=null;
                            if(scheduleTicket!=null || route.Agent){
                                await VoiceAgentCommand(child,input.Text);
                                if(engine!=child)return;
                                break;
                            }
                            var local=VisionControl(route.Command)!=null?null:daily.Reply(input.Text,DateTime.UtcNow);
                            if(local!=null){
                                previousAgentRun=null;
                                deadline.Stop();
                                try{await DailyReply(local);}
                                catch(Exception){
                                    if(engine==child && !locked && !closing)RecoverVoice("Check the displayed result. Speech playback failed.");
                                    break;
                                }
                                if(engine!=child || locked || closing)return;
                                Resume(child,false);break;
                            }
                            if(route.Desktop){
                                previousAgentRun=null;
                                deadline.Stop();
                                await Work("handsfree",route);
                                if(engine!=child)return;
                                break;
                            }
                            try{
                                if(await VoiceAgentCommand(child,input.Text,true)){
                                    if(engine!=child)return;
                                    break;
                                }
                                if(await Answer(child,history))break;
                            }catch(Exception){
                                if(child==engine && !locked && !closing)RecoverVoice(token==null?"Sign in again.":"Reply unavailable.");
                                break;
                            }
                            return;
                        }
                        if(!chat.Checked && evt.state=="draft" && !ai.Checked){
                            ShowDraft("Microphone off. Checking command.");
                            if(!StopPhrase(input.Text))await Work("voice");
                            else status.Text="Stopped. Microphone off.";
                            return;
                        }
                        ShowDraft(evt.state=="review"?"Uncertain transcript. Check the wording before previewing.":"Microphone off. Review the transcript and preview the plan.");
                        return;
                    case "idle":
                        if(awaitingEvent){InvalidatePreview();status.Text="No confirmation. Calendar unchanged.";}
                        Resume(child,true);break;
                    case "model_error":ShowDraft("Model unavailable. Run jarvis.ps1 -Setup.");return;
                    case "unclear":
                        if(chat.Checked){turns++;RecoverVoice("I didn't catch that.");break;}
                        ShowDraft("No clear command. Try again or type the request.");return;
                    case "timeout":
                        if(remembered && token!=null && session.Elapsed.TotalMinutes>=59){session.Restart();Listen();return;}
                        ShowDraft("Listening timed out. Click Listen to rearm.");return;
                    default:ShowDraft("Speech input failed. Check microphone access and device selection.");return;
                }
            }
        }catch(Exception){if(!closing && engine==child)ShowDraft(chat.Checked?"Conversation stopped. Check the Jarvis API, Ollama, microphone and speakers.":"Speech stopped. Check jarvis.ps1 -Check and microphone permissions.");}
        finally{if(captions!=null)captions.Finish();}
    }
    sealed class UnrecognizedCommand:InvalidOperationException{
        public UnrecognizedCommand():base("I couldn't match that command. Try describing the action and target."){}
    }
    readonly Timer reminderPoll=new Timer{Interval=5000};
    readonly Queue<string> announcements=new Queue<string>();
    bool refreshingCalendar;
    DateTime nextProactive;
    async Task Proactive(){
        if(closing || locked || token==null || announcements.Count>=10)return;
        nextProactive=DateTime.UtcNow.AddMinutes(1);
        string current=token;
        try{
            var item=await Call("desktop/proactive",new{});
            if(closing || locked || current!=token)return;
            if(item.status=="calendar_unavailable")hint.Text="Calendar sync unavailable. Check the Calendar connection.";
            if(item.status=="linked_unavailable")hint.Text="Some reminders could not sync. Check CalendarWrite.";
            if(String.IsNullOrWhiteSpace(item.answer))return;
            hint.Text=item.answer;
            tray.ShowBalloonTip(15000,"Jarvis heads-up",item.answer.Length>240?item.answer.Substring(0,237)+"...":item.answer,ToolTipIcon.Info);
            announcements.Enqueue(item.answer);
        }catch(Exception){
            if(!closing && !locked)hint.Text="Proactive alerts unavailable. Will retry in a minute.";
        }
    }
    bool polling,waitingForWake;
    static string ReminderSpeech(string title){return "Reminder. "+title;}
    bool CanAnnounce(){
        return !closing && !locked && !busy && !restoring && speaker==null && ticket==null &&
            (engine==null || waitingForWake);
    }
    async Task AnnounceReminder(string text){
        // Release the wake microphone before reading user-supplied task text.
        bool rearm=engine!=null;
        if(rearm)StopAudio();
        int original=generation;
        string previous=status.Text;
        busy=true;
        RefreshButtons();
        try{
            status.Text="Speaking reminder.";
            await Speak(ReminderSpeech(text));
            await Task.Delay(450);
        }catch(Exception){
            if(!closing && !locked && generation==original)
                hint.Text="Reminder audio unavailable. "+text;
        }finally{
            busy=false;
            if(!closing){
                if(!locked && original==generation){
                    status.Text=previous;
                    if(rearm && token!=null)Listen();
                }
                RefreshButtons();
            }
        }
    }
    async Task PollReminders(){
        if(polling || closing || locked || token==null || announcements.Count>=10)return;
        polling=true;
        string sessionToken=token;
        try{
            var item=await Call("desktop/reminders",new{ack=0});
            if(closing || locked || token!=sessionToken || item.number<=0)return;
            string title="Jarvis reminder "+item.number;
            hint.Text=title+": "+item.answer;
            System.Media.SystemSounds.Exclamation.Play();
            tray.ShowBalloonTip(15000,title,item.answer,ToolTipIcon.Info);
            daily.ScheduledAlert();
            announcements.Enqueue(item.answer);
            await Call("desktop/reminders",new{ack=item.number});
        }catch(Exception){
            if(!closing && token==null)RefreshButtons();
            if(!closing)hint.Text=token==null?"Sign in again for reminders.":"Reminder check failed. Retrying automatically.";
        }finally{polling=false;}
    }
    static string NewSpeech(string prefix,string complete){
        if(String.IsNullOrWhiteSpace(complete) || !complete.StartsWith(prefix,StringComparison.Ordinal))
            throw new InvalidOperationException("Reply interrupted. Please ask again.");
        return complete.Substring(prefix.Length).TrimStart();
    }
    async Task<Reply> SpokenReply(HttpResponseMessage res,int original){
        var request=input.Text;
        using(var reader=new StreamReader(await res.Content.ReadAsStreamAsync(),Encoding.UTF8)){
            var timeout=Task.Delay(60000);
            var stop=new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            string prefix="";
            Reply reply=null;
            int count=0;
            Func<Task<string>> next=async delegate {
                if(reply!=null)return null;
                if(++count>65)throw new InvalidDataException("Too many speech events.");
                var read=reader.ReadLineAsync();
                var ready=await Task.WhenAny(read,timeout,stop.Task);
                if(stop.Task.IsCompleted)return null;
                if(ready!=read)throw new TimeoutException();
                var line=await read;
                if(closing || locked || generation!=original)throw new OperationCanceledException();
                if(String.IsNullOrEmpty(line))throw new InvalidDataException("Incomplete reply.");
                var frame=json.Deserialize<Reply>(line);
                var complete=frame.prefix??frame.answer;
                var part=NewSpeech(prefix,complete);
                if(frame.prefix==null)reply=frame;
                else if(part.Length==0)throw new InvalidDataException("Duplicate speech event.");
                output.Text=prefix=complete;
                return part.Length==0?null:part;
            };
            var opening=await next();
            // A streamed first sentence can be a verbatim copy of the request.
            // Skip it without discarding a real answer that follows.
            if(EchoedRequest(request,opening)){
                while(reply==null && EchoedRequest(request,opening))opening=await next();
                if(String.IsNullOrWhiteSpace(opening) || EchoedRequest(request,opening)){
                    const string clarify="I missed that. Could you rephrase it?";
                    await Speak(clarify);
                    return new Reply{answer=clarify,interrupted=true};
                }
            }
            status.Text="Speaking.";
            streamStop=stop;
            try{await Speak(opening,next);}
            finally{if(streamStop==stop)streamStop=null;}
            if(closing || locked || generation!=original)throw new OperationCanceledException();
            // Disposing the HTTP response cancels the unread stream on interruption.
            if(stop.Task.IsCompleted)return new Reply{answer=prefix,interrupted=true};
            while(reply==null)await next();
            return reply;
        }
    }
    async Task<Reply> Call(string path,object body,HttpMethod method=null){
        string sentToken=token;
        bool stream=path=="desktop/chat?stream=2";
        int original=generation;
        using(var req=new HttpRequestMessage(method??(body==null?HttpMethod.Get:HttpMethod.Post),path)){
            if(body!=null)req.Content=new StringContent(json.Serialize(body),Encoding.UTF8,"application/json");
            if(token!=null)req.Headers.Authorization=new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer",token);
            using(var res=await http.SendAsync(req,stream?HttpCompletionOption.ResponseHeadersRead:HttpCompletionOption.ResponseContentRead)){
                if((int)res.StatusCode==401){
                    if(!closing && sentToken==token){
                        token=null;
                        if(remembered && !restoring){
                            startingSaved=true;resumeOnUnlock=engine!=null;
                            StopAudio();renewAt=DateTime.MinValue;
                        }
                    }
                    throw new InvalidOperationException("Sign in with your AgentOS operator password.");}
                if(path=="desktop/preview" && (int)res.StatusCode==400)throw new UnrecognizedCommand();
                if(path=="desktop/plan" && (int)res.StatusCode==422)throw new InvalidOperationException("I couldn't identify a supported action. Please clarify what to open, search or create.");
                if(!res.IsSuccessStatusCode)throw new InvalidOperationException("API returned "+(int)res.StatusCode+". Check the request and audit history before retrying.");
                if(stream)return await SpokenReply(res,original);
                return json.Deserialize<Reply>(await res.Content.ReadAsStringAsync());
            }
        }
    }
    async Task Work(string mode,PreparedRoute route=null){
        string localReply;
        bool calendarVoice=mode=="calendar-confirm";
        if(restoring && engine!=null && mode=="handsfree"){
            RecoverVoice("Renewing sign-in. Please repeat your request.");
            return;
        }
        if(busy || locked || restoring || (engine!=null && mode!="handsfree" && !calendarVoice))return;
        if(calendarVoice && (!pendingEvent || ticket==null))return;
        bool voiceApproval=mode=="confirm" && resumeAfterApproval;
        int original=generation;
        busy=true;RefreshButtons();
        try{
            string savedPlan=null;
            if(chat.Checked && scheduleTicket==null && (mode=="preview" || mode=="handsfree") && routines.Handles(input.Text)){
                InvalidatePreview();
                string replyText=routines.Resolve(input.Text,out savedPlan);
                if(replyText!=null){
                    await DailyReply(replyText);
                    if(original!=generation || locked || closing)return;
                    status.Text="Routine settings";
                    if(mode=="handsfree")Resume(engine,false);
                    return;
                }
            }
            if(mode=="listen"){
                if(token==null){
                    bool save=rememberDevice.Checked;
                    var login=Call(save?"desktop/enroll":"auth/login",new {password=password.Text});
                    password.Clear();
                    var response=await login;
                    if(save)AcceptDevice(response);
                    else {
                        File.Delete(DevicePath());
                        token=response.token;
                    }
                }
                if(!remembered && !(await Call("dashboard",null)).desktop) throw new InvalidOperationException("Restart the native API with -Jarvis.");
                if(original!=generation || locked || closing)return;
                input.Clear(); InvalidatePreview(); session.Restart(); Listen();
            }else if(mode=="reviewMemory" || mode=="clearMemory"){
                bool clear=mode=="clearMemory";
                var saved=await Call("desktop/memory",null,clear?HttpMethod.Delete:HttpMethod.Get);
                if(locked||closing||generation!=original)return;
                output.Clear();
                if(clear){input.Clear();status.Text="Saved memory cleared. Uncheck Remember to stop saving.";}
                else{
                    var summary=new StringBuilder();
                    foreach(var fact in saved.profile??new string[0])summary.AppendLine("Profile: "+fact);
                    for(int i=saved.history.Length-1;i>=0;i--){
                        var turn=saved.history[i];
                        summary.AppendLine().AppendLine("You: "+turn.question).AppendLine("Jarvis: "+turn.answer);
                    }
                    output.Text=summary.ToString();
                    status.Text=saved.history.Length+" exchanges, newest first. Clear removes history and profile.";
                }
            }else if(chat.Checked && mode=="check" && autoRoute.Checked){
                status.Text="Testing Groq with a sample question. No conversation history.";
                output.Clear();
                var test=await Call("desktop/chat",new{question="Compare squares and triangles in one sentence.",auto=true});
                if(locked||closing||generation!=original)return;
                output.Text=test.provider+" ("+test.reason+")"+Environment.NewLine+test.answer;
                status.Text=test.provider=="Groq"?"Groq answered the test question.":"Qwen answered instead. See the reason below.";
            }else if(savedPlan==null && chat.Checked && mode=="preview" && !FinanceRequest(input.Text) && VisionControl(RequestText(input.Text))==null && (scheduleTicket!=null || AgentRequest(input.Text))){
                InvalidatePreview();
                await AgentCommand(input.Text,null);
            }else if(savedPlan==null && chat.Checked && mode=="preview" && VisionControl(RequestText(input.Text))==null && (localReply=daily.Reply(input.Text,DateTime.UtcNow))!=null){
                InvalidatePreview();
                await DailyReply(localReply);
                if(original==generation)status.Text="Finished.";
            }else if(savedPlan==null && chat.Checked && mode=="preview" && !DesktopRequest(input.Text)){
                InvalidatePreview();
                if(await AgentCommand(input.Text,null,true))return;
                status.Text=autoRoute.Checked?"Choosing a provider.":"Thinking locally with Qwen.";
                var reply=await Call("desktop/chat?stream=2",new{question=input.Text,auto=autoRoute.Checked,memory=memory.Checked});
                if(locked||closing||generation!=original)return;
                output.Text=reply.answer;
                status.Text="Finished. Choose Listen to begin a conversation.";
            }else if(mode=="preview" || mode=="voice" || mode=="handsfree"){
                InvalidatePreview();status.Text="Preparing a local preview...";
                string command=savedPlan!=null?savedPlan:chat.Checked?(route!=null && route.Text==input.Text?route.Command:RequestText(input.Text)):input.Text;
                string reminderAfter=savedPlan==null?null:SplitDailyReminder(ref command);
                int focusMinutes=SplitFocus(ref command);
                var routine=WorkRoutine(command)?WorkProfile.Load(command):null;
                if(routine!=null)command=routine.Command();
                bool calendarRequest=CalendarCommand(command);
                bool planned=!FinanceRequest(command) && focusMinutes==0 && ai.Checked && routine==null && !calendarRequest && !ScreenRequest(command);
                Reply proposal=null;
                if(!planned){
                    try{proposal=await Call("desktop/preview",new{command=command,plan=true});}
                    catch(UnrecognizedCommand){
                        if(FinanceRequest(command) || savedPlan!=null || focusMinutes>0 || !chat.Checked || (mode=="handsfree" && !NeedsPlan(command)) || routine!=null || calendarRequest || ScreenRequest(command) || YouTubeHome(command)!=null)throw;
                        planned=true;
                    }
                }
                if(locked||closing||original!=generation)return;
                if(planned){
                    status.Text="Preparing a local plan for review.";
                    proposal=await Call("desktop/plan",new{command=input.Text});
                }
                if(locked||closing||original!=generation)return;
                if(!String.IsNullOrWhiteSpace(proposal.answer) && proposal.steps==null){
                    output.Text=proposal.answer;
                    status.Text="No action taken.";
                    if(chat.Checked)await DailyReply(proposal.answer);
                    if(original==generation && mode=="handsfree")RecoverVoice("No action taken. Please rephrase.");
                    return;
                }
                if(routine!=null && !routine.Matches(proposal.steps))throw new InvalidOperationException("Unexpected work routine. Nothing launched.");
                var text=new StringBuilder();int i=0;
                foreach(var step in proposal.steps){
                    if(step.operation=="vision" || step.operation=="screen" || step.operation=="task" || step.operation=="system" || step.operation=="music"){
                        text.AppendLine((++i)+". "+step.operation+" "+step.control+" "+step.text+(step.minutes>0?" for "+step.minutes+" minutes":"")+(step.recurrence==null?"":" "+step.recurrence)+(step.due==null?"":" at "+step.due+" (Calendar if connected)"));
                        continue;
                    }
                    if(step.operation=="calculate"){
                        text.AppendLine((++i)+". "+(step.app=="Calculator"?"Open Calculator. ":"")+step.text);
                        continue;
                    }
                    if(step.operation=="media"){
                        text.AppendLine((++i)+". Windows media: "+step.control);
                        continue;
                    }
                    string action=step.pick>0?"Open YouTube result "+step.pick+" in":(step.operation??"Open");
                    text.AppendLine((++i)+". "+action+" "+(step.path??step.app)+" "+step.url);
                    if(step.channel!=null)text.AppendLine("Channel: "+step.channel+(step.topic==null?"":" / "+step.topic));
                    if(step.to!=null)text.AppendLine("To: "+step.to);
                    if(step.text!=null)text.AppendLine("Text: "+step.text);
                }
                output.Text=text.ToString();ticket=proposal.ticket;
                pendingVision=proposal.steps.Length==1 && proposal.steps[0].operation=="vision";
                pendingScreen=proposal.steps.Length==1 && proposal.steps[0].operation=="screen";
                pendingCalculation=proposal.steps.Length==1 && proposal.steps[0].operation=="calculate";
                pendingTask=proposal.steps.Length==1 && proposal.steps[0].operation=="task";
                pendingRoutine=routine;
                batchCount=!planned && routine==null && SafeBatch(proposal)?proposal.steps.Length:0;
                if((savedPlan!=null || focusMinutes>0) && batchCount==0){
                    InvalidatePreview();
                    throw new InvalidOperationException("Use two or more distinct supported apps before the focus timer.");
                }
                batchReminder=reminderAfter;
                if(batchReminder!=null)output.AppendText(batchReminder+".");
                batchFocus=focusMinutes;
                batchTasks=batchCount>0 && proposal.steps[batchCount-1].operation=="task";
                if(batchFocus>0)output.AppendText("Start a "+batchFocus+" minute focus timer after successful steps.");
                pendingEvent=proposal.steps.Length==1 && proposal.steps[0].operation=="calendar";
                if(pendingEvent){
                    output.Text=proposal.steps[0].text;
                    if(mode=="handsfree"){
                        awaitingEvent=true;
                        await Speak(output.Text+" Say confirm calendar to proceed, or cancel.");
                        await Task.Delay(450);
                        if(original!=generation || closing || locked)return;
                        if(skipped || !awaitingEvent){InvalidatePreview();RecoverVoice("Calendar unchanged.");return;}
                        Resume(engine,false);
                    }else status.Text="Review the Calendar change and confirm within 60 seconds.";
                    return;
                }
                if(pendingRoutine!=null)output.AppendText("Read pending tasks and start a "+pendingRoutine.Minutes+"-minute focus timer if none is running.");
                bool fast=quick.Checked && !ai.Checked && (routine!=null || batchCount>0 || QuickLaunch(proposal.steps));
                if(!fast){
                    status.Text="Review ALL steps. Confirm within 60 seconds or edit to discard.";
                    if(mode=="handsfree"){
                        resumeAfterApproval=true;
                        ShowDraft("Confirm within 60 seconds or let it expire. Listening resumes afterward.");
                        approvalLimit.Start();
                    }
                    return;
                }
                status.Text="Launching. Microphone off.";
            }
            if(ticket!=null && mode!="listen"){
                bool restart=resumeAfterApproval;
                approvalLimit.Stop();
                resumeAfterApproval=false;
                string once=ticket;ticket=null;
                bool restore=(pendingVision || pendingScreen) && Visible;
                Reply result;
                try{
                    if(restore){Hide();await Task.Delay(220);}
                    if(locked||closing||original!=generation)return;
                    result=await Call("desktop/confirm",new{ticket=once});
                }finally{if(restore && !locked && !closing && original==generation)Show();}
                if(locked||closing||original!=generation)return;
                var text=new StringBuilder();int i=0;
                foreach(var step in result.results)text.AppendLine((++i)+". "+step.status+" "+step.output);
                output.Text=text.ToString();
                status.Text=result.status=="stopped"?"Stopped. Later steps skipped. Check earlier changes.":"Finished. Click Listen to rearm.";
                if(batchCount>0){
                    int completed=0;
                    foreach(var item in result.results){if(item.status!="completed")break;completed++;}
                    bool done=result.status!="stopped" && completed==batchCount;
                    string summary=done?"Sent "+(batchCount-(batchTasks?1:0))+" launch requests.":"Stopped at step "+(completed+1)+". Check the earlier steps.";
                    if(done && batchTasks)summary+=" "+result.results[batchCount-1].output;
                    if(done && batchReminder!=null)summary+=" "+daily.Reply(batchReminder,DateTime.UtcNow);
                    if(done && batchFocus>0)summary+=" "+daily.Reply("Start a "+batchFocus+" minute focus timer",DateTime.UtcNow);
                    if(chat.Checked)await ReadAgentText(summary);
                    if(locked||closing||original!=generation)return;
                    output.Text=text.ToString()+summary;
                    if(mode=="handsfree")Resume(engine,false);
                    else if(restart)Listen();
                    return;
                }
                if(pendingVision && result.results.Length==1){
                    string answer=result.results[0].output;
                    if(chat.Checked){
                        await ReadAgentText(answer.Length>1200?answer.Substring(0,1200)+" More text is available in Jarvis.":answer);
                        if(locked||closing||original!=generation)return;
                    }
                    output.Text=answer;
                    status.Text="Local screen request finished.";
                    if(mode=="handsfree")Resume(engine,false);
                    else if(restart)Listen();
                    return;
                }
                if(pendingEvent){
                    pendingEvent=false;
                    output.Text=result.results[0].output;
                    if(chat.Checked)await DailyReply(output.Text);
                    if(original!=generation || closing || locked)return;
                    status.Text="Calendar request finished.";
                    if(calendarVoice)Resume(engine,false);
                    return;
                }
                if(mode=="handsfree" && pendingScreen && result.status!="stopped" && result.results.Length==1 &&
                    result.results[0].status=="completed"){
                    lastScroll=ScrollCommand(RequestText(input.Text),null);
                }
                if(pendingScreen && result.status!="stopped")visibleVideos=new string[0];
                if(pendingScreen && result.status!="stopped" && result.results.Length==1 &&
                    result.results[0].output.StartsWith("YouTube results. ",StringComparison.Ordinal)){
                    visibleVideos=result.results[0].output.Split('\n');
                    if(visibleVideos[0].StartsWith("YouTube results. Verified",StringComparison.Ordinal))
                        result.results[0].output=visibleVideos[0].Substring("YouTube results. ".Length);
                    visibleVideos[0]="";
                    videosUntil=DateTime.UtcNow.AddMinutes(2);
                }
                if(pendingScreen && chat.Checked && result.results.Length==1 &&
                    (result.status=="stopped" || result.results[0].output.StartsWith("Verified",StringComparison.Ordinal) || result.results[0].output.StartsWith("In ",StringComparison.Ordinal) ||
                    result.results[0].output.StartsWith("The active application",StringComparison.Ordinal))){
                    await Speak(result.results[0].output);
                    await Task.Delay(EchoGuardMs);
                    if(locked||closing||original!=generation)return;
                }
                if(result.status!="stopped"){
                    if((pendingRoutine!=null && result.results.Length==pendingRoutine.Tabs.Length+2) || (chat.Checked && result.results.Length==1 && (pendingTask || (pendingCalculation && (result.results[0].output??"").StartsWith("The answer is ",StringComparison.Ordinal))))){
                        string spoken=result.results[result.results.Length-1].output;
                        if(pendingRoutine!=null){
                            spoken+=" "+daily.Reply("Start a "+pendingRoutine.Minutes+" minute focus timer",DateTime.UtcNow);
                        }
                        output.Text=spoken;
                        if(pendingTask && spoken.Length>260)await ReadAgentText(spoken);else await Speak(spoken);
                        await Task.Delay(EchoGuardMs);
                        if(locked||closing||original!=generation)return;
                    }
                    if(mode=="handsfree"){Resume(engine,false);return;}
                    if(restart)Listen();
                }else if(mode=="handsfree" || restart)RecoverVoice("Command stopped. Check the result before retrying.",restart);
            }
        }catch(Exception e){
            if(original==generation && !closing && !locked){
                string message=e is InvalidOperationException?e.Message:"Request interrupted. Check the result before retrying.";
                if(mode=="handsfree" || voiceApproval || calendarVoice)RecoverVoice(message,voiceApproval);
                else ShowDraft(message);
            }
        }
        finally{busy=false;if(!closing)RefreshButtons();}
    }
    protected override void OnFormClosed(FormClosedEventArgs args){
        closing=true;
        countdown.Dispose();
        SystemEvents.SessionSwitch-=SessionChanged;
        renewalClock.Dispose();deviceHttp.Dispose();reminderPoll.Dispose();StopAudio();deadline.Dispose();approvalLimit.Dispose();sessionLimit.Dispose();tray.Visible=false;tray.Dispose();
        if(token!=null && !remembered){
            try{http.DefaultRequestHeaders.Authorization=new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer",token);
                http.PostAsync("auth/logout",new StringContent("{}")).Wait(2000);}catch(Exception){}
        }
        detector.Dispose();wakePlayer.Dispose();replyPlayer.Dispose();
        if(neural!=null)try{neural.StandardInput.Close();}catch(Exception){}
        http.Dispose();
        base.OnFormClosed(args);
    }
    public static void RunAssistant(){
        Application.EnableVisualStyles();
        Application.Run(new JarvisWindow());
    }
}
