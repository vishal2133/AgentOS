using System;
using System.IO;
using System.Net.Http;
using System.Security.Cryptography;
using System.Text;
using System.Threading.Tasks;
using System.Windows.Forms;
using System.Text.RegularExpressions;

public sealed partial class JarvisWindow {
    readonly CheckBox rememberDevice=new CheckBox{Checked=true};
    readonly Button forgetDevice=new Button();
    readonly Timer renewalClock=new Timer{Interval=30000};
    readonly HttpClient deviceHttp=new HttpClient(new HttpClientHandler{UseProxy=false,AllowAutoRedirect=false}){
        BaseAddress=new Uri("http://127.0.0.1:18080/v1/desktop/"),Timeout=TimeSpan.FromSeconds(10)};
    bool remembered,restoring,resumeOnUnlock,startingSaved;
    DateTime renewAt;
    int retryCount;
    static string DevicePath(){return Path.Combine(Path.GetDirectoryName(SettingsPath()),"login.dpapi");}

    static string ReadDevice(string path){
        byte[] clear=ProtectedData.Unprotect(File.ReadAllBytes(path),null,DataProtectionScope.CurrentUser);
        try{
            string value=Encoding.ASCII.GetString(clear);
            if(!Regex.IsMatch(value,@"^aos_r_[a-zA-Z0-9_-]{43}\z"))throw new InvalidDataException();
            return value;
        }finally{Array.Clear(clear,0,clear.Length);}
    }
    static void SaveDevice(string path,string value){
        if(!Regex.IsMatch(value??"", @"^aos_r_[a-zA-Z0-9_-]{43}\z"))throw new InvalidDataException();
        Directory.CreateDirectory(Path.GetDirectoryName(path));
        byte[] clear=Encoding.ASCII.GetBytes(value);
        string temp=path+"."+Guid.NewGuid().ToString("N")+".tmp";
        try{
            File.WriteAllBytes(temp,ProtectedData.Protect(clear,null,DataProtectionScope.CurrentUser));
            if(File.Exists(path))File.Replace(temp,path,null);
            else File.Move(temp,path);
        }finally{
            Array.Clear(clear,0,clear.Length);
            if(File.Exists(temp))File.Delete(temp);
        }
    }
    static void CheckDeviceStorage(){
        string path=Path.Combine(Path.GetTempPath(),"jarvis-device-"+Guid.NewGuid().ToString("N"));
        try{
            foreach(char c in new[]{'a','b'}){
                string sample="aos_r_"+new string(c,43);
                SaveDevice(path,sample);
                if(ReadDevice(path)!=sample || Encoding.ASCII.GetString(File.ReadAllBytes(path)).Contains(sample))
                    throw new Exception("Remembered login storage check failed");
            }
            Console.WriteLine("Windows protected login storage and rotation passed.");
        }finally{if(File.Exists(path))File.Delete(path);}
    }
    void InstallDeviceLogin(){
        Place(this,rememberDevice,"Remember me and listen at startup",18,640,342,38);
        Place(this,forgetDevice,"Sign out and forget",366,642,186,34);
        forgetDevice.Click+=async delegate{await ForgetLogin();};
        startingSaved=File.Exists(DevicePath());
        renewalClock.Tick+=async delegate{await MaintainLogin();};
        renewalClock.Start();
    }
    // Keep the main form alive for tray callbacks without flashing it at login.
    bool initialVisibility=true;
    protected override void SetVisibleCore(bool value){
        if(value && initialVisibility){
            initialVisibility=false;
            if(startingSaved){
                if(!IsHandleCreated)CreateHandle();
                BeginInvoke((Action)(async delegate {await MaintainLogin();}));
                return;
            }
        }
        base.SetVisibleCore(value);
    }
    void AcceptDevice(Reply response){
        if(!Regex.IsMatch(response.token??"", @"^aos_d_[a-zA-Z0-9_-]{43}\z"))throw new InvalidDataException();
        SaveDevice(DevicePath(),response.refresh);
        token=response.token;
        remembered=true;
        startingSaved=false;
        retryCount=0;
        renewAt=DateTime.UtcNow.AddHours(7);
    }
    async Task<bool> DeviceRequest(bool revoke){
        using(var req=new HttpRequestMessage(HttpMethod.Post,revoke?"forget":"renew")){
            req.Headers.Authorization=new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer",ReadDevice(DevicePath()));
            req.Content=new StringContent("{}",Encoding.UTF8,"application/json");
            using(var res=await deviceHttp.SendAsync(req)){
                if((int)res.StatusCode==401)return false;
                res.EnsureSuccessStatusCode();
                if(!revoke)AcceptDevice(json.Deserialize<Reply>(await res.Content.ReadAsStringAsync()));
                return true;
            }
        }
    }
    async Task MaintainLogin(){
        if(closing || locked || busy || restoring || ticket!=null || polling || refreshingCalendar || speaker!=null)return;
        if(!startingSaved && !remembered)return;
        bool start=startingSaved || resumeOnUnlock;
        if(!start && DateTime.UtcNow<renewAt)return;
        if(!startingSaved && DateTime.UtcNow<renewAt){
            resumeOnUnlock=false;
            if(engine==null && token!=null){session.Restart();Listen();}
            return;
        }
        restoring=true;
        RefreshButtons();
        int before=generation;
        try{
            if(startingSaved)status.Text="Restoring your saved Jarvis login...";
            if(!await DeviceRequest(false)){
                File.Delete(DevicePath());
                remembered=startingSaved=resumeOnUnlock=false;
                token=null;
                if(!closing)ShowDraft("Saved sign-in expired. Enter your operator password once.");
                return;
            }
            if(!closing && !locked && before==generation && start && engine==null){
                resumeOnUnlock=false;
                session.Restart();Listen();
            }
        }catch(Exception){
            if(closing)return;
            if(++retryCount>=4){
                retryCount=0;
                startingSaved=remembered=resumeOnUnlock=false;
                token=null;
                ShowDraft("Could not restore Jarvis. Check the API and sign in again.");
            }else{
                status.Text="Cannot renew Jarvis yet. Retrying in 30 seconds.";
            }
        }finally{restoring=false;if(!closing)RefreshButtons();}
    }
    async Task ForgetLogin(){
        if(restoring || busy || locked || closing)return;
        restoring=true;
        startingSaved=resumeOnUnlock=false;
        InvalidatePreview();ShowDraft("Signing out...");
        string old=token;
        token=null;
        rememberDevice.Checked=false;
        password.Clear();input.Clear();output.Clear();announcements.Clear();
        daily.Reset();
        bool failed=false;
        try{
            if(File.Exists(DevicePath()))await DeviceRequest(true);
            if(old!=null && !remembered){
                using(var req=new HttpRequestMessage(HttpMethod.Post,"auth/logout")){
                    req.Headers.Authorization=new System.Net.Http.Headers.AuthenticationHeaderValue("Bearer",old);
                    using(var res=await http.SendAsync(req)){failed=!res.IsSuccessStatusCode;}
                }
            }
        }catch(Exception){failed=true;}
        finally{
            remembered=false;
            restoring=false;
            if(!closing){
                status.Text=failed?"Local sign-in removed. Could not confirm server revocation.":"Signed out. Automatic login disabled.";
                RefreshButtons();
            }
        }
        try{File.Delete(DevicePath());}
        catch(Exception){status.Text="Unable to remove saved sign-in. Retry Sign out and forget.";}
        if(!closing)RefreshButtons();
    }
}
