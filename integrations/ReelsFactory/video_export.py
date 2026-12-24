"""Stream decoded frames to one local model and preserve source audio timing at export."""
import subprocess as sp
from pathlib import Path

def encode_ai(ff,clip,target,model,filt):
    from upscale import enhance,np
    decode=[ff,'-nostdin','-loglevel','error','-xerror','-i',clip,'-map','0:v:0','-vf','fps=30',
            '-f','image2pipe','-vcodec','ppm','-']
    enc=None
    with sp.Popen(decode,stdout=sp.PIPE) as dec:
        try:
            count=0
            while True:
                magic=dec.stdout.readline()
                if not magic:break
                if magic!=b'P6\n':raise ValueError('Unexpected FFmpeg frame')
                w,h=map(int,dec.stdout.readline().split())
                if dec.stdout.readline()!=b'255\n' or w*h>4500000:
                    raise ValueError('Use an SDR clip up to 4.5 megapixels per frame.')
                rgb=np.frombuffer(dec.stdout.read(w*h*3),dtype='uint8').reshape(h,w,3)
                if enc is None:
                    size=(h,w)
                    cmd=[ff,'-nostdin','-loglevel','error','-f','rawvideo','-pix_fmt','rgb24',
                         '-s',f'{w*model.scale}x{h*model.scale}','-r','30','-i','pipe:0',
                         '-vf',filt,'-an','-c:v','libx264','-preset','veryfast',target]
                    enc=sp.Popen(cmd,stdin=sp.PIPE)
                if (h,w)!=size:raise ValueError('Clip resolution changed midstream.')
                enc.stdin.write(enhance(rgb,model).tobytes())
                count+=1
                if count%30==0:print('AI frames processed',count,flush=True)
            if dec.wait() or not count:raise RuntimeError('Could not decode video.')
            enc.stdin.close()
            if enc.wait():raise RuntimeError('Could not encode enhanced video.')
        finally:
            if dec.poll() is None:dec.kill()
            if enc is not None:
                if enc.poll() is None:enc.kill()
                enc.wait()
                if not enc.stdin.closed:enc.stdin.close()

def has_audio(ff,clip):
    return b'Audio:' in sp.run([ff,'-i',clip],capture_output=True).stderr

def silent_export(ff,clips,filt):
    # Each input has a separate decoder. Normalize timestamps before concat.
    if not 1<=len(clips)<=8 or any(has_audio(ff,c) for c in clips):return False
    args=[ff,'-nostdin','-loglevel','error']
    for c in clips:args+=['-i',c]
    graph=''.join(f'[{i}:v:0]{filt},setpts=PTS-STARTPTS[v{i}];' for i in range(len(clips)))
    graph+=''.join(f'[v{i}]' for i in range(len(clips)))+f'concat=n={len(clips)}:v=1:a=0[out]'
    # Concat uses a microsecond time base. Give the last MP4 sample a full
    # frame duration, matching the 30 fps normalization in render.py.
    args+=['-filter_complex',graph,
           '-map','[out]','-an','-r','30','-fps_mode','cfr','-c:v','libx264',
           '-preset','veryfast','-movflags','+faststart','Reel.mp4']
    if sp.run(args).returncode:
        Path('Reel.mp4').unlink(missing_ok=True)
        return False
    return True


def mux_audio(ff,video,source,dest):
    # Encoded at exactly 30 fps. Count packets without decoding the video again.
    report=sp.check_output([ff,'-loglevel','error','-i',video,'-map','0:v:0','-c:v','copy',
                            '-progress','pipe:1','-f','null','-']).decode()
    frames=int([v for v in report.splitlines() if v.startswith('frame=')][-1].split('=')[1])
    audio=['-i',source] if has_audio(ff,source) else ['-f','lavfi','-i','anullsrc=r=48000:cl=stereo']
    sp.run([ff,'-loglevel','error','-i',video,*audio,'-map','0:v:0','-map','1:a:0',
            '-c:v','copy','-c:a','aac','-ar','48000','-ac','2','-af','apad',
            '-t',str(frames/30),'-movflags','+faststart',dest],check=True)
    Path(video).unlink()
