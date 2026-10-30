import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest

ROOT = Path(__file__).resolve().parent

class SupervisorProcessTests(unittest.TestCase):
    def test_real_client_mcp_supervisor_controller_roundtrip(self):
        with tempfile.TemporaryDirectory() as directory:
            catalog = Path(directory) / 'tools.json'
            catalog.write_text(json.dumps([{'name':'service_status','description':'Scoped service status','inputSchema':{'type':'object','properties':{'service':{'type':'string'}},'required':['service']}}]))
            client = Path(directory) / 'client.py'
            client.write_text('''import json,os,subprocess,sys
print('client-noise-must-not-enter-controller',flush=True)
p=subprocess.Popen([sys.executable,'-m','korix_adapter','--socket',os.environ['KORIX_CONTROLLER_SOCKET'],'--catalog',sys.argv[1]],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
messages=[{'jsonrpc':'2.0','id':1,'method':'initialize','params':{'protocolVersion':'2025-06-18'}},{'jsonrpc':'2.0','method':'notifications/initialized'},{'jsonrpc':'2.0','id':2,'method':'tools/call','params':{'name':'service_status','arguments':{'service':'api'}}}]
out,err=p.communicate(''.join(json.dumps(x)+'\\n' for x in messages),timeout=5)
assert p.returncode==0,err
rows=[json.loads(x) for x in out.splitlines()]
assert rows[1]['result']['content'][0]['text']=='running',rows
''')
            p = subprocess.Popen([sys.executable,'-m','korix_adapter.supervisor','--timeout','8','--',sys.executable,str(client),str(catalog)],cwd=ROOT,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
            line = p.stdout.readline()
            self.assertEqual(json.loads(line),{'tool':'service_status','args':{'service':'api'}})
            p.stdin.write('{"ok":true,"output":"running"}\n');p.stdin.flush()
            out,err = p.communicate(timeout=10)
            self.assertEqual(p.returncode,0,err)
            self.assertEqual(out,'')
            self.assertIn('client-noise-must-not-enter-controller',err)

    def test_supervisor_uses_explicit_private_temp_root(self):
        with tempfile.TemporaryDirectory() as directory:
            env=dict(os.environ);env['TMPDIR']=directory
            source='import os;assert os.environ["KORIX_CONTROLLER_SOCKET"].startswith(os.environ["TMPDIR"]+os.sep)'
            p=subprocess.run([sys.executable,'-m','korix_adapter.supervisor','--timeout','2','--',sys.executable,'-c',source],cwd=ROOT,env=env,capture_output=True,text=True,timeout=3)
            self.assertEqual(p.returncode,0,p.stderr)
            self.assertEqual(os.listdir(directory),[])

    def test_client_deadline_is_bounded(self):
        started=time.monotonic()
        p=subprocess.run([sys.executable,'-m','korix_adapter.supervisor','--timeout','.1','--',sys.executable,'-c','import time;time.sleep(10)'],cwd=ROOT,capture_output=True,text=True,timeout=3)
        self.assertEqual(p.returncode,124,p.stderr)
        self.assertLess(time.monotonic()-started,3)

    def test_supervisor_termination_cleans_client_process_group(self):
        import signal
        with tempfile.TemporaryDirectory() as directory:
            pidfile=Path(directory)/'pid'
            child='import os,sys,time;open(sys.argv[1],"w").write(str(os.getpid()));time.sleep(10)'
            p=subprocess.Popen([sys.executable,'-m','korix_adapter.supervisor','--timeout','8','--',sys.executable,'-c',child,str(pidfile)],cwd=ROOT,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
            try:
                deadline=time.monotonic()+3
                while not pidfile.exists() and time.monotonic()<deadline:
                    time.sleep(.01)
                self.assertTrue(pidfile.exists())
                childpid=int(pidfile.read_text())
                p.terminate();out,err=p.communicate(timeout=3)
                self.assertEqual(p.returncode,128+signal.SIGTERM,err)
                with self.assertRaises(ProcessLookupError):os.kill(childpid,0)
            finally:
                if p.poll() is None:p.kill();p.communicate()

    def test_private_socket_does_not_accept_world_access(self):
        import socket
        with tempfile.TemporaryDirectory() as directory:
            path=str(Path(directory)/'untrusted.sock')
            s=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);s.bind(path);s.listen(1);os.chmod(path,0o666)
            catalog=Path(directory)/'tools.json';catalog.write_text('[]')
            try:
                p=subprocess.run([sys.executable,'-m','korix_adapter','--socket',path,'--catalog',str(catalog)],cwd=ROOT,capture_output=True,text=True,timeout=3)
                self.assertEqual(p.returncode,3,p.stderr)
            finally:s.close()

    def test_opencode_cap_mismatch_refuses_before_client(self):
        env=dict(os.environ);env['KORIX_MODEL_MAX_TOKENS']='100'
        p=subprocess.run([sys.executable,'-m','korix_adapter.supervisor','--opencode-catalog','/unused','--opencode-max-tokens','101','--',sys.executable,'-c','raise AssertionError("client started")'],cwd=ROOT,env=env,capture_output=True,text=True,timeout=3)
        self.assertEqual(p.returncode,3,p.stderr)

if __name__=='__main__':unittest.main()
