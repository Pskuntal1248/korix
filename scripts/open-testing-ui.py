# Owner-local history viewer. No inference, onboarding or run submission.
import argparse,json,os,pathlib,shutil,socket,subprocess,tempfile,time,urllib.request,webbrowser
p=argparse.ArgumentParser(description='Open Korix testing UI on existing history; no experiments registered')
p.add_argument('--history',required=True)
a=p.parse_args()
root=pathlib.Path(__file__).resolve().parents[1]
history=pathlib.Path(a.history).expanduser().resolve(strict=True)
if not history.is_dir() or pathlib.Path(a.history).is_symlink():raise SystemExit('STOP: existing real history directory required')
# Never place a private server/token/config in the app build context.
work=pathlib.Path(tempfile.mkdtemp(prefix='korix-ui-'));os.chmod(work,0o700)
config=work/'config.json';config.write_text(json.dumps({'experiments':[]}));os.chmod(config,0o600)
binary=work/'korix'
subprocess.run(['go','build','-o',str(binary),'./cmd/korix'],cwd=root,check=True)
with socket.socket() as s:s.bind(('127.0.0.1',0));port=s.getsockname()[1]
base='http://127.0.0.1:'+str(port)
token=work/'token'
server=subprocess.Popen([str(binary),'serve','--config',str(config),'--history',str(history),'--token-file',str(token),'--listen','127.0.0.1:'+str(port)],cwd=root)
try:
 for unused in range(100):
  if server.poll() is not None:raise SystemExit('STOP: local server exited, no browser opened')
  if token.exists():
   try:
    with urllib.request.urlopen(base+'/',timeout=1) as response:
     if response.status==200:break
   except OSError:pass
  time.sleep(.1)
 else:raise SystemExit('STOP: UI startup not confirmed')
 if shutil.which('pbcopy'):
  with token.open('rb') as f:subprocess.run(['pbcopy'],stdin=f,check=True)
  print('Local API token copied to your clipboard. Paste it in the UI, not into chat.',flush=True)
 else:print('Read the local API token privately from:',token,flush=True)
 print('History-only UI:',base,'\nNo experiments registered. No model call or new paid allowance. Ctrl-C stops the viewer.',flush=True)
 webbrowser.open(base+'/')
 server.wait()
except KeyboardInterrupt:pass
finally:
 if server.poll() is None:
  server.terminate()
  try:server.wait(timeout=95)
  except subprocess.TimeoutExpired:print('STOP: graceful shutdown unconfirmed; server not force-killed',flush=True)
 print('Private UI files retained:',work,flush=True)
