"""Container-local client supervisor. Not a vendor compatibility claim.

Controller stdin/stdout remain private. Client stdout/stderr go to supervisor
stderr, never the controller channel. Local MCP subprocesses can reach only the
one private Unix socket; controller policy and shared accounting remain final.
An optional strict local Chat Completions bridge reaches the same controller.
Other provider protocols remain unsupported.
"""
import argparse
import json
import os
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
from .channel import Channel, MAX_LINE

def require_wait_identity():
    # WNOWAIT retains the direct child identity until group cleanup is done.
    for name in ('waitid','P_PID','WEXITED','WNOHANG','WNOWAIT'):
        if not hasattr(os,name) or (name=='waitid' and not callable(os.waitid)):raise ValueError('non-reaping child observation unavailable')
    if signal.getsignal(signal.SIGCHLD)==signal.SIG_IGN:
        raise ValueError('child status must not be automatically reaped')
    try:os.waitid(os.P_PID,os.getpid(),os.WEXITED|os.WNOHANG|os.WNOWAIT)
    except ChildProcessError:pass
    else:raise ValueError('unexpected child identity probe')

def observe_child(child,timeout):
    deadline=time.monotonic()+timeout
    while True:
        status=os.waitid(os.P_PID,child.pid,os.WEXITED|os.WNOHANG|os.WNOWAIT)
        if status is not None:
            return status.si_status if status.si_code==os.CLD_EXITED else -status.si_status
        remaining=deadline-time.monotonic()
        if remaining<=0:raise subprocess.TimeoutExpired(child.args,timeout)
        time.sleep(min(.01,remaining))

def stop_child_group(child):
    # No poll()/wait()/communicate() precedes this signal. Even an exited
    # leader remains our unreaped child, so its numeric identity cannot reuse.
    try:os.killpg(child.pid,signal.SIGKILL)
    except ProcessLookupError:pass
    finally:child.wait(timeout=5)

