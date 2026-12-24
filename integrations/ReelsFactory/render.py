import json, sys, subprocess, os, shutil, time
from pathlib import Path
import renderlink, video_export

def run(*args):
    subprocess.run(list(map(str,args)),check=True)

def render(job,folder):
    os.chdir(folder)
    ff=shutil.which('ffmpeg')
    if not ff:
        import imageio_ffmpeg
        ff=imageio_ffmpeg.get_ffmpeg_exe()
    shape=job['shape']
    w,h,W,H={'Portrait':(288,512,1080,1920),'Wide':(512,288,1920,1080),'Square':(512,512,1080,1080)}[shape]
    if job.get('draft'): W,H=w,h
    clips=job.get('clips',[])
    prompts=[s.strip() for s in job['prompt'].splitlines() if s.strip()]
    if not clips and not prompts: raise ValueError('Enter a scene or choose clips')
    sec=int(job['seconds'])
    if sec not in (1,3,5): raise ValueError('Invalid duration')
    model=None
    if job.get('upscale','Off')!='Off':
        try:
            import upscale
            model=upscale.Lite() if job['upscale']=='Lite' else upscale.Onnx(job['onnx'])
        except ImportError as exc:
            raise RuntimeError('Run Export tools again for AI dependencies.') from exc
        if job.get('draft'):raise ValueError('Select HD for AI enhancement.')
        print('AI upscaler loaded',model.scale,'x',flush=True)
    if not clips:
        parts=[]
        for i,p in enumerate(prompts):
            parts.append(dict(part_number=i+1,text=p,layout='full_background',timing_seconds=sec,background_type='video',background_prompt=p))
        Path('02_script.json').write_text(json.dumps(dict(project_name=Path.cwd().name,language='en',total_duration_seconds=sec*len(parts),parts=parts),indent=2))
        for i,p in enumerate(prompts):
            print('Generating scene',i+1,'of',len(prompts),flush=True)
            engine=renderlink.route(job)
            print('Selected',engine,flush=True)
            if engine=='Windows':
                clips.append(renderlink.render_scene(job,p,i,w,h,sec))
                continue
            if not shutil.which('mlx_video.ltx_2.generate'):
                raise RuntimeError('Install the Mac MLX engine or select Windows with RenderLink online.')
            out=f'generated{i}.mp4'
            args=['mlx_video.ltx_2.generate','--pipeline','distilled','--model-repo','prince-canuma/LTX-2.3-distilled','--prompt',p,'-W',str(320 if w==288 else w),'-H',str(320 if h==288 else h),'-n',str(24*sec+1),'--seed',str(int(job.get('seed',42))),'-o',out]
            if job.get('image'): args+=['--image',job['image']]
            if job.get('audio'): args+=['--audio']
            run(*args)
            clips.append(str(Path(out).resolve()))
    filt=f'scale={W}:{H}:force_original_aspect_ratio=increase,crop={W}:{H},setsar=1,fps=30,format=yuv420p'
    files=[]
    if model or job.get('music') or not video_export.silent_export(ff,clips,filt):
        for i,c in enumerate(clips):
            print('Preparing clip',i+1,'of',len(clips),flush=True)
            name=f'clip{i}.mp4'
            temp=f'video{i}.mp4'
            if model:
                video_export.encode_ai(ff,c,temp,model,filt)
            else:
                run(ff,'-loglevel','error','-i',c,'-map','0:v:0','-an','-vf',filt,
                    '-c:v','libx264','-preset','veryfast',temp)
            video_export.mux_audio(ff,temp,c,name)
            files.append('file '+name)
        Path('list.txt').write_text('\n'.join(files))
        joined='joined.mp4' if job.get('music') else 'Reel.mp4'
        run(ff,'-loglevel','error','-f','concat','-i','list.txt','-c','copy','-movflags','+faststart',joined)
        if job.get('music'):
            video_export.mux_audio(ff,joined,job['music'],'Reel.mp4')
    run(ff,'-loglevel','error','-i','Reel.mp4','-frames:v','1','Cover.jpg')
    for i in range(len(files)): Path(f'clip{i}.mp4').unlink()
    Path('Reel.mp4').rename('Final.mp4')
    print(Path('Final.mp4').resolve(),flush=True)

if __name__=='__main__':
    job=json.loads(Path(sys.argv[1]).read_text())
    folder=Path.home()/'Movies'/'Reels Factory'/time.strftime('%Y%m%d-%H%M%S')
    folder.mkdir(parents=True)
    (folder/'project.json').write_text(json.dumps(job,indent=2))
    render(job,folder)
