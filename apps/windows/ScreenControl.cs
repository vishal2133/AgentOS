using System;
using System.Diagnostics;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text.RegularExpressions;
using System.Threading;
using System.Windows.Automation;
using UI=System.Windows.Automation.AutomationElement;

// No public arbitrary coordinates, selectors, keystrokes or script input.
public sealed class JarvisScreen {
    [DllImport("user32.dll")] static extern bool IsWindow(IntPtr handle);
    [DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();
    [DllImport("user32.dll")] static extern bool SetCursorPos(int x,int y);
    [DllImport("user32.dll")] static extern short GetAsyncKeyState(int key);
    [DllImport("user32.dll")] static extern bool SetProcessDPIAware();
    readonly IntPtr window;
    readonly UI root;
    readonly string app;
    UI doc;
    string url;
    JarvisScreen(){
        window=GetForegroundWindow();
        root=UI.FromHandle(window);
        app=Process.GetProcessById(root.Current.ProcessId).ProcessName.ToLowerInvariant();
    }
    static void Require(bool ok,string reason){
        if(!ok)throw new InvalidOperationException(reason);
    }
    static AutomationElementCollection All(UI node, ControlType type){
        return node.FindAll(TreeScope.Descendants,new PropertyCondition(UI.ControlTypeProperty,type));
    }
    static string Value(UI item){
        object pattern;
        return item.TryGetCurrentPattern(ValuePattern.Pattern,out pattern)?((ValuePattern)pattern).Current.Value:"";
    }
    static bool Watch(string address){
        return Regex.IsMatch(address,@"^https://(?:www\.)?youtube\.com/watch\?(?:[^#\s]*&)?v=[A-Za-z0-9_-]{11}(?:[&#]|$)");
    }
    static bool YouTube(string address){
        return Regex.IsMatch(address,@"^https://(?:www\.)?youtube\.com/(?:$|results\?|watch\?|@|feed/|playlist\?)");
    }
    void Check(){
        Require(window==GetForegroundWindow() && GetAsyncKeyState(27)>=0,"Window changed or cancelled");
        if(doc!=null)Require(!doc.Current.IsOffscreen && Value(doc)==url,"Page changed");
    }
    void SelectPage(){
        var pages=All(root,ControlType.Document);
        for(int i=0;pages.Count==0 && i<5;i++){Thread.Sleep(150);pages=All(root,ControlType.Document);}
        foreach(UI page in pages){
            if(page.Current.IsOffscreen || page.Current.BoundingRectangle.Width<300)continue;
            string address=Value(page);
            if(!Regex.IsMatch(address,@"^(https?://)"))continue;
            // An embedded document is never the browser's active page.
            UI parent=TreeWalker.ControlViewWalker.GetParent(page);
            while(parent!=null && !UI.Equals(parent,root) && parent.Current.ControlType!=ControlType.Document)
                parent=TreeWalker.ControlViewWalker.GetParent(parent);
            if(parent==null || !UI.Equals(parent,root))continue;
            Require(doc==null,"Multiple visible documents");
            doc=page;
            url=address;
        }
        Require(doc!=null,"No accessible top-level page");
        Check();
    }
    // Keep browser chrome and the page separate, including nested frames.
    bool InScope(UI item,bool chrome){
        for(int depth=0;item!=null && depth<80;depth++){
            if(UI.Equals(item,root))return chrome;
            if(item.Current.ControlType==ControlType.Document)return !chrome && UI.Equals(item,doc);
            item=TreeWalker.ControlViewWalker.GetParent(item);
        }
        return false;
    }
    static UI Find(UI parent,ControlType type,string pattern){
        UI found=null;
        foreach(UI item in All(parent,type)){
            if(item.Current.IsOffscreen || !Regex.IsMatch(item.Current.Name,pattern,RegexOptions.IgnoreCase))continue;
            Require(found==null,"Ambiguous control");
            found=item;
        }
        return found;
    }
    static UI Button(UI parent,string pattern){
        var button=Find(parent,ControlType.Button,pattern);
        Require(button!=null,"Missing button "+pattern);
        return button;
    }
    void Point(UI item,bool chrome=false){
        Check();
        Require(InScope(item,chrome),"Unexpected control location");
        Require(item.Current.IsEnabled && !item.Current.IsOffscreen && !item.Current.IsPassword,"Unavailable control");
        var r=item.Current.BoundingRectangle;
        Require(!r.IsEmpty && r.Width>0 && r.Height>0,"Hidden control");
        Require(SetCursorPos((int)(r.X+r.Width/2),(int)(r.Y+r.Height/2)),"Cursor unavailable");
        Thread.Sleep(110);
        Check();
    }
    void Click(UI item,bool chrome=false){
        Point(item,chrome);
        object p;
        if(item.TryGetCurrentPattern(InvokePattern.Pattern,out p)){Check();((InvokePattern)p).Invoke();}
        else if(item.TryGetCurrentPattern(ExpandCollapsePattern.Pattern,out p)){
            var expand=(ExpandCollapsePattern)p;
            Check();
            if(expand.Current.ExpandCollapseState!=ExpandCollapseState.Expanded)expand.Expand();
        }else if(item.TryGetCurrentPattern(SelectionItemPattern.Pattern,out p)){Check();((SelectionItemPattern)p).Select();}
        else throw new InvalidOperationException("No supported action for "+item.Current.Name);
    }
    void Reveal(){
        var r=doc.Current.BoundingRectangle;
        Check();
        Require(!r.IsEmpty && SetCursorPos((int)(r.X+r.Width*0.39),(int)(r.Y+r.Height*0.36)),"Cannot reveal controls");
        Thread.Sleep(250);
        Check();
    }
    string Describe(){
        if(doc==null){
            Check();
            if(app=="code" || app=="notepad" || app=="explorer" || app=="calculatorapp"){
                var caption=Regex.Replace(root.Current.Name,@"[\p{C}\s]+"," ").Trim();
                return "The active application is "+app+". Window "+caption.Substring(0,Math.Min(140,caption.Length))+".";
            }
            return "The active application is "+app+".";
        }
        var title=Regex.Replace(doc.Current.Name,@"[\p{C}\s]+"," ").Trim();
        if(title.Length>140)title=title.Substring(0,140);
        string summary="In "+app+", the active page is "+title+".";
        if(Watch(url)){
            if(Find(doc,ControlType.Button,@"^Pause(?: \(k\)| keyboard shortcut k)?$")!=null)summary+=" The video is playing.";
            if(Find(doc,ControlType.Button,@"^Play(?: \(k\)| keyboard shortcut k)?$")!=null)summary+=" The video is paused.";
        }
        var links=new List<string>();
        var linkRole=new PropertyCondition(UI.ControlTypeProperty,ControlType.Hyperlink);
        foreach(UI link in doc.FindAll(TreeScope.Descendants,linkRole)){
            if(link.Current.IsOffscreen || link.Current.IsPassword)continue;
            string name=Regex.Replace(link.Current.Name,@"[\p{C}\s]+"," ").Trim();
            if(name.Length>=3 && name.Length<=100 && !links.Contains(name))links.Add(name);
            if(links.Count==3)break;
        }
        if(links.Count>0)summary+=" Visible links include "+String.Join(", ",links)+".";
        var labels=new List<string>();
        foreach(UI button in All(doc,ControlType.Button)){
            if(button.Current.IsOffscreen || !button.Current.IsEnabled)continue;
            var name=button.Current.Name;
            if(name.Length>1 && name.Length<=38 && !labels.Contains(name))labels.Add(name);
            if(labels.Count==5)break;
        }
        Check();
        if(labels.Count>0)summary+=" Visible controls include "+String.Join(", ",labels)+".";
        return summary;
    }
    void CloseVideo(){
        UI tab=null;
        foreach(UI item in All(root,ControlType.TabItem)){
            object pattern;
            if(item.Current.IsOffscreen || !item.TryGetCurrentPattern(SelectionItemPattern.Pattern,out pattern)
                || !((SelectionItemPattern)pattern).Current.IsSelected)continue;
            if(!item.Current.Name.Contains("YouTube") || !InScope(item,true))continue;
            Require(tab==null,"Multiple selected tabs");
            tab=item;
        }
        Require(tab!=null,"Missing active video tab");
        var identity=tab.GetRuntimeId();
        Click(Button(tab,@"^Close(?: tab)?(?: \(Ctrl\+W\))?$"),true);
        for(int i=0;i<10;i++){
            Thread.Sleep(100);
            if(!IsWindow(window))return;
            bool present=false;
            try{
                foreach(UI other in All(root,ControlType.TabItem)){
                    if(Automation.Compare(identity,other.GetRuntimeId()))present=true;
                }
            }catch(ElementNotAvailableException){continue;}
            if(!present)return;
        }
        throw new InvalidOperationException("Tab close not verified");
    }
    void Captions(bool enabled){
        if(Find(doc,ControlType.Button,@"^(?:Subtitles|Closed captions).*unavailable")!=null)
            throw new NotSupportedException("Captions unavailable for this video");
        var button=Button(doc,@"^(?:Subtitles/closed captions|Closed captions|Subtitles)(?: \(c\)| keyboard shortcut c)?$");
        object p;
        Require(button.TryGetCurrentPattern(TogglePattern.Pattern,out p),"No caption state");
        var toggle=(TogglePattern)p;
        var target=enabled?ToggleState.On:ToggleState.Off;
        if(toggle.Current.ToggleState==target)return;
        Point(button);
        Check();
        toggle.Toggle();
        Thread.Sleep(250);
        Require(toggle.Current.ToggleState==target,"Captions not available");
    }
    UI Menu(string pattern){
        for(int i=0;i<5;i++){
            Thread.Sleep(130);
            Check();
            UI item=Find(doc,ControlType.MenuItem,pattern)??Find(doc,ControlType.Button,pattern)??Find(doc,ControlType.RadioButton,pattern);
            if(item!=null)return item;
        }
        throw new InvalidOperationException("No menu item "+pattern);
    }
    void Quality(string quality){
        if(Find(doc,ControlType.RadioButton,@"^Auto$")==null){
            Click(Button(doc,"^Settings$"));
            Click(Menu(@"^Quality\b"));
        }
        if(quality=="menu")return;
        string target=quality;
        if(target=="highest" || target=="lowest"){
            Thread.Sleep(350);
            int best=0;
            foreach(var type in new[]{ControlType.RadioButton,ControlType.MenuItem})foreach(UI item in All(doc,type)){
                var m=Regex.Match(item.Current.Name,@"^(\d{3,4})p");
                if(!m.Success || item.Current.IsOffscreen || item.Current.Name.Contains("Premium"))continue;
                int n=int.Parse(m.Groups[1].Value);
                if(best==0 || (quality=="highest"?n>best:n<best))best=n;
            }
            Require(best!=0,"No resolutions");
            target=best.ToString();
        }
        var option=Menu(target=="auto"?@"^Auto\b":"^(?!.*Premium)"+target+@"p(?:\d+)?(?:\s|$)");
        Click(option);
    }
    string prior="", remembered="-";
    static string Fingerprint(string page,string videos,bool visible){
        using(var hash=System.Security.Cryptography.SHA256.Create()){
            var bytes=System.Text.Encoding.UTF8.GetBytes(page+"\n"+videos);
            return (visible?"v":"p")+BitConverter.ToString(hash.ComputeHash(bytes)).Replace("-","").ToLowerInvariant();
        }
    }
    string Stamp(bool visible){
        Check();
        string page=window.ToString()+" "+String.Join(".",doc.GetRuntimeId())+" "+url;
        var ids=new List<string>();
        if(ResultsPage()){
            foreach(UI link in doc.FindAll(TreeScope.Descendants,new PropertyCondition(UI.AutomationIdProperty,"video-title"))){
                var id=WatchID(Value(link));
                if(id==null || link.Current.ControlType!=ControlType.Hyperlink || !VisibleTitle(link,"") || ids.Contains(id) || !InScope(link,false))continue;
                ids.Add(id);
                if(ids.Count==8)break;
            }
        }
        Check();
        return Fingerprint(page,String.Join(",",ids),visible);
    }
    string Remember(JarvisScreen next,string message,bool visible=false){
        Require(next.window==window,"Window changed");
        string result=next.Scrolled(message);
        remembered=next.Stamp(visible);
        return result;
    }
    static string Parameter(string address,string key){
        var values=Regex.Matches(address.Split('#')[0],@"[?&]"+key+@"=([^&#]*)");
        return values.Count==1?Uri.UnescapeDataString(values[0].Groups[1].Value.Replace("+"," ")):"";
    }
    string RecentWeek(){
        if(!ResultsPage())return "RECENT_UNAVAILABLE";
        string query=Parameter(url,"search_query"),before=Parameter(url,"sp");
        if(query=="")return "RECENT_UNAVAILABLE";
        object scrollObject;
        if(doc.TryGetCurrentPattern(ScrollPattern.Pattern,out scrollObject)){
            var scroll=(ScrollPattern)scrollObject;
            if(scroll.Current.VerticallyScrollable && scroll.Current.VerticalScrollPercent>0){
                Check();
                scroll.SetScrollPercent(ScrollPattern.NoScroll,0);
                Check();
            }
        }
        UI filters=null;
        for(int i=0;i<12 && filters==null;i++){
            Thread.Sleep(150);
            Check();
            filters=Find(doc,ControlType.Button,@"^(?:Search filters|Filters|Show search filters|Open search filters)$");
        }
        if(filters==null)return "RECENT_UNAVAILABLE";
        Glide(filters,false);
        Click(filters);
        UI week=null;
        for(int i=0;i<8 && week==null;i++){
            Thread.Sleep(120);
            Check();
            foreach(var type in new[]{ControlType.Hyperlink,ControlType.Button,ControlType.RadioButton,ControlType.ListItem}){
                var option=Find(doc,type,"^This week$");
                if(option!=null){Require(week==null,"Ambiguous filter");week=option;}
            }
        }
        if(week==null)return "RECENT_UNAVAILABLE";
        Glide(week,false);
        Require(week.Current.Name.Equals("This week",StringComparison.OrdinalIgnoreCase),"Filter changed");
        Click(week);
        for(int i=0;i<18;i++){
            Thread.Sleep(150);
            Require(window==GetForegroundWindow(),"Window changed");
            var next=new JarvisScreen();
            next.SelectPage();
            string after=Parameter(next.url,"sp");
            if(next.ResultsPage() && after!="" && after!=before && Parameter(next.url,"search_query")==query)
                return Remember(next,"Verified the search changed after selecting This week.");
        }
        return "RECENT_UNAVAILABLE";
    }
    string BrowserBack(){
        UI back=null;
        foreach(UI button in All(root,ControlType.Button)){
            if(button.Current.IsOffscreen || !Regex.IsMatch(button.Current.Name,@"^Back(?:\s|$)",RegexOptions.IgnoreCase)
               || !InScope(button,true))continue;
            Require(back==null,"Ambiguous browser back button");
            back=button;
        }
        Require(back!=null && back.Current.IsEnabled,"No previous page");
        Click(back,true);
        // History navigation may replace the document. Never click twice.
        for(int i=0;i<20;i++){
            Thread.Sleep(100);
            Require(window==GetForegroundWindow(),"Window changed");
            try{
                if(Value(doc)==url)continue;
            }catch(ElementNotAvailableException){}
            break;
        }
        var previous=new JarvisScreen();
        Require(previous.window==window,"Window changed");
        previous.SelectPage();
        Require(previous.url!=url,"Back navigation not verified");
        return Remember(previous,"Verified the previous page.",previous.ResultsPage());
    }
    string Scrolled(string message){
        if(!ResultsPage())return message;
        Thread.Sleep(400);
        Check();
        var lines=new List<string>();
        var ids=new HashSet<string>();
        foreach(UI link in doc.FindAll(TreeScope.Descendants,new PropertyCondition(UI.AutomationIdProperty,"video-title"))){
            var key=WatchID(Value(link));
            if(key==null || !VisibleTitle(link,"") || !InScope(link,false) || !ids.Add(key))continue;
            lines.Add(TitleWords(link).Trim());
            if(lines.Count==8)break;
        }
        return "YouTube results. "+message+"\n"+String.Join("\n",lines);
    }
    string ScrollPage(string action){

        var scroll=(ScrollPattern)doc.GetCurrentPattern(ScrollPattern.Pattern);
        Require(scroll.Current.VerticallyScrollable,"Page cannot scroll");
        double before=scroll.Current.VerticalScrollPercent;
        bool down=action=="scrolldown" || action=="scrollbottom";
        Check();
        if(action=="scrolltop" || action=="scrollbottom")
            scroll.SetScrollPercent(ScrollPattern.NoScroll,down?100:0);
        else scroll.Scroll(ScrollAmount.NoAmount,down?ScrollAmount.LargeIncrement:ScrollAmount.LargeDecrement);
        for(int i=0;i<10;i++){
            Thread.Sleep(60);
            Check();
            double after=scroll.Current.VerticalScrollPercent;
            if(down?after>before:after<before)return Remember(this,down?"Scrolled down.":"Scrolled up.",true);
        }
        return Remember(this,"No more scrolling in that direction.",true);
    }
    static string WatchID(string link){
        if(!Watch(link) || Regex.IsMatch(link,@"[?&]list="))return null;
        var ids=Regex.Matches(link,@"[?&]v=([A-Za-z0-9_-]{11})(?=[&#]|$)");
        return ids.Count==1?ids[0].Groups[1].Value:null;
    }
    bool ResultsPage(){
        return Regex.IsMatch(url,@"^https://(?:www\.)?youtube\.com/results\?(?:[^#]*&)?search_query=[^&#]+");
    }
    static string Words(string text){
        return " "+Regex.Replace(text.ToLowerInvariant().Replace("'","").Replace("\u2019",""),@"[^\p{L}\p{M}\p{N}]+"," ").Trim()+" ";
    }
    static string TitleWords(UI item){
        return Words(Regex.Replace(item.Current.Name,@"(?: \d+ (?:hours?|minutes?|seconds?),?)+$","",RegexOptions.IgnoreCase));
    }
    bool VisibleTitle(UI item,string title){
        if(item.Current.IsOffscreen)return false;
        var rect=item.Current.BoundingRectangle;
        var bounds=doc.Current.BoundingRectangle;
        if(rect.IsEmpty || !bounds.Contains(rect.X+rect.Width/2,rect.Y+rect.Height/2))return false;
        return title.Length==0 || TitleWords(item).Contains(Words(title));
    }
    string PlayResult(int rank,string title=null){
        if(!ResultsPage())return "NO_MATCH";
        var titles=new AndCondition(new PropertyCondition(UI.ControlTypeProperty,ControlType.Hyperlink),
            new PropertyCondition(UI.AutomationIdProperty,"video-title"));
        var ids=new HashSet<string>();
        UI item=null;
        int score=0;
        bool ambiguous=false;
        string id=null;
        foreach(UI link in doc.FindAll(TreeScope.Descendants,titles)){
            var key=WatchID(Value(link));
            if(key==null || (prior.StartsWith("v") && !VisibleTitle(link,"")) || (title!=null && !VisibleTitle(link,title)) || !InScope(link,false) || !ids.Add(key))continue;
            if(title==null && ids.Count!=rank)continue;
            int candidate=title!=null && TitleWords(link)==Words(title)?2:1;
            if(candidate<score)continue;
            if(candidate==score){ambiguous=true;continue;}
            score=candidate;
            ambiguous=false;
            item=link;
            id=key;
            if(title==null)break;
        }
        if(ambiguous)return "AMBIGUOUS";
        if(item==null)return "NO_MATCH";
        {
            Check();
            object pattern;
            if(title==null && item.TryGetCurrentPattern(ScrollItemPattern.Pattern,out pattern)){
                ((ScrollItemPattern)pattern).ScrollIntoView();
                Thread.Sleep(300);
            }
            // Target the semantic link, never click at raw screen coordinates.
            Point(item);
            // ScrollIntoView may shift the viewport. Verify the originally selected ID below.
            var invoke=(InvokePattern)item.GetCurrentPattern(InvokePattern.Pattern);
            Check();
            Require(WatchID(Value(item))==id && (title==null || VisibleTitle(item,title)),"Result changed");
            invoke.Invoke();
            for(int i=0;i<40;i++){
                Thread.Sleep(100);
                Require(GetForegroundWindow()==window,"Window changed");
                if(WatchID(Value(doc))==id){
                    var opened=new JarvisScreen();
                    opened.SelectPage();
                    Require(opened.window==window && WatchID(opened.url)==id,"Video changed");
                    remembered=opened.Stamp(false);
                    return title==null?"Opened YouTube result "+rank+".":"Opened the matching video.";
                }
            }
            throw new InvalidOperationException("Video navigation unconfirmed");
        }

    }
    [DllImport("user32.dll")] static extern bool GetCursorPos(out System.Drawing.Point position);
    void Glide(UI target,bool chrome){
        Check();
        var state=target.Current;
        var box=state.BoundingRectangle;
        Require(state.IsEnabled && !state.IsPassword && !state.IsOffscreen && InScope(target,chrome) &&
            !box.IsEmpty && box.Width>1 && box.Height>1,"Unavailable");
        System.Drawing.Point start;
        Require(GetCursorPos(out start),"Cursor unavailable");
        int x=(int)(box.X+box.Width/2),y=(int)(box.Y+box.Height/2);
        for(int i=1;i<=16;i++){
            Check();
            Require(GetAsyncKeyState(1)>=0 && SetCursorPos(start.X+(x-start.X)*i/16,start.Y+(y-start.Y)*i/16),"Cancelled");
            Thread.Sleep(16);
        }
        var hit=UI.FromPoint(new System.Windows.Point(x,y));
        for(int depth=0;hit!=null && depth<8;depth++){
            if(UI.Equals(hit,target)){
                Check();
                Require(target.Current.BoundingRectangle==box && !target.Current.IsPassword && target.Current.IsEnabled,"Target changed");
                return;
            }
            hit=TreeWalker.RawViewWalker.GetParent(hit);
        }
        throw new InvalidOperationException("Obscured target");
    }
    UI SearchField(){
        const string label=@"^Search(?: YouTube| Google)?$";
        var field=Find(doc,ControlType.Edit,label);
        var combo=Find(doc,ControlType.ComboBox,label);
        Require((field==null)!=(combo==null),"Need one search field");
        return field??combo;
    }
    string Fill(UI field,string text,bool note){
        Require(Regex.IsMatch(text,@"\A[A-Za-z0-9][A-Za-z0-9 ,.'?+&_-]{0,99}\z"),"Invalid text");
        Glide(field,note);
        var edit=(ValuePattern)field.GetCurrentPattern(ValuePattern.Pattern);
        Require(!edit.Current.IsReadOnly && String.IsNullOrEmpty(edit.Current.Value),"Nonempty field");
        field.SetFocus();
        Thread.Sleep(100);
        Check();
        Require(field.Current.HasKeyboardFocus && !field.Current.IsPassword && edit.Current.Value=="" && InScope(field,note),"Focus changed");
        edit.SetValue(text);
        Thread.Sleep(250);
        Check();
        Require(edit.Current.Value==text,"Text not accepted");
        return note?"Verified the text in Notepad.":"Verified the search text. Say click search to submit.";
    }
    string NewTab(){
        UI button=null;
        foreach(UI b in All(root,ControlType.Button)){
            if(b.Current.IsOffscreen || !InScope(b,true) || !Regex.IsMatch(b.Current.Name,@"^New tab(?: \(Ctrl\+T\))?$",RegexOptions.IgnoreCase))continue;
            Require(button==null,"Ambiguous tab button");
            button=b;
        }
        Require(button!=null,"New tab missing");
        Glide(button,true);
        int before=TabCount();
        Click(button,true);
        for(int i=0;i<12;i++){
            Thread.Sleep(100);
            Check();
            if(TabCount()==before+1)return "Verified a new browser tab opened.";
        }
        throw new InvalidOperationException("Tab count unchanged");
    }
    int TabCount(){
        int n=0;
        foreach(UI tab in All(root,ControlType.TabItem))if(InScope(tab,true))n++;
        return n;
    }
    static bool SearchMatches(string address,bool google,string query){
        string pattern=google?@"^https://(?:www\.)?google\.(?:com|co\.in)/search\?":@"^https://(?:www\.)?youtube\.com/results\?";
        if(!Regex.IsMatch(address,pattern))return false;
        var keys=Regex.Matches(address.Split('#')[0],google?@"[?&]q=([^&#]*)":@"[?&]search_query=([^&#]*)");
        return keys.Count==1 && Uri.UnescapeDataString(keys[0].Groups[1].Value.Replace("+"," "))==query;
    }
    string SearchAction(string action,string text){
        bool google=Regex.IsMatch(url,@"^https://(?:www\.)?google\.(?:com|co\.in)/(?:$|\?|search\?)");
        Require((google && action!="typesearch") || (YouTube(url) && action!="googlesearch" && action!="typegoogle"),"Unsupported site");
        var field=SearchField();
        if(action=="typegoogle" || action=="typefield" || action=="typesearch")return Fill(field,text,false);
        if(action=="typesubmit"){
            Fill(field,text,false);
            Check();
            Require(UI.Equals(SearchField(),field) && Value(field)==text,"Search changed");
        }
        if(action=="focussearch"){
            Glide(field,false);
            field.SetFocus();
            Thread.Sleep(150);
            Check();
            Require(field.Current.HasKeyboardFocus,"Focus not confirmed");
            return "Verified search field focus.";
        }
        Require(!field.Current.IsPassword,"Password field");
        string query=Value(field);
        Require(!String.IsNullOrWhiteSpace(query),"Empty query");
        var button=Button(doc,google?"^(?:Google Search|Search)$":"^Search$");
        Glide(button,false);
        Check();
        Require(UI.Equals(SearchField(),field) && !field.Current.IsPassword && Value(field)==query &&
            (action!="typesubmit" || query==text),"Query changed before submission");
        Click(button);
        for(int i=0;i<20;i++){
            Thread.Sleep(125);
            Require(window==GetForegroundWindow(),"Window changed");
            try{
                var next=new JarvisScreen();
                next.SelectPage();
                if(next.window!=window || next.url==url)continue;
                if(SearchMatches(next.url,google,query))
                    return Remember(next,"Verified search results for the entered text.");
            }catch(ElementNotAvailableException){}
            catch(InvalidOperationException){}
        }
        throw new InvalidOperationException("Search unconfirmed");
    }
    string Apply(string action,string text){
        if(action=="typenote"){
            Require(app=="notepad","Focus Notepad");
            var field=Find(root,ControlType.Document,".*")??Find(root,ControlType.Edit,".*");
            Require(field!=null && Regex.IsMatch(field.Current.ClassName,@"^(?:RichEditD2DPT|Edit|RichEdit[0-9]+W)$",RegexOptions.IgnoreCase),"Missing editor");
            return Fill(field,text,true);
        }
        if(app!="brave" && app!="chrome"){
            Require(action=="describe","Focus Brave or Chrome");
            return Describe();
        }
        if(action=="newtab")return NewTab();
        SelectPage();
        if(Regex.IsMatch(action,@"^(?:typesubmit|typesearch|typegoogle|typefield|focussearch|clicksearch|googlesearch)$"))return SearchAction(action,text);
        if(prior!="" && Regex.IsMatch(action,@"^(?:result[1-5]|visibletitle|recentweek|browserback)$") &&
            prior!=Stamp(prior.StartsWith("v")))return "STALE";
        if(action=="recentweek")return RecentWeek();
        if(action=="describe")return Describe();
        if(action=="browserback")return BrowserBack();
        if(Regex.IsMatch(action,@"^scroll(up|down|top|bottom)$"))return ScrollPage(action);
        Require(YouTube(url),"Unsupported page");
        if(action=="visibletitle"){
            Require(Regex.IsMatch(text,@"\A[\p{L}\p{M}\p{N}][\p{L}\p{M}\p{N} ,.'?!:+&_-]{1,149}\z"),"Invalid title");
            return PlayResult(0,text);
        }
        if(Regex.IsMatch(action,@"^result[1-5]$"))return PlayResult(action[6]-'0');
        Require(Watch(url),"Expected a YouTube video");
        if(action=="closevideo"){CloseVideo();return "Requested closing the YouTube video tab.";}
        Reveal();
        switch(action){
            case "clickpause":case "clickplay":{
                string requested=action=="clickpause"?"Pause":"Play";
                string opposite=requested=="Pause"?"Play":"Pause";
                const string suffix=@"(?: \(k\)| keyboard shortcut k)?$";
                var toggle=Button(doc,"^"+requested+suffix);
                Glide(toggle,false);
                Require(Regex.IsMatch(toggle.Current.Name,"^"+requested+suffix,RegexOptions.IgnoreCase),"State changed");
                Click(toggle);
                for(int i=0;i<10;i++){
                    Thread.Sleep(120);
                    Check();
                    if(Find(doc,ControlType.Button,"^"+opposite+suffix)!=null)
                        return requested=="Pause"?"Verified the video paused.":"Verified playback started.";
                }
                throw new InvalidOperationException("Playback unconfirmed");
            }
            case "fullscreen":Click(Button(doc,@"^Full screen(?: \(f\)| keyboard shortcut f)?$"));break;
            case "exitfullscreen":Click(Button(doc,@"^Exit full screen(?: \(f\)| keyboard shortcut f)?$"));break;
            case "captionson":case "captionsoff":try{Captions(action=="captionson");}catch(NotSupportedException){return "NO_CAPTIONS";}break;
            default:
                Require(Regex.IsMatch(action,@"\Aquality(menu|auto|highest|lowest|144|240|360|480|720|1080|1440|2160|4320)\z"),"Unsupported control");
                Quality(action.Substring(7));break;
        }
        return "YouTube control requested: "+action+".";
    }
    public static string Run(string action,string text,string stamp){
        SetProcessDPIAware();
        var screen=new JarvisScreen();
        screen.prior=stamp??"";
        string message=screen.Apply(action,text);
        return screen.remembered+"\n"+message;
    }
}
