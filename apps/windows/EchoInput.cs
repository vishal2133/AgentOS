using System;
using System.Collections.Concurrent;
using System.IO;
using System.Runtime.InteropServices;
using System.Threading;

// Bounded PCM stream for Windows speech. The default constructor uses the
// Windows Voice Capture DSP. Caption streams only consume supplied PCM.
internal sealed class EchoInput : Stream {
    [StructLayout(LayoutKind.Sequential)]
    struct Key { public Guid group; public int id; }
    [StructLayout(LayoutKind.Explicit,Size=24)]
    struct Value { [FieldOffset(0)] public short type; [FieldOffset(8)] public int number; }
    [ComImport, Guid("886d8eeb-8cf2-4446-8d02-cdba1dbdcf99"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
    interface Properties {
        void Count(); void At(); void Get();
        void Set(ref Key key,ref Value value);
    }
    [StructLayout(LayoutKind.Sequential,Pack=2)]
    struct Wave {
        public short tag,channels;
        public int rate,bytes;
        public short align,bits,extra;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct Media {
        public Guid major,sub;
        public int fixedSize,compressed,size;
        public Guid format;
        public IntPtr owner;
        public int length;
        public IntPtr data;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct Output {
        public IntPtr buffer;
        public int flags;
        public long timestamp,duration;
    }
    [ComImport, Guid("d8ad0f58-5494-4102-97c5-ec798e59bcf4"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
    interface Dmo {
        // Unused IMediaObject slots must retain their vtable order.
        void Streams(); void InInfo(); void OutInfo(); void InType(); void OutType(); void SetIn();
        void SetOutputType(int index,ref Media media,int flags);
        void CurrentIn(); void CurrentOut(); void InSize(); void OutSize();
        void GetLatency(); void SetLatency(); void Flush(); void Discontinuity();
        void AllocateStreamingResources();
        void FreeStreamingResources();
        void InputStatus(); void ProcessInput();
        [PreserveSig] int ProcessOutput(int flags,int count,ref Output output,out int status);
    }
    readonly BlockingCollection<byte[]> audio=new BlockingCollection<byte[]>(15);
    volatile bool stopped;
    Exception failure;
    volatile string stage="start";
    byte[] current;
    int offset;
    // SAPI queries length and position even for a non-seekable live stream.
    readonly long length=32000L*3600;
    internal volatile int BytesRead;
    internal static EchoInput ForCaptions(){return new EchoInput(false);}
    private EchoInput(bool unused){}
    internal bool Push(byte[] block){return !stopped && audio.TryAdd(block);}
    internal void Finish(){audio.CompleteAdding();}
    internal EchoInput(byte[] testPcm){
        length=testPcm.Length;
        // Exercise fragmented PCM delivery with the same consumer as live input.
        int size=(testPcm.Length+13)/14;
        for(int i=0;i<testPcm.Length;i+=size){
            var block=new byte[Math.Min(size,testPcm.Length-i)];
            Array.Copy(testPcm,i,block,0,block.Length);
            audio.Add(block);
        }
        audio.CompleteAdding();
    }
    // The capture DSP waits for an active render endpoint. Prime it with
    // silence while Jenny renders. SoundPlayer replaces this with the reply.
    static System.Media.SoundPlayer PrimeOutput(){
        var wave=new MemoryStream();
        var writer=new BinaryWriter(wave);
        writer.Write(System.Text.Encoding.ASCII.GetBytes("RIFF"));
        writer.Write(32036);
        writer.Write(System.Text.Encoding.ASCII.GetBytes("WAVEfmt "));
        writer.Write(16);
        writer.Write((short)1);
        writer.Write((short)1);
        writer.Write(16000);
        writer.Write(32000);
        writer.Write((short)2);
        writer.Write((short)16);
        writer.Write(System.Text.Encoding.ASCII.GetBytes("data"));
        writer.Write(32000);
        writer.Write(new byte[32000]);
        wave.Position=0;
        var player=new System.Media.SoundPlayer(wave);
        player.PlayLooping();
        return player;
    }
    System.Media.SoundPlayer primer;
    public EchoInput(){
        primer=PrimeOutput();
        Thread.Sleep(200); // Allow Windows to activate the render endpoint.
        var thread=new Thread(Capture){IsBackground=true,Name="Jarvis echo cancellation"};
        thread.SetApartmentState(ApartmentState.MTA);
        thread.Start();
        if(!audio.TryTake(out current,1800)){
            Dispose();
            throw new IOException("Windows echo cancellation unavailable at "+stage,failure);
        }
    }
    void Capture(){
        Dmo dsp=null;
        bool allocated=false;
        IntPtr format=IntPtr.Zero,buffer=IntPtr.Zero;
        var sink=new JarvisPcmBuffer();
        try{
            stage="activation";
            dsp=(Dmo)Activator.CreateInstance(Type.GetTypeFromCLSID(new Guid("745057c7-f353-4f2d-a7ee-58434477730e")));
            var key=new Key{group=new Guid("6f52c567-0360-4bd2-9617-ccbf1421c939"),id=2};
            var mode=new Value{type=3,number=0}; // VT_I4, SINGLE_CHANNEL_AEC
            stage="mode";
            ((Properties)dsp).Set(ref key,ref mode);
            key.id=3;
            var source=new Value{type=11,number=-1}; // VT_BOOL
            stage="source";
            ((Properties)dsp).Set(ref key,ref source);
            var wave=new Wave{tag=1,channels=1,rate=16000,bytes=32000,align=2,bits=16};
            format=Marshal.AllocCoTaskMem(Marshal.SizeOf(wave));
            Marshal.StructureToPtr(wave,format,false);
            var media=new Media{major=new Guid("73647561-0000-0010-8000-00aa00389b71"),
                sub=new Guid("00000001-0000-0010-8000-00aa00389b71"),
                format=new Guid("05589f81-c356-11ce-bf01-00aa0055595a"),
                fixedSize=1,size=2,data=format,length=Marshal.SizeOf(wave)};
            stage="format";
            dsp.SetOutputType(0,ref media,0);
            stage="buffer";
            buffer=Marshal.GetComInterfaceForObject(sink,typeof(IJarvisMediaBuffer));
            stage="allocation";
            dsp.AllocateStreamingResources();
            allocated=true;
            stage="capture";
            int empty=0;
            while(!stopped){
                var output=new Output{buffer=buffer};
                sink.SetLength(0);
                int status;
                int hr=dsp.ProcessOutput(0,1,ref output,out status);
                if(hr<0)Marshal.ThrowExceptionForHR(hr);
                if(sink.Length>0){
                    empty=0;
                    var chunk=new byte[sink.Length];
                    Marshal.Copy(sink.Data,chunk,0,chunk.Length);
                    if(!audio.TryAdd(chunk))break;
                }else if(++empty>200)break;
                if(output.flags>=0 || sink.Length==0)Thread.Sleep(10);
            }
        }catch(Exception error){failure=error;DebugFailure(error);}
        finally{
            audio.CompleteAdding();
            if(allocated)try{dsp.FreeStreamingResources();}catch(COMException error){DebugFailure(error);}
            if(dsp!=null)Marshal.ReleaseComObject(dsp);
            if(buffer!=IntPtr.Zero)Marshal.Release(buffer);
            if(format!=IntPtr.Zero)Marshal.FreeCoTaskMem(format);
            sink.Dispose();
        }
    }
    static void DebugFailure(Exception error){
        System.Diagnostics.Trace.WriteLine("Windows echo input: "+error.Message);
    }
    public override int Read(byte[] bytes,int start,int count){
        if(stopped || count==0)return 0;
        // A short read can signal EOF to SAPI. Combine DSP packets.
        int copied=0;
        while(!stopped && copied<count && BytesRead<length){
            if(current==null || offset==current.Length){
                offset=0;
                if(!audio.TryTake(out current,1500))break;
            }
            int n=Math.Min(count-copied,current.Length-offset);
            Array.Copy(current,offset,bytes,start+copied,n);
            offset+=n;
            copied+=n;
            BytesRead+=n;
        }
        return copied;
    }
    protected override void Dispose(bool disposing){
        stopped=true;
        if(disposing && primer!=null){
            primer.Stop();
            primer.Stream.Dispose();
            primer.Dispose();
            primer=null;
        }
        base.Dispose(disposing);
    }
    public override bool CanRead{get{return true;}}
    public override bool CanWrite{get{return false;}}
    public override bool CanSeek{get{return false;}}
    public override long Length{get{return length;}}
    public override long Position{get{return BytesRead;}set{throw new NotSupportedException();}}
    public override long Seek(long pos,SeekOrigin origin){
        if((origin==SeekOrigin.Current && pos==0) || (origin==SeekOrigin.Begin && pos==BytesRead))return BytesRead;
        throw new NotSupportedException();
    }
    public override void SetLength(long size){throw new NotSupportedException();}
    public override void Write(byte[] b,int i,int n){throw new NotSupportedException();}
    public override void Flush(){}
}

[ComVisible(true),Guid("59eff8b9-938c-4a26-82f2-95cb84cdc837"),InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
public interface IJarvisMediaBuffer {
    void SetLength(int length);
    void GetMaxLength(out int length);
    void GetBufferAndLength(IntPtr data,IntPtr length);
}
[ComVisible(true),ClassInterface(ClassInterfaceType.None)]
public sealed class JarvisPcmBuffer : IJarvisMediaBuffer, IDisposable {
    const int Capacity=32000;
    internal IntPtr Data=Marshal.AllocCoTaskMem(Capacity);
    internal int Length;
    public void SetLength(int n){
        if(n<0 || n>Capacity)throw new ArgumentOutOfRangeException();
        Length=n;
    }
    public void GetMaxLength(out int n){n=Capacity;}
    public void GetBufferAndLength(IntPtr data,IntPtr length){
        if(data!=IntPtr.Zero)Marshal.WriteIntPtr(data,Data);
        if(length!=IntPtr.Zero)Marshal.WriteInt32(length,Length);
    }
    public void Dispose(){if(Data!=IntPtr.Zero)Marshal.FreeCoTaskMem(Data);Data=IntPtr.Zero;}
}
