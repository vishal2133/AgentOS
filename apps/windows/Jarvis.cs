using System;
using System.IO;
using System.Drawing;
using System.Text;
using System.Net.Http;
using System.Threading.Tasks;
using System.Windows.Forms;
using System.Speech.Recognition;
using System.Speech.Synthesis;
using System.Web.Script.Serialization;
using Microsoft.Win32;

// Interactive Windows companion. Only Go can turn a reviewed ticket into actions.
public sealed class JarvisWindow : Form {
    const string Wake = "Hey Jarvis";
    readonly NotifyIcon tray = new NotifyIcon();
    readonly TextBox input = new TextBox(), output = new TextBox(), password = new TextBox();
    readonly Button preview = new Button(), confirm = new Button(), arm = new Button();
    readonly CheckBox ai = new CheckBox();
    readonly Label status = new Label();
    readonly Timer deadline = new Timer();
    readonly HttpClient http = new HttpClient(new HttpClientHandler { UseProxy=false, AllowAutoRedirect=false });
    readonly JavaScriptSerializer json = new JavaScriptSerializer();
    SpeechRecognitionEngine engine;
    string ticket, token;
    bool busy, closing, locked;
    public class Reply {
        public string token, ticket, status;
        public Step[] steps;
        public Result[] results;
        public bool desktop;
    }
    public class Step { public string app, url, operation, path, to, text; }
    public class Result { public string status, output; }

