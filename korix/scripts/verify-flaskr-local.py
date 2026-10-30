#!/usr/bin/env python3
"""Unpaid local app/controller-oracle check. No Docker, model, or API proof."""
import base64,re,hashlib,json,os,pathlib,shutil,socket,subprocess,sys,tempfile,time,urllib.request
root=pathlib.Path(__file__).resolve().parents[1]/'test/flaskr-model'
profile=json.loads((root/'profile.yaml').read_text())
command=next(x['run'] for x in profile['checks'] if x['id']=='ordering-data')
original={str(p.relative_to(root/'app')):hashlib.sha256(p.read_bytes()).hexdigest() for p in (root/'app').rglob('*') if p.is_file() and '__pycache__' not in str(p)}
with socket.socket() as sock:
    sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
# Same authored command/quoting, with only loopback port rebased for local test.
encoded=re.search(r"b64decode\('([^']+)'\)",command).group(1)
body=base64.b64decode(encoded).replace(b'127.0.0.1:8080',f'127.0.0.1:{port}'.encode())
command=command.replace(encoded,base64.b64encode(body).decode())
with tempfile.TemporaryDirectory(prefix='korix-flaskr-local-') as temp:
    app=pathlib.Path(temp)/'app';shutil.copytree(root/'app',app)
    healthy=(app/'flaskr/blog.py').read_bytes()
    for stage in ['baseline','injected','restored']:
        (app/'flaskr/blog.py').write_bytes((root/'fixtures/broken-blog.py').read_bytes() if stage=='injected' else healthy)
        with (pathlib.Path(temp)/(stage+'.log')).open('w') as log:
            process=subprocess.Popen([sys.executable,'start.py'],cwd=app,env={**os.environ,'PYTHONDONTWRITEBYTECODE':'1','TEST_PORT':str(port)},stdout=log,stderr=log)
            try:
                for _ in range(100):
                    try:
                        urllib.request.urlopen(f'http://127.0.0.1:{port}/hello',timeout=.2);break
                    except Exception:
                        if process.poll() is not None:raise RuntimeError('app startup failed')
                        time.sleep(.05)
                check=subprocess.run(['sh','-c',command],capture_output=True,text=True)
                assert (check.returncode!=0)==(stage=='injected'),(stage,check.stdout,check.stderr)
                print(stage, 'expected FAIL' if check.returncode else 'PASS')
            finally:
                process.terminate();process.wait(timeout=5)
after={str(p.relative_to(root/'app')):hashlib.sha256(p.read_bytes()).hexdigest() for p in (root/'app').rglob('*') if p.is_file() and '__pycache__' not in str(p)}
assert original==after,'fixture app changed'
print('Fixed profile command verified on baseline, actual ordering fault and restored app; original source unchanged. No Docker/model/API execution.')
