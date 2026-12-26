using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Text.RegularExpressions;
using System.Threading.Tasks;

public sealed partial class JarvisWindow {
    string previousAgentRun, scheduleTicket;
    static bool AgentRequest(string text) {
        string command=RequestText(text).TrimEnd('.','!','?');
        if(Regex.IsMatch(command,@"^(?:ask me\b|give me (?:some )?interview questions\b)",RegexOptions.IgnoreCase))return false;
        return Regex.IsMatch(command,
            @"^(?:(?:ask|consult|message|talk to|speak to|follow up)[, :]+|(?:run|start|execute)\s+.*\bworkflow\b|(?:list (?:my )?(?:agents|workflows|agent schedules)|what (?:agents|workflows) do i have|confirm schedule)$|schedule (?:my |a |an )?(?:daily |weekly )?(?:tech news|technology news|news|technology briefing|jobs|job alerts|remote jobs|job search|interview questions|interview practice|learning report)\b|(?:read|play|check|summarize|tell me|give me|show me)(?: out)?(?: me)?(?: my| the)?(?: latest| last| today['\u2019]?s| last week['\u2019]?s)? (?:agent report|report|tech news|technology news|news|technology briefing|tech briefing|job opportunities|jobs|job|interview practice|interview questions|interview report|learning report|weekly learning report|weekly report)\b)",
            RegexOptions.IgnoreCase);
    }
    static string SpokenAgentText(string answer) {
        var cleaned=Regex.Replace(answer,@"https?://\S+|\[(?:K|W)?\d+(?: p\.\d+| line \d+)?\]|[\x60*#]+"," ");
        return Regex.Replace(cleaned,@"\s+"," ").Trim();
    }
    async Task ReadAgentText(string answer){
        output.Text=answer;
        status.Text="Speaking. Say Jarvis stop to skip.";
        var text=SpokenAgentText(answer);
        var pieces=new Queue<string>();
        while(text.Length>0){
            int count=Math.Min(300,text.Length);
            if(count<text.Length){
                int boundary=text.LastIndexOfAny(new char[]{'.','?','!'},count-1,count);
                if(boundary<80)boundary=text.LastIndexOf(' ',count-1,count);
                if(boundary>=0)count=boundary+1;
            }
            pieces.Enqueue(text.Substring(0,count));
            text=text.Substring(count).TrimStart();
        }
        if(pieces.Count>0)await Speak(pieces.Dequeue(),()=>Task.FromResult(pieces.Count>0?pieces.Dequeue():null));
        await Task.Delay(EchoGuardMs);
    }
    async Task<bool> AgentCommand(string command,Process child,bool automatic=false){
        int original=generation;
        string confirmation=scheduleTicket;
        scheduleTicket=null;
        deadline.Stop();
        status.Text="Checking AgentOS locally. Microphone off.";
        var reply=await Call("desktop/agents",new{automatic=automatic,command=RequestText(command),requestID=Guid.NewGuid().ToString(),previous=previousAgentRun,ticket=confirmation});
        if(original!=generation||locked||closing)return true;
        if(automatic && reply.status=="general"){
            previousAgentRun=null;
            return false;
        }
        string run=reply.run_id;
        if(!String.IsNullOrEmpty(run)){
            status.Text=(String.IsNullOrEmpty(reply.route)?"AgentOS":reply.route)+" is working. Open Chat for details.";
            var timer=Stopwatch.StartNew();
            while(timer.Elapsed.TotalSeconds<120){
                await Task.Delay(1200);
                if(original!=generation||locked||closing)return true;
                reply=await Call("desktop/agents",new{poll=run});
                if(original!=generation||locked||closing)return true;
                if(!String.IsNullOrWhiteSpace(reply.answer))break;
            }
            previousAgentRun=reply.status=="completed"?run:null;
            if(String.IsNullOrWhiteSpace(reply.answer))reply.answer="Still working. Check AgentOS Chat for the final answer.";
        }
        await ReadAgentText(reply.answer??"I couldn't find an answer.");
        if(original!=generation||locked||closing)return true;
        if(!skipped)scheduleTicket=reply.ticket;
        if(child!=null && child==engine)Resume(child,false);
        else status.Text=scheduleTicket!=null?"Type confirm schedule or cancel.":"Finished.";
        return true;
    }
    async Task<bool> VoiceAgentCommand(Process child,string command,bool automatic=false){
        busy=true;RefreshButtons();
        try{return await AgentCommand(command,child,automatic);}
        catch(Exception){
            if(!closing && !locked && engine==child){
                scheduleTicket=null;
                RecoverVoice("AgentOS request interrupted. Check Chat or Schedules before retrying.");
            }
            return true;
        }finally{busy=false;if(!closing)RefreshButtons();}
    }
}