class Supervisor:
    def __init__(self, channel, directory,defer_native_submit=False):
        self.channel = channel
        self.defer_native_submit=defer_native_submit;self.native_submit_requested=False;self.native_route_failed=False;self.native_inflight=0
        self.path = os.path.join(directory, 'controller.sock')
        self.socket = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.socket.bind(self.path)
        os.chmod(self.path, 0o600)
        self.socket.listen(4)
        self.socket.settimeout(.1)
        self.stopped = threading.Event()
        self.slots = threading.BoundedSemaphore(4)
        self.connections = set()
        self.lock = threading.Lock()
        self.threads = []

    def serve_client(self, connection):
        try:
            connection.settimeout(30)
            with connection.makefile('r', encoding='utf-8') as reader, connection.makefile('w', encoding='utf-8') as writer:
                while not self.stopped.is_set():
                    raw = reader.readline(MAX_LINE + 1)
                    if not raw:
                        return
                    if len(raw.encode()) > MAX_LINE or not raw.endswith('\n'):
                        return
                    req = json.loads(raw)
                    if not isinstance(req, dict) or set(req) != {'tool', 'args'}:
                        return
                    if self.defer_native_submit and req['tool']=='submit':
                        with self.lock:
                            if req['args'] or self.native_submit_requested:raise ValueError('one native completion only')
                            self.native_submit_requested=True
                        result={'ok':True,'output':'Local client completion recorded; final controller submission waits for settled client exit'}
                    else:
                        if self.defer_native_submit and req['tool']=='llm':
                            with self.lock:
                                if self.native_route_failed:raise RuntimeError('native route already failed')
                                self.native_inflight+=1
                            try:
                                result=self.channel.call(req['tool'],req['args'])
                                if result.get('ok') is not True:
                                    with self.lock:self.native_route_failed=True
                            except Exception:
                                with self.lock:self.native_route_failed=True
                                raise
                            finally:
                                with self.lock:self.native_inflight-=1
                        else:result = self.channel.call(req['tool'], req['args'])
                    writer.write(json.dumps(result, separators=(',', ':')) + '\n')
                    writer.flush()
        except (OSError, ValueError, RuntimeError):
            pass
        finally:
            with self.lock:
                self.connections.discard(connection)
            connection.close()
            self.slots.release()

    def serve(self):
        while not self.stopped.is_set():
            try:
                connection, _ = self.socket.accept()
            except socket.timeout:
                continue
            except OSError:
                return
            if not self.slots.acquire(blocking=False):
                connection.close()
                continue
            with self.lock:
                self.connections.add(connection)
            thread = threading.Thread(target=self.serve_client, args=(connection,), daemon=True)
            self.threads = [item for item in self.threads if item.is_alive()]
            self.threads.append(thread)
            thread.start()

    def close(self):
        self.stopped.set()
        self.socket.close()
        with self.lock:
            for connection in list(self.connections):
                try:
                    connection.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass
        for thread in self.threads:
            thread.join(timeout=.2)
        try:
            os.unlink(self.path)
        except FileNotFoundError:
            pass

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--timeout', type=float, default=300)
    parser.add_argument('--chat-catalog')
    parser.add_argument('--opencode-catalog')
    parser.add_argument('--copilot-catalog')
    parser.add_argument('--gemini-catalog')
    parser.add_argument('--codex-catalog')
    parser.add_argument('--claude-catalog')
    parser.add_argument('--anthropic-native',action='store_true')
    parser.add_argument('--controller-generation', action='store_true')
    parser.add_argument('--opencode-max-tokens',type=int)
    parser.add_argument('command', nargs=argparse.REMAINDER)
    args = parser.parse_args()
    command = args.command
    if command and command[0] == '--':
        command = command[1:]
    if not command or not 0 < args.timeout <= 3600:
        raise ValueError('bounded client command required')
    if (args.opencode_catalog or args.gemini_catalog or args.codex_catalog or args.claude_catalog) and int(os.environ.get('KORIX_MODEL_MAX_TOKENS','0'))!=args.opencode_max_tokens:
        raise ValueError('OpenCode reply cap differs from controller')
    if sum(bool(v) for v in (args.chat_catalog,args.opencode_catalog,args.copilot_catalog,args.gemini_catalog,args.codex_catalog,args.claude_catalog))>1:
        raise ValueError('choose one fixed bridge')
    if (args.gemini_catalog or args.codex_catalog or args.claude_catalog) and (not args.controller_generation or os.environ.get('KORIX_NATIVE_ENVELOPE')!='full-client'):
        raise ValueError('Gemini requires explicit full-client/controller generation mode')
    if args.copilot_catalog and not args.controller_generation:
        raise ValueError('explicit controller-generation mode required')
    if args.copilot_catalog:
        args.opencode_catalog=args.copilot_catalog
    if (args.opencode_catalog or args.gemini_catalog or args.codex_catalog or args.claude_catalog) and int(os.environ.get('KORIX_MODEL_MAX_TOKENS','0'))!=args.opencode_max_tokens:
        raise ValueError('reply cap differs from controller')
    if bool(args.opencode_catalog or args.gemini_catalog or args.codex_catalog or args.claude_catalog) != (args.opencode_max_tokens is not None):
        raise ValueError('OpenCode catalog and exact controller reply cap required')
    if args.anthropic_native and not args.claude_catalog:raise ValueError('nativeMessages requires fixed Claude catalog')
    require_wait_identity()
    closing = False
    def stop(signum, frame):
        if not closing:raise SystemExit(128 + signum)
    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    with tempfile.TemporaryDirectory(prefix='korix-client-') as directory:
        os.chmod(directory, 0o700)
        supervisor = Supervisor(Channel(sys.stdin, sys.stdout), directory,defer_native_submit=args.anthropic_native)
        server = threading.Thread(target=supervisor.serve, daemon=True)
        server.start()
        child = None
        chat_server = None
        chat_thread = None
        try:
            # Executable/args are from the controller-owned pinned container
            # entrypoint, not task text, tool output or a remote response.
            env = dict(os.environ)
            env['KORIX_CONTROLLER_SOCKET'] = supervisor.path
            if args.chat_catalog or args.opencode_catalog or args.gemini_catalog or args.codex_catalog or args.claude_catalog:
                from .chat_bridge import ChatBridge
                with open(args.chat_catalog or args.opencode_catalog or args.gemini_catalog or args.codex_catalog or args.claude_catalog,encoding='utf-8') as stream:
                    raw=stream.read(262145)
                if len(raw.encode())>262144:
                    raise ValueError('bounded controller catalog required')
                catalog=json.loads(raw)
                if not isinstance(catalog,list) or len(catalog)>64:
                    raise ValueError('bounded controller catalog required')
                if args.anthropic_native:
                    from .anthropic_passthrough import AnthropicPassthrough
                    native=AnthropicPassthrough(supervisor.path,env['KORIX_ANTHROPIC_MODEL'],env['KORIX_ANTHROPIC_BETA'],env['KORIX_ANTHROPIC_QUERY'],env['KORIX_ANTHROPIC_VERSION'])
                    chat_server=native.server()
                    env['ANTHROPIC_BASE_URL']='http://127.0.0.1:'+str(chat_server.server_port)
                    env['ANTHROPIC_AUTH_TOKEN']=native.bearer
                    env['ANTHROPIC_API_KEY']=''
                elif args.claude_catalog:
                    from .claude_bridge import ClaudeBridge
                    chat_server=ClaudeBridge(supervisor.path,catalog,args.opencode_max_tokens).server()
                elif args.codex_catalog:
                    from .codex_bridge import CodexBridge
                    chat_server=CodexBridge(supervisor.path,catalog).server()
                elif args.gemini_catalog:
                    from .gemini_bridge import GeminiBridge
                    chat_server=GeminiBridge(supervisor.path,catalog).server()
                elif args.opencode_catalog:
                    from .opencode_bridge import OpenCodeBridge
                    if args.copilot_catalog:
                        from .copilot_bridge import CopilotBridge
                        bridge_type=CopilotBridge
                    else:
                        bridge_type=OpenCodeBridge
                    chat_server=bridge_type(supervisor.path,catalog,args.opencode_max_tokens).server()
                else:
                    chat_server=ChatBridge(supervisor.path,catalog).server()
                chat_thread=threading.Thread(target=chat_server.serve_forever,daemon=True)
                chat_thread.start()
                env['KORIX_CHAT_BASE_URL']='http://127.0.0.1:'+str(chat_server.server_port)+'/v1'
                env['KORIX_CHAT_MODEL']='korix-controller'
                if args.gemini_catalog:env['KORIX_GEMINI_BASE_URL']='http://127.0.0.1:'+str(chat_server.server_port) 
            child = subprocess.Popen(command, stdin=subprocess.DEVNULL, stdout=sys.stderr, stderr=sys.stderr, env=env, start_new_session=True)
            try:
                code=observe_child(child,args.timeout)
                if args.anthropic_native:
                    if code!=0 or not supervisor.native_submit_requested or supervisor.native_route_failed or supervisor.native_inflight:return code or 3
                    result=supervisor.channel.call('submit',{})
                    if not result.get('ok'):return 3
                return code
            except subprocess.TimeoutExpired:
                return 124
        finally:
            closing = True
            if child is not None:
                # Also end orphaned MCP subprocesses after the client exits.
                stop_child_group(child)
            if chat_server is not None:
                chat_server.shutdown();chat_server.server_close()
                chat_thread.join(timeout=1)
            supervisor.close()
            server.join(timeout=1)

if __name__ == '__main__':
    try:
        raise SystemExit(main())
    except (OSError, ValueError):
        print('Korix client supervisor stopped: invalid configuration.', file=sys.stderr)
        raise SystemExit(3)