    static SpeechRecognitionEngine Recognizer(bool dictating) {
        var e = new SpeechRecognitionEngine(new System.Globalization.CultureInfo("en-US"));
        if (dictating) e.LoadGrammar(new DictationGrammar());
        else e.LoadGrammar(new Grammar(new GrammarBuilder(Wake) { Culture=e.RecognizerInfo.Culture }));
        e.BabbleTimeout=TimeSpan.FromSeconds(5);
        e.InitialSilenceTimeout=TimeSpan.FromSeconds(dictating ? 8 : 20);
        e.EndSilenceTimeout=TimeSpan.FromMilliseconds(900);
        return e;
    }
    static bool Matches(string text,float score) {
        return score>=0.78f && String.Equals(Wake,text,StringComparison.OrdinalIgnoreCase);
    }
    public static void Check() {
        using(var stream=new MemoryStream())
        using(var speaker=new SpeechSynthesizer())
        using(var wake=Recognizer(false))
        using(var dictation=Recognizer(true)) {
            speaker.SetOutputToWaveStream(stream);
            speaker.Speak(Wake);
            speaker.SetOutputToNull();
            stream.Position=0;
            wake.SetInputToWaveStream(stream);
            var r=wake.Recognize(TimeSpan.FromSeconds(3));
            if(r==null || !Matches(r.Text,r.Confidence) || Matches("hello",1) || Matches(Wake,0.2f))
                throw new Exception("Synthetic wake recognition failed");
            Console.WriteLine("Offline wake recognition passed. Dictation grammar loaded. No microphone used.");
        }
    }
    static T Place<T>(Form form,T control,string label,int x,int y,int width,int height) where T:Control {
        control.Text=label;
        control.SetBounds(x,y,width,height);
        form.Controls.Add(control);
        return control;
    }
    JarvisWindow() {
        Text="Jarvis | AgentOS";
        Font=new Font("Segoe UI",10);
        ClientSize=new Size(570,535);
        FormBorderStyle=FormBorderStyle.FixedSingle;
        MaximizeBox=false;
        StartPosition=FormStartPosition.CenterScreen;
        Place(this,status,"Enter your local operator password to enable the listener.",18,15,534,48);
        password.UseSystemPasswordChar=true;
        Place(this,password,"",18,67,312,30);
        Place(this,arm,"Sign in and listen",342,64,210,34);
        Place(this,ai,"Plan with local Qwen",18,110,530,27);
        input.Multiline=true; input.MaxLength=1000; input.ScrollBars=ScrollBars.Vertical;
        Place(this,input,"",18,146,534,75);
        Place(this,preview,"Preview command",18,232,250,36);
        Place(this,confirm,"Confirm plan",302,232,250,36);
        output.Multiline=true; output.ReadOnly=true; output.ScrollBars=ScrollBars.Vertical;
        Place(this,output,"",18,280,534,205);
        Place(this,new Label(),"One command per wake. Close this window to quit.",18,498,535,27);
        http.BaseAddress=new Uri("http://127.0.0.1:18080/v1/");
        http.Timeout=TimeSpan.FromSeconds(65);
        tray.Icon=SystemIcons.Information;
        tray.Text="Jarvis - microphone off";
        tray.ContextMenuStrip=new ContextMenuStrip();
        tray.ContextMenuStrip.Items.Add("Pause and show",null,delegate { ShowDraft("Listening paused."); });
        tray.ContextMenuStrip.Items.Add("Exit Jarvis",null,delegate { Close(); });
        tray.DoubleClick+=delegate { ShowDraft("Listening paused."); };
        tray.Visible=true;
        arm.Click+=async delegate { await Work("listen"); };
        preview.Click+=async delegate { await Work("preview"); };
        confirm.Click+=async delegate { await Work("confirm"); };
        input.TextChanged+=delegate { InvalidatePreview(); };
        ai.CheckedChanged+=delegate { InvalidatePreview(); };
        deadline.Tick+=delegate { ShowDraft("Listening timed out. Click Listen to rearm."); };
        SystemEvents.SessionSwitch+=SessionChanged;
        RefreshButtons();
    }
    void SessionChanged(object sender,SessionSwitchEventArgs args) {
        if(closing || !IsHandleCreated)return;
        BeginInvoke((Action)delegate {
            if(args.Reason==SessionSwitchReason.SessionLock){
                locked=true; ticket=null; password.Clear(); input.Clear(); output.Clear();
                ShowDraft("Windows locked. Listening paused.");
            } else if(args.Reason==SessionSwitchReason.SessionUnlock){locked=false;RefreshButtons();}
        });
    }
    void InvalidatePreview(){ ticket=null; output.Clear(); RefreshButtons(); }
    void RefreshButtons(){
        arm.Enabled=!busy && !locked && engine==null;
        password.Enabled=!busy && token==null;
        arm.Text=token==null?"Sign in and listen":"Listen in background";
        preview.Enabled=!busy && !locked && token!=null && !String.IsNullOrWhiteSpace(input.Text);
        confirm.Enabled=!busy && !locked && ticket!=null;
        input.ReadOnly=busy || engine!=null;
        ai.Enabled=!busy && engine==null;
    }
    void StopAudio(){
        deadline.Stop();
        var prior=engine; engine=null;
        if(prior!=null){prior.RecognizeAsyncCancel();prior.Dispose();}
        tray.Text="Jarvis - microphone off";
    }
    void ShowDraft(string msg){
        StopAudio();
        status.Text=msg;
        Show(); WindowState=FormWindowState.Normal; Activate(); RefreshButtons();
    }
    void Listen(bool dictating){
        StopAudio();
        if(locked || closing)return;
        try {
            var e=engine=Recognizer(dictating);
            e.SetInputToDefaultAudioDevice();
            e.RecognizeCompleted+=delegate(object sender,RecognizeCompletedEventArgs args){
                if(closing || !IsHandleCreated)return;
                BeginInvoke((Action)delegate{
                    if(engine!=e || closing || locked)return;
                    if(args.Error!=null || args.Cancelled){ShowDraft("Recognition stopped. Check the microphone.");return;}
                    var result=args.Result;
                    if(dictating){
                        input.Text=result==null?"":result.Text;
                        ShowDraft("Microphone off. Edit the transcript and preview your request.");
                    }else if(result!=null && Matches(result.Text,result.Confidence)){
                        Listen(true);
                    }else{
                        try {e.RecognizeAsync(RecognizeMode.Single);}
                        catch(InvalidOperationException){ShowDraft("Recognition stopped. Click Listen to retry.");}
                    }
                });
            };
            tray.Text=dictating?"Jarvis - speak a command":"Jarvis - listening for Hey Jarvis";
            deadline.Interval=dictating?25000:3600000;
            deadline.Start();
            if(dictating){
                Show(); WindowState=FormWindowState.Normal; Activate();
                status.Text="Listening for one command. Speak now.";
                arm.Enabled=preview.Enabled=confirm.Enabled=false;
                input.ReadOnly=true;
            }else{Hide();}
            e.RecognizeAsync(RecognizeMode.Single);
            if(dictating) System.Media.SystemSounds.Asterisk.Play();
            else tray.ShowBalloonTip(3000,"Jarvis","Say Hey Jarvis, wait for the cue, then speak. Double-click to pause.",ToolTipIcon.Info);
        }catch(Exception){ShowDraft("Cannot start Windows speech. Check en-US speech and microphone permissions.");}
    }
    async Task<Reply> Call(string path,object body){
        using(var req=new HttpRequestMessage(body==null?HttpMethod.Get:HttpMethod.Post,path)){
            if(body!=null)req.Content=new StringContent(json.Serialize(body),Encoding.UTF8,"application/json");
            if(token!=null)req.Headers.Authorization=new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer",token);
            using(var res=await http.SendAsync(req)){
                if((int)res.StatusCode==401){token=null;throw new InvalidOperationException("Sign in with your AgentOS operator password.");}
                if(!res.IsSuccessStatusCode)throw new InvalidOperationException("API returned "+(int)res.StatusCode+". Check the request and audit history before retrying.");
                return json.Deserialize<Reply>(await res.Content.ReadAsStringAsync());
            }
        }
    }
    async Task Work(string mode){
        if(busy || locked || engine!=null)return;
        busy=true;RefreshButtons();
        try{
            if(mode=="listen"){
                if(token==null){
                    var login=Call("auth/login",new {password=password.Text});
                    password.Clear();token=(await login).token;
                }
                if(!(await Call("dashboard",null)).desktop) throw new InvalidOperationException("Restart the native API with -Jarvis.");
                input.Clear(); InvalidatePreview(); Listen(false);
            }else if(mode=="preview"){
                InvalidatePreview();status.Text="Preparing a local preview...";
                var proposal=ai.Checked?await Call("desktop/plan",new{command=input.Text}):await Call("desktop/preview",new{command=input.Text,plan=true});
                if(locked||closing)return;
                var text=new StringBuilder();int i=0;
                foreach(var step in proposal.steps){
                    text.AppendLine((++i)+". "+(step.operation??"Open")+" "+(step.path??step.app)+" "+step.url);
                    if(step.to!=null)text.AppendLine("To: "+step.to);
                    if(step.text!=null)text.AppendLine("Text: "+step.text);
                }
                output.Text=text.ToString();ticket=proposal.ticket;
                status.Text="Review ALL steps. Confirm within 60 seconds or edit to discard.";
            }else if(ticket!=null){
                string once=ticket;ticket=null;
                var result=await Call("desktop/confirm",new{ticket=once});
                if(locked||closing)return;
                var text=new StringBuilder();int i=0;
                foreach(var step in result.results)text.AppendLine((++i)+". "+step.status+" "+step.output);
                output.Text=text.ToString();
                status.Text=result.status=="stopped"?"Stopped. Later steps skipped. Check earlier changes.":"Finished. Click Listen to rearm.";
            }
        }catch(InvalidOperationException e){status.Text=e.Message;}
        catch(Exception){status.Text="Check the local API and audit log before retrying.";}
        finally{busy=false;if(!closing)RefreshButtons();}
    }
    protected override void OnFormClosed(FormClosedEventArgs args){
        closing=true;
        SystemEvents.SessionSwitch-=SessionChanged;
        StopAudio();deadline.Dispose();tray.Visible=false;tray.Dispose();
        if(token!=null){
            try{http.DefaultRequestHeaders.Authorization=new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer",token);
                http.PostAsync("auth/logout",new StringContent("{}")).Wait(2000);}catch(Exception){}
        }
        http.Dispose();
        base.OnFormClosed(args);
    }
    public static void RunAssistant(){
        Application.EnableVisualStyles();
        Application.Run(new JarvisWindow());
    }
}
