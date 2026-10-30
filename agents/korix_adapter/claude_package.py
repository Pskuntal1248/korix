"""Offline pinned operator-provided official Claude runtime image context.

No vendor redistribution/download/install or provider key. Operator supplies
runtime under its distribution terms and immutable compatible base image.
"""
import argparse,hashlib,json,re,shutil,tempfile
from pathlib import Path
from .control import load_bounded
from .native import catalog_names

def prepare(binary,sha256,catalog,base,destination,max_turns=100,seconds=1800,reply_tokens=32000):
 binary=Path(binary).absolute();destination=Path(destination).absolute()
 if any(p.is_symlink() for p in [binary,*binary.parents]) or not binary.is_file() or not re.fullmatch('[a-f0-9]{64}',sha256):raise ValueError('pinned unmodified operator runtime required')
 if hashlib.sha256(binary.read_bytes()).hexdigest()!=sha256:raise ValueError('runtime hash mismatch')
 if not re.fullmatch('[a-z0-9][a-z0-9./:_-]*@sha256:[a-f0-9]{64}',base) or destination.exists() or not 1<=max_turns<=100 or not 1<=seconds<=1800 or not 1<=reply_tokens<=65536:raise ValueError('explicit immutable compatible base and runtime bounds required')
 tools=load_bounded(catalog);catalog_names(tools);modules=Path(__file__).resolve().parent
 with tempfile.TemporaryDirectory(prefix='.claude-context-',dir=destination.parent) as d:
  root=Path(d)/'context';root.mkdir();shutil.copyfile(binary,root/'claude');(root/'claude').chmod(0o555)
  shutil.copytree(modules,root/'korix_adapter',ignore=shutil.ignore_patterns('__pycache__','*.pyc'))
  (root/'tools.json').write_text(json.dumps(tools,separators=(',',':')))
  command=['python3','-m','korix_adapter.supervisor','--timeout',str(seconds),'--claude-catalog','/opt/korix/tools.json','--controller-generation','--opencode-max-tokens',str(reply_tokens),'--anthropic-native','--','python3','-m','korix_adapter.claude_launch','--binary','/opt/korix/claude','--sha256',sha256,'--catalog','/opt/korix/tools.json','--max-turns',str(max_turns)]
  (root/'launch.py').write_text('import os,sys\nfrom korix_adapter.claude_profile import launch_args\nentry='+repr(command)+'\nentry=launch_args(entry,os.environ)\nos.execv(sys.executable,entry)\n')
  (root/'Dockerfile').write_text('\n'.join(['# Operator-supplied official runtime; preserve its applicable terms','FROM '+base,'ENV PYTHONPATH=/opt/korix PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work','COPY --chmod=0555 claude /opt/korix/claude','COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter','COPY --chmod=0444 tools.json launch.py /opt/korix/','WORKDIR /work','USER 65534:65534','CMD '+json.dumps(['python3','/opt/korix/launch.py']),'']))
  (root/'manifest.json').write_text(json.dumps({'client':'official-Claude-native-controller','binary_sha256':sha256,'base':base,'actual_docker_verified':False,'actual_provider_verified':False,'vendor_terms_apply':True,'max_turns':max_turns,'seconds':seconds,'reply_tokens':reply_tokens},indent=2)+'\n');root.rename(destination)
 return destination

def main():
 p=argparse.ArgumentParser()
 for n in ['binary','sha256','catalog','base','destination']:p.add_argument('--'+n,required=True)
 p.add_argument('--max-turns',type=int,default=100);p.add_argument('--seconds',type=int,default=1800);p.add_argument('--reply-tokens',type=int,required=True);prepare(**vars(p.parse_args()))
if __name__=='__main__':main()
