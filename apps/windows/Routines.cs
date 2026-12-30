using System;
using System.Collections.Generic;
using System.IO;
using System.Text.RegularExpressions;
using System.Web.Script.Serialization;

public sealed partial class JarvisWindow {
    readonly RoutineBook routines=new RoutineBook(Path.Combine(Path.GetDirectoryName(SettingsPath()),"voice-routines.json"));

    sealed class RoutineBook {
        readonly string path;
        readonly Dictionary<string,string> entries=new Dictionary<string,string>();
        Dictionary<string,string> pending;
        DateTime expires;
        bool unavailable;
        public void Cancel(){pending=null;}
        public RoutineBook(string file){
            path=file;
            // Defaults are copied into the local profile on the first edit.
            entries["start interview preparation"]="open leetcode and agentos and start a 25 minute focus timer";
            entries["set up my coding environment"]="open my project and github";
            entries["start my day"]="open gmail and google calendar and review my tasks";
            entries["time to relax"]="open youtube and chess";
            entries["plan my evening"]="open google calendar and gmail and review my tasks";
            var everyday=new Dictionary<string,string>{
                {"start my morning update","open news and gmail"},
                {"start entertainment","open youtube music and youtube"},
                {"start shopping","open amazon and flipkart"},
                {"start my workout","open workouts and google calendar and remind me to drink water in 20 minutes"},
                {"start expense tracking","open google sheets and calculator"},
                {"plan my trip","open google maps and google travel and google calendar"},
                {"get ready for bed","open google calendar and review my tasks and remind me to wind down in 15 minutes"},
            };
            foreach(var item in everyday)entries.Add(item.Key,item.Value);
            if(!File.Exists(file))return;
            try{
                if(new FileInfo(file).Length>32768)throw new InvalidDataException();
                var data=new JavaScriptSerializer().Deserialize<Dictionary<string,string>>(File.ReadAllText(file));
                if(data.Count>30)throw new InvalidDataException();
                foreach(var pair in data)if(!NameOK(pair.Key)||!PlanOK(pair.Value))throw new InvalidDataException();
                if(!File.Exists(file+".v2")){
                    foreach(var item in everyday)if(!data.ContainsKey(item.Key))data.Add(item.Key,item.Value);
                }
                entries=data;
            }catch{unavailable=true;}
        }
        static string Clean(string s){
            return Regex.Replace(Regex.Replace(s.Trim().TrimEnd('.','?','!').ToLowerInvariant(),
                @"^(?:(?:hey )?jarvis|please|can you|could you)[, ]+",""),@"\s+"," ");
        }
        static bool NameOK(string s){
            return s!=null && s.Length<=50 && Regex.IsMatch(s,@"\A(?:start |set up |time for |time to |plan |prepare |lets |my |begin |get ready for )[a-z0-9]+(?: [a-z0-9]+)*\z") &&
                !Regex.IsMatch(s,@"\b(?:routine|timer|listening|session|focus|pomodoro|break|working|then|and)\b") && !WorkRoutine(s);
        }
        static bool PlanOK(string s){
            if(String.IsNullOrEmpty(s)||s.Length>210||!Regex.IsMatch(s,@"\Aopen [a-z0-9 ,\-]+\z"))return false;
            try{SplitDailyReminder(ref s);SplitFocus(ref s);}catch(InvalidOperationException){return false;}
            var parts=Regex.Split(s,@"(?:, *| +(?:and then|and|then|also) +)(?:(?:and|then|also) +)*");
            if(parts.Length<2||parts.Length>5)return false;
            var seen=new HashSet<string>();
            for(int i=0;i<parts.Length;i++){
                if(i==parts.Length-1 && Regex.IsMatch(parts[i],@"^(?:review|read|list|show) (?:my )?(?:pending )?tasks(?: for today)?$"))continue;
                var app=Regex.Replace(parts[i],@"^(?:open|launch|start|bring up) ","");
                if(!Regex.IsMatch(app,@"^(?:my project|agentos|vs code|notepad|calculator|downloads|github|leetcode|gmail|google calendar|google drive|youtube|chess|chatgpt|news|anime|netmirror|amazon|flipkart|google sheets|google maps|google travel|youtube music|workouts)$") || !seen.Add(app))return false;
            }
            return true;
        }
        public bool Handles(string raw){
            var s=Clean(raw);
            return entries.ContainsKey(s)||Regex.IsMatch(s,@"^(?:when i say |teach (?:a )?routine |(?:create|save|run|show|delete|forget|remove|confirm|cancel|list|change|update) (?:my |a )?(?:voice )?routines?\b|what are my routines\b)");
        }
        public string Resolve(string raw,out string command){
            command=null;
            var s=Clean(raw);
            if(unavailable)return "Check voice-routines.json. I could not load your routines.";
            var edit=pending;
            Cancel();
            if(s=="confirm routine"){
                if(edit==null||DateTime.UtcNow>=expires)return "No pending change. Please teach me again.";
                try{WriteLocalSettings(path+".v2",true);WriteLocalSettings(path,edit);}catch{return "I couldn't save the change.";}
                entries.Clear();
                foreach(var pair in edit)entries.Add(pair.Key,pair.Value);
                return "Routine settings saved.";
            }
            if(s=="cancel routine")return "Routine change cancelled.";
            if(Regex.IsMatch(s,@"^(?:(?:list|show) (?:my )?(?:voice )?routines|what are my routines)$"))
                return entries.Count==0?"No saved routines.":"Your routines are "+String.Join(", ",entries.Keys)+".";
            if(s.StartsWith("run routine "))s=s.Substring(12);
            if(entries.TryGetValue(s,out command))return null;
            var copy=new Dictionary<string,string>(entries);
            var m=Regex.Match(s,@"^(?:show|delete|remove|forget) (?:my )?routine (.+)$");
            string summary;
            if(m.Success){
                var key=m.Groups[1].Value;
                if(!entries.ContainsKey(key))return "I don't have that routine.";
                if(s.StartsWith("show "))return key+" means "+entries[key]+".";
                copy.Remove(key);
                summary="Delete "+key;
            }else{
                m=Regex.Match(s,@"^(?:when i say |(?:teach|create|save|update|change) (?:a )?routine (?:called )?)(.+?)(?:,? (?:means |do |to )?)(open .+)$");
                if(!m.Success)return "Try saying when I say start my evening, open Gmail and Google Calendar.";
                string key=m.Groups[1].Value;
                string plan=DailyTools.NormalizeDuration(m.Groups[2].Value).Replace("leet code","leetcode").Replace("agent os","agentos").Replace("git hub","github").Replace("you tube","youtube");
                if(!NameOK(key))return "Try a name like start my evening or time to relax.";
                if(!PlanOK(plan))return "Use two to five supported apps or finish with review my tasks. A focus timer is optional.";
                if(!entries.ContainsKey(key)&&entries.Count>=30)return "Please delete a routine first.";
                summary=(entries.ContainsKey(key)?"Replace ":"Save ")+key+" with "+plan;
                copy[key]=plan;
            }
            pending=copy;
            expires=DateTime.UtcNow.AddSeconds(60);
            return summary+". Say confirm routine or cancel routine within one minute.";
        }
    }
    static string SplitDailyReminder(ref string command){
        var m=Regex.Match(command,@" and (remind me to (?:drink water|wind down|stretch) in (?:[1-9]|[1-9][0-9]|1[0-7][0-9]|180) minutes?)$");
        if(!m.Success)return null;
        command=command.Substring(0,m.Index);
        return m.Groups[1].Value;
    }
    static void CheckRoutines(){
        string path=Path.Combine(Path.GetTempPath(),Guid.NewGuid()+".json"), cmd;
        try{
            var book=new RoutineBook(path);
            if(!book.Handles("Start interview preparation.") || book.Resolve("Set up my coding environment",out cmd)!=null || cmd!="open my project and github")throw new Exception("Preset failed");
            book.Resolve("When I say start my evening, open Gmail and Chess.",out cmd);
            if(book.Handles("start my evening"))throw new Exception("Unconfirmed change");
            book.Resolve("confirm routine",out cmd);
            book=new RoutineBook(path);
            if(book.Resolve("start my evening",out cmd)!=null || cmd!="open gmail and chess")throw new Exception("Reload failed");
            book.Resolve("When I say start unsafe, open gmail and delete files",out cmd);
            book.Resolve("confirm routine",out cmd);
            if(book.Handles("start unsafe"))throw new Exception("Unsafe routine");
            book.Resolve("delete routine start my evening",out cmd);
            book.Resolve("confirm routine",out cmd);
            if(new RoutineBook(path).Handles("start my evening"))throw new Exception("Delete failed");
        }finally{if(File.Exists(path))File.Delete(path);if(File.Exists(path+".v2"))File.Delete(path+".v2");}
    }
}
