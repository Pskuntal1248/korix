package graphbackend

import (
	"context"
	"fmt"
	"github.com/Pskuntal1248/korix/internal/application"
	"github.com/Pskuntal1248/korix/internal/dockerbackend"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"strconv"
)

// Trusted fixed-target TCP proxy. The caller cannot supply upstream addresses.
// Apps remain internal-only; only this controller helper joins control+app nets.
// No listener in the helper supports HTTP CONNECT, SOCKS, arbitrary URLs or exec.
const relayScript = `import socket,socketserver,sys,threading
host,port=sys.argv[1],int(sys.argv[2])
class Handler(socketserver.BaseRequestHandler):
 def handle(self):
  try: upstream=socket.create_connection((host,port),timeout=2)
  except OSError: return
  upstream.settimeout(30);self.request.settimeout(30)
  def pump(src,dst):
   try:
    while True:
     data=src.recv(16384)
     if not data: break
     dst.sendall(data)
   except OSError: pass
   finally:
    try: dst.shutdown(socket.SHUT_WR)
    except OSError: pass
  t=threading.Thread(target=pump,args=(self.request,upstream),daemon=True);t.start()
  pump(upstream,self.request);t.join(timeout=31);upstream.close()
class Server(socketserver.ThreadingTCPServer):
 allow_reuse_address=True
 daemon_threads=True
Server(('0.0.0.0',9000),Handler).serve_forever()
`

func (b *Backend) startRelay(ctx context.Context, control, internal string, s application.Service) (string, error) {
	name := "korix-relay-" + b.RunID + "-" + s.ID
	args, e := dockercli.RunArgs(dockercli.RunSpec{Name: name, Image: "python:3.12-alpine", Labels: dockercli.Labels(b.RunID, "observer"), Network: control, Publish: "127.0.0.1::9000", ReadOnly: true, MemoryMB: 64, PIDs: 32, CPUs: "0.25", Command: []string{"python", "-c", relayScript, s.ID, strconv.Itoa(s.Port)}})
	if e != nil {
		return "", e
	}
	// Drop privileges and capabilities of fixed observer helper.
	args = append(args[:2], append([]string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--user", "65534:65534"}, args[2:]...)...)
	if _, e = b.Exec(ctx, args...); e != nil {
		return "", fmt.Errorf("start observer relay %s: %w", s.ID, e)
	}
	imageID, e := dockercli.ContainerImage(ctx, b.Exec, name)
	if e != nil {
		return "", e
	}
	b.Images = append(b.Images, dockercli.ImageIdentity{Role: "observer", Service: s.ID, Requested: "python:3.12-alpine", LocalID: imageID})
	if _, e = b.Exec(ctx, "network", "connect", internal, name); e != nil {
		return "", fmt.Errorf("connect observer relay %s: %w", s.ID, e)
	}
	out, e := b.Exec(ctx, "port", name, "9000/tcp")
	if e != nil {
		return "", fmt.Errorf("observer relay port %s: %w", s.ID, e)
	}
	return dockercli.ParsePort(out)
}

// Probe from the run-owned observer's app-network namespace. A TCP connect to
// the relay's own listener would falsely pass even when upstream is stopped.
func (b *Backend) probeTCPService(c context.Context, id string, port int) error {
	_, e := b.Exec(c, "exec", "korix-relay-"+b.RunID+"-"+id, "python", "-c", `import socket,sys
try:
 c=socket.create_connection((sys.argv[1],int(sys.argv[2])),timeout=2);c.close()
except OSError: sys.exit(3)`, id, strconv.Itoa(port))
	if e == nil {
		return nil
	}
	if c.Err() != nil {
		return c.Err()
	}
	if code, ok := dockercli.ExitCode(e); ok && code == 3 && !dockercli.IsDaemonError(e) {
		return dockerbackend.TCPUnavailable()
	}
	return fmt.Errorf("TCP dependency probe transport unavailable")
}
